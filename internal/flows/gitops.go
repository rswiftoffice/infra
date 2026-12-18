// Package flows orchestrates the higher-level user-facing operations of the
// CLI: creating IAM roles, S3 buckets, scaffolding a project, port-forwarding,
// and ECS Exec. Each public function is exactly one `infra <command>`
// workflow and runs end-to-end on a single context with a single session ID.
package flows

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"

	"raid/infra/internal/config"
	"raid/infra/internal/iam"
	"raid/infra/internal/observability"
	"raid/infra/internal/prompt"
)

// roleNameRegex enforces the IAM-naming subset we accept from users.
var roleNameRegex = regexp.MustCompile(`^[a-zA-Z0-9\-]+$`)

func validateRoleName(input string) error {
	if !roleNameRegex.MatchString(input) {
		return errors.New("role name must only contain alphanumeric characters or dashes, and no spaces")
	}
	return nil
}

// gitopsEnvironments are the deploy-tag prefixes of the golden template
// (dev-x.y.z, stag-x.y.z, prod-x.y.z).
var gitopsEnvironments = []string{"dev", "stag", "prod"}

// projectPathRegex matches a GitLab project path such as group/sub/project.
var projectPathRegex = regexp.MustCompile(`^[a-zA-Z0-9._-]+(/[a-zA-Z0-9._-]+)+$`)

// allowedProjectPrefix returns the part of OIDCSubjectPattern's project_path
// before its first wildcard, e.g. "wog/mod/raidshiphats/". Empty means no limit.
func allowedProjectPrefix(pattern string) string {
	p := strings.TrimPrefix(pattern, "project_path:")
	if i := strings.Index(p, ":ref_type:"); i >= 0 {
		p = p[:i]
	}
	if i := strings.Index(p, "*"); i >= 0 {
		return p[:i]
	}
	return p
}

// normalizeProjectPath accepts a project path or a pasted GitLab URL (browser,
// HTTPS clone or SSH clone) and returns the bare project path.
func normalizeProjectPath(input string) string {
	p := strings.TrimSpace(input)
	if i := strings.Index(p, "://"); i >= 0 {
		p = p[i+3:]
		if j := strings.Index(p, "/"); j >= 0 {
			p = p[j+1:]
		}
	} else if strings.HasPrefix(p, "git@") {
		if j := strings.Index(p, ":"); j >= 0 {
			p = p[j+1:]
		}
	}
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	if i := strings.Index(p, "/-/"); i >= 0 {
		p = p[:i]
	}
	return strings.TrimSuffix(strings.Trim(p, "/"), ".git")
}

// originProjectPath returns the project path of the current directory's git
// origin when it points at gitlabHost, or "" otherwise.
func originProjectPath(gitlabHost string) string {
	out, err := exec.Command("git", "remote", "get-url", "origin").Output()
	if err != nil {
		return ""
	}
	url := strings.TrimSpace(string(out))
	if gitlabHost == "" || !strings.Contains(url, gitlabHost) {
		return ""
	}
	return normalizeProjectPath(url)
}

func validateProjectPath(prefix string) func(string) error {
	return func(input string) error {
		input = normalizeProjectPath(input)
		if !projectPathRegex.MatchString(input) {
			return errors.New("enter the full GitLab project path, e.g. wog/mod/raidshiphats/raid/astro-iac (no wildcards or spaces)")
		}
		if prefix != "" && !strings.HasPrefix(input, prefix) {
			return fmt.Errorf("project path must be under %s", prefix)
		}
		return nil
	}
}

// CreateGitOpsRole walks the user through naming and provisioning the GitOps
// IAM role plus its OIDC provider for GitLab CI. The role trusts only the
// chosen environment's deploy tags from one project.
func CreateGitOpsRole(ctx context.Context, profile, region string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	roleName, err := prompt.Input("Enter the name of IAM Role for Terraform Gitops", validateRoleName, cfg.GitOpsRoleDefault)
	if err != nil {
		return err
	}

	projectPath, err := prompt.Input("Paste the GitLab URL or project path of the IaC repo that deploys to this account",
		validateProjectPath(allowedProjectPrefix(cfg.OIDCSubjectPattern)), originProjectPath(cfg.GitlabHost))
	if err != nil {
		return err
	}
	projectPath = normalizeProjectPath(projectPath)

	env, err := prompt.Selection(gitopsEnvironments, "the environment this account deploys (its deploy tags <env>-x.y.z can assume the role)")
	if err != nil {
		return err
	}
	subject := iam.GitOpsSubject(projectPath, env)

	// Bind role-level attributes once so they appear on every log line.
	ctx = observability.WithAttrs(ctx,
		"role_name", roleName,
		"gitlab_host", cfg.GitlabHost,
		"oidc_subject", subject,
	)
	observability.FromContext(ctx).Info("gitops_role_provisioning")

	audit := observability.AuditFunc()
	if err := iam.SetupGitOpsRole(ctx, audit, profile, region, roleName, cfg.GitlabHost, cfg.GitlabBaseURL, subject); err != nil {
		return err
	}
	if err := iam.RegisterOIDCProvider(ctx, audit, profile, region, cfg.GitlabBaseURL); err != nil {
		return err
	}
	fmt.Printf("Role %s trusts %s.\nProtect the %s-* tags in the GitLab project (Settings > Repository > Protected tags, Maintainers only).\n",
		roleName, subject, env)
	return nil
}

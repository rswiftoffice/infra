package iam

import (
	"context"
	"fmt"

	"raid/infra/internal/awscfg"
	"raid/infra/internal/observability"

	"github.com/aws/aws-sdk-go-v2/service/iam"
)

// SetupGitOpsRole creates the GitOps IAM role, or updates an existing role's
// trust, then attaches the admin and deny-guardrails inline policies. Safe to
// call repeatedly.
func SetupGitOpsRole(ctx context.Context, audit observability.AuditHook, profile, region, roleName, gitlabHost, baseURL, subject string) error {
	cfg, err := awscfg.LoadConfig(profile, region)
	if err != nil {
		return err
	}

	accountID, err := GetAccountID(ctx, cfg)
	if err != nil {
		return err
	}

	// Bind account_id + region to the logger for the rest of this flow so
	// every audit line carries them without per-call duplication.
	ctx = observability.WithAttrs(ctx, "account_id", accountID, "region", region)

	trustPolicy, err := CreateTrustPolicy(accountID, gitlabHost, baseURL, subject)
	if err != nil {
		return err
	}

	client := iam.NewFromConfig(cfg)
	if err := CreateRole(ctx, client, audit, roleName, trustPolicy); err != nil {
		return err
	}
	if err := UpdateRoleTrust(ctx, client, audit, roleName, trustPolicy); err != nil {
		return err
	}
	if err := AttachAdminInlinePolicy(ctx, client, audit, roleName); err != nil {
		return err
	}
	return AttachDenyGuardrailsPolicy(ctx, client, audit, accountID, roleName)
}

// SetupECRRole creates a cross-account-assumable role with the supplied
// ECR action set scoped to the calling account's repositories.
func SetupECRRole(ctx context.Context, audit observability.AuditHook, profile, region, roleName, commonAccountID, crossAccountUser string, actions []string) error {
	cfg, err := awscfg.LoadConfig(profile, region)
	if err != nil {
		return err
	}

	accountID, err := GetAccountID(ctx, cfg)
	if err != nil {
		return err
	}
	ctx = observability.WithAttrs(ctx, "account_id", accountID, "region", region)

	trustPolicy, err := CreateECRTrustPolicy(commonAccountID, crossAccountUser)
	if err != nil {
		return err
	}

	client := iam.NewFromConfig(cfg)
	if err := CreateRole(ctx, client, audit, roleName, trustPolicy); err != nil {
		return err
	}
	return AttachECRPolicy(ctx, client, audit, roleName, fmt.Sprintf("%sPolicy", roleName), accountID, actions)
}

// RegisterOIDCProvider is a thin wrapper around CreateOIDCProvider that loads
// the AWS SDK config and constructs the client.
func RegisterOIDCProvider(ctx context.Context, audit observability.AuditHook, profile, region, gitURL string) error {
	cfg, err := awscfg.LoadConfig(profile, region)
	if err != nil {
		return err
	}
	ctx = observability.WithAttrs(ctx, "region", region)
	return CreateOIDCProvider(ctx, iam.NewFromConfig(cfg), audit, gitURL)
}

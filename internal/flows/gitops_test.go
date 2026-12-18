package flows

import "testing"

func TestAllowedProjectPrefix(t *testing.T) {
	cases := map[string]string{
		"project_path:wog/mod/raidshiphats/*:ref_type:*:ref:*": "wog/mod/raidshiphats/",
		"project_path:group/exact-project:ref_type:tag:ref:*":  "group/exact-project",
		"": "",
	}
	for in, want := range cases {
		if got := allowedProjectPrefix(in); got != want {
			t.Errorf("allowedProjectPrefix(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidateProjectPath(t *testing.T) {
	validate := validateProjectPath("wog/mod/raidshiphats/")
	for _, ok := range []string{
		"wog/mod/raidshiphats/raid/astro-iac",
		"wog/mod/raidshiphats/raid/platform-team/testing/terraform-gitops-common",
	} {
		if err := validate(ok); err != nil {
			t.Errorf("validate(%q) = %v, want nil", ok, err)
		}
	}
	for _, bad := range []string{
		"",
		"astro-iac",
		"wog/mod/raidshiphats/*",
		"wog/mod/raidshiphats/raid/astro iac",
		"wog/mod/other-group/astro-iac",
	} {
		if err := validate(bad); err == nil {
			t.Errorf("validate(%q) = nil, want error", bad)
		}
	}
	if err := validateProjectPath("")("any-group/project"); err != nil {
		t.Errorf("no prefix: %v", err)
	}
}

package iam

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestDenyGuardrailsPolicy(t *testing.T) {
	doc := denyGuardrailsPolicy("123456789012", "TerraformGitopsRole")
	if _, err := json.Marshal(doc); err != nil {
		t.Fatalf("marshal: %v", err)
	}
	bySid := map[string]PolicyStatement{}
	for _, s := range doc.Statement {
		if s.Effect != "Deny" {
			t.Errorf("statement %s has effect %s, want Deny", s.Sid, s.Effect)
		}
		bySid[s.Sid] = s
	}
	for sid, action := range map[string]string{
		"DenyDisablingAuditLogging":   "cloudtrail:StopLogging",
		"DenyLongLivedIamCredentials": "iam:CreateAccessKey",
		"DenyChangingThisRole":        "iam:UpdateAssumeRolePolicy",
	} {
		s, ok := bySid[sid]
		if !ok {
			t.Fatalf("missing statement %s", sid)
		}
		if !slices.Contains(s.Action.([]string), action) {
			t.Errorf("%s does not deny %s", sid, action)
		}
	}
	if got := bySid["DenyChangingThisRole"].Resource; got != "arn:aws:iam::123456789012:role/TerraformGitopsRole" {
		t.Errorf("DenyChangingThisRole resource = %v", got)
	}
}

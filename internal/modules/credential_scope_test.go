package modules

import (
	"fmt"
	"testing"

	"github.com/GoCodeAlone/workflow-plugin-aws/internal/credref"
)

func TestCredentialOwningModuleFactoriesRefuseMalformedOrConflictingSources(t *testing.T) {
	t.Cleanup(credref.Reset)
	for i, raw := range []any{
		"not-an-object",
		nil,
		map[string]any{"type": 42},
		map[string]any{"type": "typo"},
		map[string]any{"type": "static"},
		map[string]any{"type": "static", "accessKey": "fixture-access"},
		map[string]any{"type": "static", "accessKey": 42, "secretKey": "fixture-secret"},
		map[string]any{"type": "env", "sessionToken": "fixture-only-token"},
		map[string]any{"type": "profile", "profile": "fixture", "accessKey": "fixture-access", "secretKey": "fixture-secret"},
		map[string]any{"type": "role_arn", "roleArn": "arn:aws:iam::123456789012:role/r", "accessKey": "fixture-access"},
		map[string]any{"type": "role_arn", "roleArn": "arn:aws:iam::123456789012:role/r", "profile": "conflicting-profile"},
		map[string]any{"type": "env", "unknownField": "fixture"},
	} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			name := fmt.Sprintf("invalid-credential-module-%d", i)
			cfg := map[string]any{"region": "us-east-1", "credentials": raw}
			if _, err := NewAWSCredentialsProvider().CreateModule("aws.credentials", name, cfg); err == nil {
				t.Error("invalid credential module registered")
			}
			if _, ok := credref.Resolve(name); ok {
				t.Error("invalid credentials entered registry")
			}
			cfg["bucket"] = "fixture-bucket"
			if _, err := NewS3StorageProvider().CreateModule("storage.s3", name, cfg); err == nil {
				t.Error("invalid storage credentials accepted")
			}
		})
	}
	if _, err := NewS3StorageProvider().CreateModule("storage.s3", "invalid-ref", map[string]any{"bucket": "fixture-bucket", "credentials_ref": 42}); err == nil {
		t.Error("malformed storage credential reference accepted")
	}
}

package steps

import (
	"fmt"
	"testing"
)

func TestS3StepOwningCredentialFactoriesRejectMalformedOrConflictingSources(t *testing.T) {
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
			cfg := map[string]any{"bucket": "fixture-bucket", "region": "us-east-1", "key": "fixture-key", "body_from": "body", "credentials": raw}
			if _, err := NewS3UploadStepProvider().CreateStep("step.s3_upload", "invalid-upload", cfg); err == nil {
				t.Error("invalid upload credentials accepted")
			}
			// The actual download execution calls the existing storage
			// factory with this config before Start/network. Exercise that
			// exact boundary without calling any SDK backend.
			if _, err := defaultS3ObjectStorageFactory("invalid-download", copyStorageConfig(cfg)); err == nil {
				t.Error("invalid download storage credentials accepted")
			}
		})
	}
	cfg := map[string]any{"bucket": "fixture-bucket", "region": "us-east-1", "key": "fixture-key", "body_from": "body", "credentials_ref": 42}
	if _, err := NewS3UploadStepProvider().CreateStep("step.s3_upload", "invalid-ref", cfg); err == nil {
		t.Error("malformed upload credential reference accepted")
	}
	if _, err := defaultS3ObjectStorageFactory("invalid-ref", copyStorageConfig(cfg)); err == nil {
		t.Error("malformed download credential reference accepted")
	}
}

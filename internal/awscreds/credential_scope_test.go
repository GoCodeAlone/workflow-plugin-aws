package awscreds

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestExplicitCredentialSourceCannotFallBackToAmbient(t *testing.T) {
	isolateAWSEnv(t)
	dir := t.TempDir()
	t.Setenv("AWS_CONFIG_FILE", filepath.Join(dir, "config"))
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(dir, "credentials"))
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	t.Setenv("AWS_ACCESS_KEY_ID", "fixture-ambient-access")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "fixture-ambient-secret")
	for _, tc := range []struct {
		name  string
		input CredInput
	}{
		{"unknown", CredInput{Source: "typo"}},
		{"static_missing", CredInput{Source: "static"}},
		{"static_partial", CredInput{Source: "static", AccessKey: "fixture-only-access"}},
		{"static_blank", CredInput{Source: "static", AccessKey: " ", SecretKey: "fixture-key"}},
		{"default_partial", CredInput{SecretKey: "fixture-only-secret"}},
		{"env_partial", CredInput{Source: "env", AccessKey: "fixture-only-access"}},
		{"session_without_pair", CredInput{SessionToken: "fixture-session"}},
		{"static_profile_conflict", CredInput{Source: "static", AccessKey: "fixture-access", SecretKey: "fixture-secret", Profile: "dev"}},
		{"env_role_conflict", CredInput{Source: "env", RoleARN: "arn:aws:iam::123456789012:role/fixture"}},
		{"default_role_conflict", CredInput{RoleARN: "arn:aws:iam::123456789012:role/fixture"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.input.Region = "us-east-1"
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			cfg, err := BuildAWSConfig(ctx, tc.input)
			if err == nil {
				// Old code intentionally tested using real AWS SDK credential
				// resolution; this fixture's ambient keys are local strings.
				if cfg.Credentials != nil {
					if c, retrieveErr := cfg.Credentials.Retrieve(ctx); retrieveErr == nil && c.AccessKeyID == "fixture-ambient-access" {
						t.Error("invalid selected credential source fell back to synthetic ambient identity")
					}
				}
				t.Error("invalid selected credential source was not refused")
			}
		})
	}
}

func TestDocumentedCredentialSourcesResolveExactLocalIdentity(t *testing.T) {
	isolateAWSEnv(t)
	dir := t.TempDir()
	configFile := filepath.Join(dir, "config")
	credsFile := filepath.Join(dir, "credentials")
	if err := os.WriteFile(configFile, []byte("[default]\nregion=us-west-2\n[profile dev]\nregion=us-west-2\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(credsFile, []byte("[default]\naws_access_key_id=fixture-default-profile\naws_secret_access_key=fixture-profile-key\n[dev]\naws_access_key_id=fixture-named-profile\naws_secret_access_key=fixture-profile-key\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AWS_CONFIG_FILE", configFile)
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", credsFile)
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	t.Setenv("AWS_ACCESS_KEY_ID", "fixture-ambient-access")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "fixture-ambient-secret")
	for _, tc := range []struct {
		name  string
		input CredInput
		want  string
	}{
		{"default_chain", CredInput{}, "fixture-ambient-access"},
		{"explicit_env_chain", CredInput{Source: "env"}, "fixture-ambient-access"},
		{"legacy_complete_pair", CredInput{AccessKey: "fixture-legacy-access", SecretKey: "fixture-legacy-secret"}, "fixture-legacy-access"},
		{"static_complete_pair", CredInput{Source: "static", AccessKey: "fixture-static-access", SecretKey: "fixture-static-secret", SessionToken: "fixture-session"}, "fixture-static-access"},
		{"host_resolved_env_pair", CredInput{Source: "env", AccessKey: "fixture-resolved-env", SecretKey: "fixture-resolved-secret", SessionToken: "fixture-session"}, "fixture-resolved-env"},
		{"profile_named", CredInput{Source: "profile", Profile: "dev"}, "fixture-named-profile"},
		{"profile_default", CredInput{Source: "profile"}, "fixture-default-profile"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.input.Region = "us-east-1"
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			cfg, err := BuildAWSConfig(ctx, tc.input)
			if err != nil {
				t.Fatal(err)
			}
			creds, err := cfg.Credentials.Retrieve(ctx)
			if err != nil || creds.AccessKeyID != tc.want || creds.SessionToken != tc.input.SessionToken {
				t.Error("documented source did not resolve exact synthetic local credential identity")
			}
		})
	}
}

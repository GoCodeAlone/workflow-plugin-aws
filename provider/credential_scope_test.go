package provider_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/GoCodeAlone/workflow-plugin-aws/provider"
)

func isolateProviderCredentialInputs(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("AWS_CONFIG_FILE", filepath.Join(root, "config"))
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(root, "credentials"))
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	t.Setenv("AWS_ACCESS_KEY_ID", "fixture-ambient-access")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "fixture-ambient-secret")
	t.Setenv("AWS_SESSION_TOKEN", "")
}

func TestProviderCredentialSourceRefusesMalformedAndMixedInputs(t *testing.T) {
	isolateProviderCredentialInputs(t)
	for _, tc := range []struct {
		name   string
		config map[string]any
	}{
		{"unknown_source", map[string]any{"credentials": map[string]any{"type": "typo"}}},
		{"static_missing_keys", map[string]any{"credentials": map[string]any{"type": "static"}}},
		{"malformed_block", map[string]any{"credentials": "not-an-object"}},
		{"null_block", map[string]any{"credentials": nil}},
		{"malformed_type", map[string]any{"credentials": map[string]any{"type": 1}}},
		{"malformed_static_key", map[string]any{"credentials": map[string]any{"type": "static", "accessKey": 42, "secretKey": "fixture-secret"}}},
		{"malformed_legacy_key", map[string]any{"access_key_id": 42, "secret_access_key": "fixture-secret"}},
		{"legacy_partial", map[string]any{"access_key_id": "fixture-legacy-access"}},
		{"nested_partial_over_legacy", map[string]any{"access_key_id": "fixture-legacy-access", "secret_access_key": "fixture-legacy-secret", "credentials": map[string]any{"type": "static", "accessKey": "fixture-other-access"}}},
		{"nested_empty_keys_over_legacy", map[string]any{"access_key_id": "fixture-legacy-access", "secret_access_key": "fixture-legacy-secret", "credentials": map[string]any{"type": "static", "accessKey": "", "secretKey": ""}}},
		{"legacy_and_nested_conflict", map[string]any{"access_key_id": "fixture-legacy-access", "secret_access_key": "fixture-legacy-secret", "credentials": map[string]any{"type": "static", "accessKey": "fixture-other-access", "secretKey": "fixture-other-secret"}}},
		{"static_profile_conflict", map[string]any{"credentials": map[string]any{"type": "static", "accessKey": "fixture-static-access", "secretKey": "fixture-static-secret", "profile": "fixture-profile"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.config["region"] = "us-east-1"
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			p := provider.NewAWSProviderConcrete()
			defer p.Close()
			if err := p.Initialize(ctx, tc.config); err == nil {
				t.Error("malformed or mixed credential configuration initialized actual provider")
			}
			if _, ok := p.AWSConfigSnapshot(); ok {
				t.Error("invalid credential configuration selected an SDK identity")
			}
			if drv, err := p.ResourceDriver("infra.container_service"); err == nil || drv != nil {
				t.Error("invalid credential configuration registered actual driver")
			}
		})
	}
}

func TestProviderCredentialSourcePreservesDocumentedExactPairs(t *testing.T) {
	isolateProviderCredentialInputs(t)
	for _, tc := range []struct {
		name   string
		config map[string]any
		want   string
	}{
		{"default_chain", map[string]any{}, "fixture-ambient-access"},
		{"legacy_pair", map[string]any{"access_key_id": "fixture-legacy-access", "secret_access_key": "fixture-legacy-secret"}, "fixture-legacy-access"},
		{"nested_pair", map[string]any{"credentials": map[string]any{"type": "static", "accessKey": "fixture-nested-access", "secretKey": "fixture-nested-secret"}}, "fixture-nested-access"},
		{"legacy_pair_nested_source", map[string]any{"access_key_id": "fixture-legacy-access", "secret_access_key": "fixture-legacy-secret", "credentials": map[string]any{"type": "static"}}, "fixture-legacy-access"},
		{"host_resolved_env_pair", map[string]any{"access_key_id": "fixture-legacy-access", "secret_access_key": "fixture-legacy-secret", "credentials": map[string]any{"type": "env"}}, "fixture-legacy-access"},
		{"duplicate_identical_pair", map[string]any{"access_key_id": "fixture-legacy-access", "secret_access_key": "fixture-legacy-secret", "credentials": map[string]any{"type": "static", "accessKey": "fixture-legacy-access", "secretKey": "fixture-legacy-secret"}}, "fixture-legacy-access"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.config["region"] = "us-east-1"
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			p := provider.NewAWSProviderConcrete()
			defer p.Close()
			if err := p.Initialize(ctx, tc.config); err != nil {
				t.Fatal(err)
			}
			cfg, ok := p.AWSConfigSnapshot()
			if !ok || cfg.Credentials == nil {
				t.Fatal("missing actual SDK configuration")
			}
			creds, err := cfg.Credentials.Retrieve(ctx)
			if err != nil || creds.AccessKeyID != tc.want {
				t.Error("documented source selected the wrong synthetic SDK credential identity")
			}
		})
	}
}

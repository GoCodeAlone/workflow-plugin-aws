package provider_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/GoCodeAlone/workflow-plugin-aws/provider"
)

func TestCombinedMockAndCredentialRefusalPreservesExistingRealAuthority(t *testing.T) {
	isolateProviderCredentialInputs(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p := provider.NewAWSProviderConcrete()
	defer p.Close()
	if err := p.Initialize(ctx, map[string]any{
		"region":      "us-east-1",
		"credentials": map[string]any{"type": "static", "accessKey": "fixture-existing-access", "secretKey": "fixture-existing-secret"},
	}); err != nil {
		t.Fatal(err)
	}
	driver, err := p.ResourceDriver("infra.container_service")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		config    map[string]any
		wantError string
	}{
		{"mock_before_malformed_credentials", map[string]any{"mode": "mock", "credentials": 42}, "mock provider configuration is unsupported"},
		{"legacy_mock_before_malformed_credentials", map[string]any{"mode": "real", "mock": true, "credentials": 42}, "mock provider configuration is unsupported"},
		{"malformed_credential_scope", map[string]any{"mode": "real", "credentials": 42}, "credentials must be an object"},
		{"partial_credential_scope", map[string]any{"mode": "real", "credentials": map[string]any{"type": "static", "accessKey": "fixture-other-access"}}, "incomplete access key and secret key pair"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.config["region"] = "us-west-2"
			err := p.Initialize(ctx, tc.config)
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Error("refused configuration did not preserve the intended validation order")
			}
			current, err := p.ResourceDriver("infra.container_service")
			if err != nil || current != driver {
				t.Error("refused configuration modified prior real driver ownership")
			}
			cfg, ok := p.AWSConfigSnapshot()
			if !ok || cfg.Region != "us-east-1" || cfg.Credentials == nil {
				t.Fatal("refused configuration changed prior real provider scope")
			}
			creds, err := cfg.Credentials.Retrieve(ctx)
			if err != nil || creds.AccessKeyID != "fixture-existing-access" {
				t.Error("refused configuration changed prior exact synthetic SDK identity")
			}
		})
	}
}

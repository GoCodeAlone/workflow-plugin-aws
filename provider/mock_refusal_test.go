package provider_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/GoCodeAlone/workflow-plugin-aws/drivers"
	"github.com/GoCodeAlone/workflow-plugin-aws/provider"
	"github.com/GoCodeAlone/workflow/interfaces"
)

// No external credential files, metadata service or real AWS API are needed
// for the ordinary constructor/plan control. Synthetic credentials remain
// local; the test never calls a resource-driver backend operation.
func isolateAWSProviderConfig(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("AWS_CONFIG_FILE", filepath.Join(root, "config"))
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(root, "credentials"))
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
}

func TestAWSProviderRefusesEveryProductionMockSelector(t *testing.T) {
	isolateAWSProviderConfig(t)
	for _, tc := range []struct {
		name   string
		config map[string]any
	}{
		{"mode", map[string]any{"mode": "mock"}},
		{"mode_normalized", map[string]any{"mode": " MOCK "}},
		{"legacy_bool", map[string]any{"mock": true}},
		{"credential_source", map[string]any{"credentials": map[string]any{"type": "mock"}}},
		{"credential_source_normalized", map[string]any{"credentials": map[string]any{"type": " MOCK "}}},
		{"contradictory_mode_bool", map[string]any{"mode": "real", "mock": true}},
		{"contradictory_mode_source", map[string]any{"mode": "real", "credentials": map[string]any{"type": "mock"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// A shadowed legacy mock selector must not fall through to ambient
			// credentials on the old implementation. Static synthetic keys
			// make construction (not API calls) deterministic in every case.
			tc.config["access_key_id"] = "fixture-access-key"
			tc.config["secret_access_key"] = "fixture-secret-key"
			tc.config["region"] = "us-east-1"
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			p := provider.NewAWSProviderConcrete()
			err := p.Initialize(ctx, tc.config)
			if err == nil || !strings.Contains(err.Error(), "mock provider configuration is unsupported") {
				t.Error("production provider did not explicitly refuse mock configuration")
			}
			if _, initialized := p.AWSConfigSnapshot(); initialized {
				t.Error("refused mock configuration initialized the provider")
			}
			for _, capability := range p.Capabilities() {
				if driver, err := p.ResourceDriver(capability.ResourceType); err == nil || driver != nil {
					t.Errorf("driver registered after refused mock: %s", capability.ResourceType)
				}
			}
		})
	}
}

func TestAWSProviderRealConstructorAndPlanDoNotSelectMock(t *testing.T) {
	isolateAWSProviderConfig(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p := provider.NewAWSProviderConcrete()
	defer p.Close()
	err := p.Initialize(ctx, map[string]any{
		"mode": "real", "mock": false, "region": "us-east-1",
		"credentials": map[string]any{"type": "static", "accessKey": "fixture-access-key", "secretKey": "fixture-secret-key"},
	})
	if err != nil {
		t.Fatal(err)
	}
	driver, err := p.ResourceDriver("infra.container_service")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := driver.(*drivers.ECSDriver); !ok {
		t.Fatal("normal initialization did not register actual AWS ECS driver")
	}
	if len(p.Capabilities()) != 14 {
		t.Fatal("normal declared resource capabilities changed")
	}
	desired := []interfaces.ResourceSpec{{Name: "planned-fixture", Type: "infra.container_service"}}
	plan, err := p.Plan(ctx, desired, nil)
	if err != nil || plan == nil || len(plan.Actions) != 1 || plan.Actions[0].Action != "create" || plan.Actions[0].Resource.Name != "planned-fixture" {
		t.Fatal("ordinary non-effectful create plan was not preserved")
	}
}

func TestAWSProviderRejectedMockReinitializePreservesPriorRealInstance(t *testing.T) {
	isolateAWSProviderConfig(t)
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
	prior, err := p.ResourceDriver("infra.container_service")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := prior.(*drivers.ECSDriver); !ok {
		t.Fatal("prior instance did not use the real driver")
	}
	if err := p.Initialize(ctx, map[string]any{"mode": "mock", "region": "us-west-2"}); err == nil || !strings.Contains(err.Error(), "mock provider configuration is unsupported") {
		t.Error("mock reinitialization was not explicitly refused")
	}
	current, err := p.ResourceDriver("infra.container_service")
	if err != nil || current != prior {
		t.Error("rejected reinitialization changed prior driver ownership")
	}
	cfg, initialized := p.AWSConfigSnapshot()
	if !initialized || cfg.Region != "us-east-1" || cfg.Credentials == nil {
		t.Fatal("rejected reinitialization changed prior initialized config")
	}
	creds, err := cfg.Credentials.Retrieve(ctx)
	if err != nil || creds.AccessKeyID != "fixture-existing-access" {
		t.Error("rejected reinitialization changed prior credential identity")
	}
}

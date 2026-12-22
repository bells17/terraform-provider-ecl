package ecl

import (
	"testing"

	"github.com/hashicorp/terraform/helper/schema"
	"github.com/nttcom/eclcloud/v3"
)

func newTestConfigWithComputeEndpoint(microversion string) *Config {
	pc := &eclcloud.ProviderClient{}
	pc.EndpointLocator = func(eo eclcloud.EndpointOpts) (string, error) {
		return "https://compute.example.invalid/v2/", nil
	}
	return &Config{
		OsClient:            pc,
		Region:              "RegionOne",
		ComputeMicroversion: microversion,
	}
}

func TestComputeV2ClientSetsMicroversion(t *testing.T) {
	c := newTestConfigWithComputeEndpoint("2.37")
	client, err := c.computeV2Client("")
	if err != nil {
		t.Fatal(err)
	}
	if client.Microversion != "2.37" {
		t.Fatalf("expected microversion 2.37, got %q", client.Microversion)
	}
}

func TestComputeV2ClientWithoutMicroversion(t *testing.T) {
	c := newTestConfigWithComputeEndpoint("")
	client, err := c.computeV2Client("")
	if err != nil {
		t.Fatal(err)
	}
	if client.Microversion != "" {
		t.Fatalf("expected empty microversion, got %q", client.Microversion)
	}
}

func TestProviderDomainDefaults(t *testing.T) {
	t.Setenv("OS_DOMAIN_ID", "")
	t.Setenv("OS_PROJECT_DOMAIN_ID", "")
	t.Setenv("OS_DEFAULT_DOMAIN", "")
	t.Setenv("OS_COMPUTE_API_VERSION", "")

	p := Provider().(*schema.Provider)

	want := map[string]interface{}{
		"domain_id":            "",
		"project_domain_id":    "",
		"default_domain":       "default",
		"compute_microversion": "",
	}
	for k, w := range want {
		s, ok := p.Schema[k]
		if !ok {
			t.Fatalf("provider schema is missing %q", k)
		}
		got, err := s.DefaultValue()
		if err != nil {
			t.Fatal(err)
		}
		if got != w {
			t.Errorf("default of %q: want %v, got %v", k, w, got)
		}
	}
}

func TestProviderEnvOverrides(t *testing.T) {
	t.Setenv("OS_DOMAIN_ID", "env-domain")
	t.Setenv("OS_PROJECT_DOMAIN_ID", "env-project-domain")
	t.Setenv("OS_COMPUTE_API_VERSION", "2.60")

	p := Provider().(*schema.Provider)
	for k, w := range map[string]string{
		"domain_id":            "env-domain",
		"project_domain_id":    "env-project-domain",
		"compute_microversion": "2.60",
	} {
		got, err := p.Schema[k].DefaultValue()
		if err != nil {
			t.Fatal(err)
		}
		if got != w {
			t.Errorf("env default of %q: want %v, got %v", k, w, got)
		}
	}
}

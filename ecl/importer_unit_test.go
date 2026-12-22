package ecl

import (
	"testing"

	"github.com/hashicorp/terraform/helper/schema"
	"github.com/hashicorp/terraform/terraform"
)

func TestImportersAdded(t *testing.T) {
	withImporter := map[string]*schema.Resource{
		"ecl_imagestorages_member_accepter_v2":                   resourceImageStoragesMemberAccepterV2(),
		"ecl_provider_connectivity_tenant_connection_request_v2": resourceProviderConnectivityTenantConnectionRequestV2(),
		"ecl_provider_connectivity_tenant_connection_v2":         resourceProviderConnectivityTenantConnectionV2(),
		"ecl_sss_approval_request_v1":                            resourceSSSApprovalRequestV1(),
	}
	for name, r := range withImporter {
		if r.Importer == nil || r.Importer.State == nil {
			t.Errorf("%s must support import", name)
		}
	}

	// ecl_mlb_load_balancer_action_v1 is a pure action: it has no remote
	// object to read back, so it intentionally has no importer.
	if resourceMLBLoadBalancerActionV1().Importer != nil {
		t.Error("ecl_mlb_load_balancer_action_v1 must not have an importer")
	}
}

func TestPassthroughImportersKeepID(t *testing.T) {
	for name, r := range map[string]*schema.Resource{
		"tenant_connection_request": resourceProviderConnectivityTenantConnectionRequestV2(),
		"tenant_connection":         resourceProviderConnectivityTenantConnectionV2(),
		"sss_approval_request":      resourceSSSApprovalRequestV1(),
	} {
		d := r.Data(&terraform.InstanceState{ID: "some-id", Attributes: map[string]string{}})
		out, err := r.Importer.State(d, nil)
		if err != nil {
			t.Fatalf("%s: %s", name, err)
		}
		if len(out) != 1 || out[0].Id() != "some-id" {
			t.Errorf("%s: unexpected import result %v", name, out)
		}
	}
}

func TestImageStoragesMemberAccepterV2Import(t *testing.T) {
	r := resourceImageStoragesMemberAccepterV2()

	d := r.Data(&terraform.InstanceState{ID: "image-1/tenant-2", Attributes: map[string]string{}})
	out, err := r.Importer.State(d, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := out[0].Get("image_member_id").(string); got != "image-1/tenant-2" {
		t.Errorf("image_member_id = %q, want image-1/tenant-2", got)
	}

	bad := r.Data(&terraform.InstanceState{ID: "no-slash", Attributes: map[string]string{}})
	if _, err := r.Importer.State(bad, nil); err == nil {
		t.Error("expected an error for a malformed import ID")
	}
}

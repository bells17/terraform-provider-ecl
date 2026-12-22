package ecl

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"

	"github.com/hashicorp/terraform/terraform"
	"github.com/nttcom/eclcloud/v3"
	"github.com/nttcom/eclcloud/v3/ecl/network/v2/ports"
)

func TestFlattenNetworkPortFixedIPsV2(t *testing.T) {
	apiIPs := []ports.IP{
		{SubnetID: "subnet-b", IPAddress: "10.0.1.5"},
		{SubnetID: "subnet-a", IPAddress: "10.0.0.5"},
		{SubnetID: "subnet-a", IPAddress: "10.0.0.6"},
	}

	t.Run("import without existing state keeps API order", func(t *testing.T) {
		got := flattenNetworkPortFixedIPsV2(apiIPs, nil)
		want := []map[string]interface{}{
			{"subnet_id": "subnet-b", "ip_address": "10.0.1.5"},
			{"subnet_id": "subnet-a", "ip_address": "10.0.0.5"},
			{"subnet_id": "subnet-a", "ip_address": "10.0.0.6"},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("want %v, got %v", want, got)
		}
	})

	t.Run("existing order is preserved and blank addresses are matched by subnet", func(t *testing.T) {
		existing := []interface{}{
			map[string]interface{}{"subnet_id": "subnet-a", "ip_address": "10.0.0.6"},
			map[string]interface{}{"subnet_id": "subnet-b", "ip_address": ""},
		}
		got := flattenNetworkPortFixedIPsV2(apiIPs, existing)
		want := []map[string]interface{}{
			{"subnet_id": "subnet-a", "ip_address": "10.0.0.6"},
			{"subnet_id": "subnet-b", "ip_address": "10.0.1.5"},
			{"subnet_id": "subnet-a", "ip_address": "10.0.0.5"},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("want %v, got %v", want, got)
		}
	})

	t.Run("empty", func(t *testing.T) {
		if got := flattenNetworkPortFixedIPsV2(nil, nil); len(got) != 0 {
			t.Fatalf("expected no fixed ips, got %v", got)
		}
	})
}

func TestNetworkPortV2FixedIPSchema(t *testing.T) {
	s := resourceNetworkPortV2().Schema["fixed_ip"]
	if !s.Optional || !s.Computed {
		t.Error("fixed_ip must be Optional and Computed so that API-assigned addresses do not cause diffs")
	}
	if _, ok := resourceNetworkPortV2().Schema["fixed_ips"]; ok {
		t.Error("the misspelled fixed_ips key must not exist in the schema")
	}
}

type fakePortAPI struct {
	mu sync.Mutex
}

func (f *fakePortAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"port": map[string]interface{}{
		"id": "port-1", "name": "p", "network_id": "net-1", "status": "ACTIVE",
		"admin_state_up": true, "mac_address": "fa:16:3e:00:00:01",
		"fixed_ips": []map[string]string{
			{"subnet_id": "subnet-a", "ip_address": "10.0.0.5"},
		},
		"security_groups": []string{}, "allowed_address_pairs": []interface{}{},
		"tags": map[string]string{},
	}})
}

func newNetworkTestMeta(t *testing.T, h http.Handler) *Config {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	pc := &eclcloud.ProviderClient{HTTPClient: *srv.Client()}
	pc.EndpointLocator = func(eclcloud.EndpointOpts) (string, error) {
		return srv.URL + "/v2.0/", nil
	}
	return &Config{OsClient: pc, Region: "RegionOne"}
}

func TestNetworkPortV2ReadSetsFixedIP(t *testing.T) {
	meta := newNetworkTestMeta(t, &fakePortAPI{})
	r := resourceNetworkPortV2()

	d := r.Data(&terraform.InstanceState{ID: "port-1", Attributes: map[string]string{}})
	if err := r.Read(d, meta); err != nil {
		t.Fatal(err)
	}

	got := d.Get("fixed_ip").([]interface{})
	if len(got) != 1 {
		t.Fatalf("expected 1 fixed_ip, got %v", got)
	}
	m := got[0].(map[string]interface{})
	if m["subnet_id"] != "subnet-a" || m["ip_address"] != "10.0.0.5" {
		t.Errorf("unexpected fixed_ip: %v", m)
	}
	if all := d.Get("all_fixed_ips").([]interface{}); len(all) != 1 || all[0] != "10.0.0.5" {
		t.Errorf("unexpected all_fixed_ips: %v", all)
	}
}

func TestResourceSubnetGatewayIPUpdateV2(t *testing.T) {
	str := func(s string) *string { return &s }

	cases := []struct {
		name             string
		noGateway        bool
		noGatewayChanged bool
		gatewayIP        string
		gatewayIPChanged bool
		want             *string
	}{
		{"nothing changed", false, false, "10.0.0.1", false, nil},
		{"gateway ip changed", false, false, "10.0.0.2", true, str("10.0.0.2")},
		{"no_gateway turned on removes gateway", true, true, "10.0.0.1", false, str("")},
		{"no_gateway stays on, nothing else", true, false, "", false, nil},
		{"no_gateway on and gateway ip cleared", true, false, "", true, str("")},
		{"no_gateway turned off without gateway_ip", false, true, "", false, nil},
		{"no_gateway turned off with gateway_ip", false, true, "10.0.0.9", true, str("10.0.0.9")},
		{"gateway_ip cleared without no_gateway", false, false, "", true, nil},
	}

	for _, c := range cases {
		got := resourceSubnetGatewayIPUpdateV2(c.noGateway, c.noGatewayChanged, c.gatewayIP, c.gatewayIPChanged)
		if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
			t.Errorf("%s: want %v, got %v", c.name, deref(c.want), deref(got))
		}
	}
}

func deref(s *string) interface{} {
	if s == nil {
		return nil
	}
	return *s
}

type fakeSubnetAPI struct {
	mu      sync.Mutex
	gateway interface{}
	puts    []map[string]interface{}
}

func (f *fakeSubnetAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if r.Method == http.MethodPut {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Subnet map[string]interface{} `json:"subnet"`
		}
		_ = json.Unmarshal(body, &req)
		f.puts = append(f.puts, req.Subnet)
		if v, ok := req.Subnet["gateway_ip"]; ok {
			f.gateway = v
		}
	}

	gw := ""
	if s, ok := f.gateway.(string); ok {
		gw = s
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"subnet": map[string]interface{}{
		"id": "subnet-1", "name": "s", "network_id": "net-1", "cidr": "10.0.0.0/24",
		"ip_version": 4, "gateway_ip": gw, "enable_dhcp": true, "status": "ACTIVE",
		"allocation_pools": []interface{}{}, "dns_nameservers": []string{},
		"host_routes": []interface{}{}, "ntp_servers": []string{}, "tags": map[string]string{},
	}})
}

// subnetInstanceState builds a consistent prior state by reading the fake API.
func subnetInstanceState(t *testing.T, meta *Config) *terraform.InstanceState {
	t.Helper()

	r := resourceNetworkSubnetV2()
	d := r.Data(&terraform.InstanceState{ID: "subnet-1", Attributes: map[string]string{}})
	if err := r.Read(d, meta); err != nil {
		t.Fatal(err)
	}
	return d.State()
}

func TestNetworkSubnetV2UpdateNoGatewayRemovesGateway(t *testing.T) {
	api := &fakeSubnetAPI{gateway: "10.0.0.1"}
	meta := newNetworkTestMeta(t, api)
	r := resourceNetworkSubnetV2()
	state := subnetInstanceState(t, meta)

	diff, err := r.Diff(state, newUnitTestResourceConfig(map[string]interface{}{
		"name": "s", "network_id": "net-1", "cidr": "10.0.0.0/24", "no_gateway": true,
	}), meta)
	if err != nil {
		t.Fatal(err)
	}
	if diff == nil || diff.RequiresNew() {
		t.Fatalf("expected an in-place update, got %v", diff)
	}

	newState, err := r.Apply(state, diff, meta)
	if err != nil {
		t.Fatal(err)
	}

	if len(api.puts) != 1 {
		t.Fatalf("expected one update request, got %v", api.puts)
	}
	if v, ok := api.puts[0]["gateway_ip"]; !ok || v != nil {
		t.Errorf("gateway_ip must be sent as null, got %v (present=%v)", v, ok)
	}
	if newState.Attributes["no_gateway"] != "true" || newState.Attributes["gateway_ip"] != "" {
		t.Errorf("unexpected state after update: %v", newState.Attributes)
	}
}

func TestNetworkSubnetV2UpdateWithoutGatewayChangeLeavesGatewayAlone(t *testing.T) {
	api := &fakeSubnetAPI{gateway: "10.0.0.1"}
	meta := newNetworkTestMeta(t, api)
	r := resourceNetworkSubnetV2()
	state := subnetInstanceState(t, meta)

	diff, err := r.Diff(state, newUnitTestResourceConfig(map[string]interface{}{
		"name": "renamed", "network_id": "net-1", "cidr": "10.0.0.0/24",
	}), meta)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Apply(state, diff, meta); err != nil {
		t.Fatal(err)
	}

	if len(api.puts) != 1 {
		t.Fatalf("expected one update request, got %v", api.puts)
	}
	if _, ok := api.puts[0]["gateway_ip"]; ok {
		t.Errorf("gateway_ip must not be sent: %v", api.puts[0])
	}
}

func TestNetworkSubnetV2ReadNoGateway(t *testing.T) {
	for gw, want := range map[string]bool{"": true, "10.0.0.1": false} {
		api := &fakeSubnetAPI{gateway: gw}
		meta := newNetworkTestMeta(t, api)
		r := resourceNetworkSubnetV2()

		d := r.Data(&terraform.InstanceState{ID: "subnet-1", Attributes: map[string]string{}})
		if err := r.Read(d, meta); err != nil {
			t.Fatal(err)
		}
		if got := d.Get("no_gateway").(bool); got != want {
			t.Errorf("gateway %q: no_gateway = %v, want %v", gw, got, want)
		}
		if got := d.Get("gateway_ip").(string); got != gw {
			t.Errorf("gateway_ip = %q, want %q", got, gw)
		}
	}
}

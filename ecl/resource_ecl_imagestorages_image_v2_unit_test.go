package ecl

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform/helper/schema"
	"github.com/hashicorp/terraform/terraform"
	"github.com/nttcom/eclcloud/v3/ecl/imagestorage/v2/images"
)

func TestImageStoragesImageV2InPlaceUpdateSchema(t *testing.T) {
	r := resourceImageStoragesImageV2()

	for _, k := range []string{"min_disk_gb", "min_ram_mb", "protected"} {
		if r.Schema[k].ForceNew {
			t.Errorf("%s must be updatable in place", k)
		}
	}

	vs, ok := r.Schema["virtual_size"]
	if !ok {
		t.Fatal("virtual_size is missing from the schema")
	}
	if vs.Type != schema.TypeInt || !vs.Computed || vs.Optional || vs.Required {
		t.Error("virtual_size must be a Computed-only integer")
	}
}

func TestImagePatchImplementations(t *testing.T) {
	cases := []struct {
		patch images.Patch
		want  map[string]interface{}
	}{
		{replaceImageMinDisk{NewMinDisk: 40}, map[string]interface{}{"op": "replace", "path": "/min_disk", "value": 40}},
		{replaceImageMinRAM{NewMinRAM: 2048}, map[string]interface{}{"op": "replace", "path": "/min_ram", "value": 2048}},
		{replaceImageProtected{NewProtected: true}, map[string]interface{}{"op": "replace", "path": "/protected", "value": true}},
		{replaceImageProtected{NewProtected: false}, map[string]interface{}{"op": "replace", "path": "/protected", "value": false}},
		{replaceImageMinDisk{NewMinDisk: 0}, map[string]interface{}{"op": "replace", "path": "/min_disk", "value": 0}},
	}
	for _, c := range cases {
		if got := c.patch.ToImagePatchMap(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%T: want %v, got %v", c.patch, c.want, got)
		}
	}

	body, err := images.UpdateOpts{
		replaceImageMinDisk{NewMinDisk: 10},
		replaceImageProtected{NewProtected: true},
	}.ToImageUpdateMap()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(body)
	want := `[{"op":"replace","path":"/min_disk","value":10},{"op":"replace","path":"/protected","value":true}]`
	if string(b) != want {
		t.Errorf("want %s, got %s", want, b)
	}
}

type fakeImageAPI struct {
	patches []map[string]interface{}
	minDisk int
	minRAM  int
	prot    bool
}

func (f *fakeImageAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPatch {
		var ops []map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&ops)
		f.patches = append(f.patches, ops...)
		for _, op := range ops {
			switch op["path"] {
			case "/min_disk":
				f.minDisk = int(op["value"].(float64))
			case "/min_ram":
				f.minRAM = int(op["value"].(float64))
			case "/protected":
				f.prot = op["value"].(bool)
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"id": "img-1", "name": "img", "status": "active", "visibility": "private",
		"container_format": "bare", "disk_format": "qcow2", "size": 1024,
		"virtual_size": 4096, "min_disk": f.minDisk, "min_ram": f.minRAM, "protected": f.prot,
		"tags": []string{}, "owner": "tenant", "checksum": "abc",
	})
}

func imageStateFromRead(t *testing.T, meta *Config) *terraform.InstanceState {
	t.Helper()
	r := resourceImageStoragesImageV2()
	d := r.Data(&terraform.InstanceState{ID: "img-1", Attributes: map[string]string{}})
	if err := r.Read(d, meta); err != nil {
		t.Fatal(err)
	}
	st := d.State()
	st.Attributes["local_file_path"] = "/tmp/image.qcow2"
	return st
}

func TestImageStoragesImageV2ReadSetsVirtualSize(t *testing.T) {
	meta := newNetworkTestMeta(t, &fakeImageAPI{})
	r := resourceImageStoragesImageV2()
	d := r.Data(&terraform.InstanceState{ID: "img-1", Attributes: map[string]string{}})
	if err := r.Read(d, meta); err != nil {
		t.Fatal(err)
	}
	if got := d.Get("virtual_size").(int); got != 4096 {
		t.Errorf("virtual_size = %d, want 4096", got)
	}
}

func TestImageStoragesImageV2UpdateInPlace(t *testing.T) {
	api := &fakeImageAPI{}
	meta := newNetworkTestMeta(t, api)
	r := resourceImageStoragesImageV2()
	state := imageStateFromRead(t, meta)

	diff, err := r.Diff(state, newUnitTestResourceConfig(map[string]interface{}{
		"name":             "img",
		"local_file_path":  "/tmp/image.qcow2",
		"container_format": "bare",
		"disk_format":      "qcow2",
		"min_disk_gb":      20,
		"min_ram_mb":       1024,
		"protected":        true,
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

	got := map[string]interface{}{}
	for _, p := range api.patches {
		got[p["path"].(string)] = p["value"]
	}
	want := map[string]interface{}{"/min_disk": float64(20), "/min_ram": float64(1024), "/protected": true}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("unexpected patches: want %v, got %v", want, got)
	}
	if newState.Attributes["min_disk_gb"] != "20" || newState.Attributes["protected"] != "true" {
		t.Errorf("unexpected state: %v", newState.Attributes)
	}
}

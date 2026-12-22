package ecl

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform/config"
	"github.com/hashicorp/terraform/helper/schema"
	"github.com/hashicorp/terraform/terraform"
	"github.com/nttcom/eclcloud/v3"
)

// fakeVolumeAPI is a minimal in-memory Cinder endpoint.
type fakeVolumeAPI struct {
	mu          sync.Mutex
	size        int
	status      string
	extendPolls int // number of GETs that still report "extending"
	extendCalls []int
	extendError int // HTTP status to fail extend requests with
	updates     []map[string]interface{}
	extra       map[string]interface{}
}

func (f *fakeVolumeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	body, _ := io.ReadAll(r.Body)
	w.Header().Set("Content-Type", "application/json")

	switch {
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/action"):
		var req struct {
			Extend struct {
				NewSize int `json:"new_size"`
			} `json:"os-extend"`
		}
		_ = json.Unmarshal(body, &req)
		f.extendCalls = append(f.extendCalls, req.Extend.NewSize)
		if f.extendError != 0 {
			w.WriteHeader(f.extendError)
			return
		}
		f.size = req.Extend.NewSize
		f.status = "extending"
		w.WriteHeader(http.StatusAccepted)
	case r.Method == http.MethodPut:
		var req struct {
			Volume map[string]interface{} `json:"volume"`
		}
		_ = json.Unmarshal(body, &req)
		f.updates = append(f.updates, req.Volume)
		f.writeVolume(w)
	case r.Method == http.MethodGet:
		if f.status == "extending" {
			if f.extendPolls > 0 {
				f.extendPolls--
			} else {
				f.status = "available"
			}
		}
		f.writeVolume(w)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakeVolumeAPI) writeVolume(w http.ResponseWriter) {
	vol := map[string]interface{}{
		"id":                  "vol-1",
		"name":                "vol",
		"description":         "",
		"size":                f.size,
		"status":              f.status,
		"availability_zone":   "zone-1",
		"volume_type":         "standard",
		"metadata":            map[string]string{},
		"attachments":         []interface{}{},
		"snapshot_id":         nil,
		"source_volid":        nil,
		"consistencygroup_id": nil,
	}
	for k, v := range f.extra {
		vol[k] = v
	}
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"volume": vol})
}

func newVolumeTestMeta(t *testing.T, api *fakeVolumeAPI) *Config {
	t.Helper()

	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)

	pc := &eclcloud.ProviderClient{HTTPClient: *srv.Client()}
	pc.EndpointLocator = func(eclcloud.EndpointOpts) (string, error) {
		return srv.URL + "/v2/", nil
	}

	old := volumeV2ExtendPollDelay
	volumeV2ExtendPollDelay = 0
	t.Cleanup(func() { volumeV2ExtendPollDelay = old })

	return &Config{OsClient: pc, Region: "RegionOne"}
}

func volumeInstanceState(size string) *terraform.InstanceState {
	return &terraform.InstanceState{
		ID: "vol-1",
		Attributes: map[string]string{
			"id":     "vol-1",
			"size":   size,
			"name":   "vol",
			"region": "RegionOne",
		},
	}
}

func volumeResourceConfig(size int) *terraform.ResourceConfig {
	return newUnitTestResourceConfig(map[string]interface{}{
		"size": size,
		"name": "vol",
	})
}

func newUnitTestResourceConfig(raw map[string]interface{}) *terraform.ResourceConfig {
	rc, err := config.NewRawConfig(raw)
	if err != nil {
		panic(err)
	}
	return terraform.NewResourceConfig(rc)
}

func TestComputeVolumeV2SchemaExtendAndSnapshotFields(t *testing.T) {
	r := resourceComputeVolumeV2()

	size := r.Schema["size"]
	if size.ForceNew {
		t.Error("size must not be ForceNew so that volumes can be extended in place")
	}
	if !size.Required || size.ValidateFunc == nil {
		t.Fatal("size must be required and validated")
	}
	for _, v := range []int{1, 7, 20, 123} {
		if _, errs := size.ValidateFunc(v, "size"); len(errs) != 0 {
			t.Errorf("size %d should be valid: %v", v, errs)
		}
	}
	for _, v := range []int{0, -5} {
		if _, errs := size.ValidateFunc(v, "size"); len(errs) == 0 {
			t.Errorf("size %d should be invalid", v)
		}
	}

	for _, k := range []string{"snapshot_id", "source_volid", "consistencygroup_id"} {
		s, ok := r.Schema[k]
		if !ok {
			t.Fatalf("schema is missing %q", k)
		}
		if s.Type != schema.TypeString || !s.Optional || !s.ForceNew {
			t.Errorf("%s must be an Optional, ForceNew string", k)
		}
	}

	if r.Timeouts == nil || r.Timeouts.Update == nil {
		t.Error("an update timeout must be defined for volume extension")
	}
}

func TestValidateVolumeV2SizeChange(t *testing.T) {
	if err := validateVolumeV2SizeChange(10, 20); err != nil {
		t.Errorf("extending must be allowed: %s", err)
	}
	if err := validateVolumeV2SizeChange(10, 10); err != nil {
		t.Errorf("same size must be allowed: %s", err)
	}
	if err := validateVolumeV2SizeChange(20, 10); err == nil || !strings.Contains(err.Error(), "shrunk") {
		t.Errorf("shrinking must be rejected with a clear error, got %v", err)
	}
}

func TestComputeVolumeV2UpdateExtendsVolume(t *testing.T) {
	api := &fakeVolumeAPI{size: 10, status: "available", extendPolls: 1}
	meta := newVolumeTestMeta(t, api)
	r := resourceComputeVolumeV2()
	state := volumeInstanceState("10")

	diff, err := r.Diff(state, volumeResourceConfig(20), meta)
	if err != nil {
		t.Fatal(err)
	}
	if diff == nil || diff.RequiresNew() {
		t.Fatalf("a size increase must be an in-place update, diff: %v", diff)
	}

	newState, err := r.Apply(state, diff, meta)
	if err != nil {
		t.Fatal(err)
	}

	if len(api.extendCalls) != 1 || api.extendCalls[0] != 20 {
		t.Fatalf("expected one extend call to 20 GB, got %v", api.extendCalls)
	}
	if len(api.updates) != 0 {
		t.Errorf("no metadata update expected for a size-only change, got %v", api.updates)
	}
	if got := newState.Attributes["size"]; got != "20" {
		t.Errorf("state size = %q, want 20", got)
	}
}

func TestComputeVolumeV2DiffRejectsShrink(t *testing.T) {
	api := &fakeVolumeAPI{size: 20, status: "available"}
	meta := newVolumeTestMeta(t, api)
	r := resourceComputeVolumeV2()

	_, err := r.Diff(volumeInstanceState("20"), volumeResourceConfig(10), meta)
	if err == nil || !strings.Contains(err.Error(), "shrunk") {
		t.Fatalf("expected shrink error at plan time, got %v", err)
	}
	if len(api.extendCalls) != 0 {
		t.Errorf("no API call may be made when shrinking: %v", api.extendCalls)
	}
}

func TestComputeVolumeV2UpdateReportsExtendError(t *testing.T) {
	api := &fakeVolumeAPI{size: 10, status: "available", extendError: http.StatusBadRequest}
	meta := newVolumeTestMeta(t, api)
	r := resourceComputeVolumeV2()
	state := volumeInstanceState("10")

	diff, err := r.Diff(state, volumeResourceConfig(20), meta)
	if err != nil {
		t.Fatal(err)
	}
	_, err = r.Apply(state, diff, meta)
	if err == nil || !strings.Contains(err.Error(), "extending") {
		t.Fatalf("expected an extend error, got %v", err)
	}
}

func TestComputeVolumeV2ReadSetsSnapshotSourceAndConsistencyGroup(t *testing.T) {
	api := &fakeVolumeAPI{
		size:   10,
		status: "available",
		extra: map[string]interface{}{
			"snapshot_id":         "snap-1",
			"source_volid":        "vol-0",
			"consistencygroup_id": "cg-1",
		},
	}
	meta := newVolumeTestMeta(t, api)
	r := resourceComputeVolumeV2()

	d := r.Data(volumeInstanceState("10"))
	if err := r.Read(d, meta); err != nil {
		t.Fatal(err)
	}

	for k, want := range map[string]string{
		"snapshot_id":         "snap-1",
		"source_volid":        "vol-0",
		"consistencygroup_id": "cg-1",
	} {
		if got := d.Get(k).(string); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if got := d.Get("size").(int); got != 10 {
		t.Errorf("size = %d, want 10", got)
	}
}

func TestComputeVolumeV2ImportRestoresImageID(t *testing.T) {
	api := &fakeVolumeAPI{
		size:   40,
		status: "available",
		extra: map[string]interface{}{
			"volume_image_metadata": map[string]string{"image_id": "img-1"},
		},
	}
	meta := newVolumeTestMeta(t, api)
	r := resourceComputeVolumeV2()

	d := r.Data(&terraform.InstanceState{ID: "vol-1", Attributes: map[string]string{}})
	out, err := r.Importer.State(d, meta)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Fatalf("expected 1 imported resource, got %d", len(out))
	}
	if got := out[0].Get("image_id").(string); got != "img-1" {
		t.Errorf("image_id = %q, want img-1", got)
	}
}

func TestComputeVolumeV2ImportWithoutImageMetadata(t *testing.T) {
	api := &fakeVolumeAPI{size: 40, status: "available"}
	meta := newVolumeTestMeta(t, api)
	r := resourceComputeVolumeV2()

	d := r.Data(&terraform.InstanceState{ID: "vol-1", Attributes: map[string]string{}})
	out, err := r.Importer.State(d, meta)
	if err != nil {
		t.Fatal(err)
	}
	if got := out[0].Get("image_id").(string); got != "" {
		t.Errorf("image_id = %q, want empty", got)
	}
}

package ecl

import (
	"reflect"
	"testing"

	"github.com/hashicorp/terraform/helper/schema"
	"github.com/nttcom/eclcloud/v3/ecl/compute/v2/extensions/bootfromvolume"
	"github.com/nttcom/eclcloud/v3/ecl/compute/v2/extensions/volumeattach"
	"github.com/nttcom/eclcloud/v3/ecl/network/v2/ports"
)

func TestComputeInstanceV2BlockDeviceSchemaFields(t *testing.T) {
	elem := resourceComputeInstanceV2().Schema["block_device"].Elem.(*schema.Resource)

	for _, k := range []string{"guest_format", "device_type", "disk_bus"} {
		s, ok := elem.Schema[k]
		if !ok {
			t.Fatalf("block_device is missing %q", k)
		}
		if s.Type != schema.TypeString || !s.Optional || !s.ForceNew {
			t.Errorf("block_device.%s must be an Optional, ForceNew string", k)
		}
	}
}

func TestResourceInstanceBlockDevicesV2(t *testing.T) {
	devices, err := resourceInstanceBlockDevicesV2(nil, []interface{}{
		map[string]interface{}{
			"uuid":                  "vol-1",
			"volume_size":           40,
			"boot_index":            0,
			"delete_on_termination": true,
			"source_type":           "volume",
			"destination_type":      "volume",
			"guest_format":          "ext4",
			"device_type":           "disk",
			"disk_bus":              "virtio",
		},
		map[string]interface{}{
			"uuid":                  "",
			"volume_size":           10,
			"boot_index":            -1,
			"delete_on_termination": false,
			"source_type":           "blank",
			"destination_type":      "local",
			"guest_format":          "",
			"device_type":           "",
			"disk_bus":              "",
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []bootfromvolume.BlockDevice{
		{
			SourceType:          bootfromvolume.SourceVolume,
			DestinationType:     bootfromvolume.DestinationVolume,
			UUID:                "vol-1",
			VolumeSize:          40,
			BootIndex:           0,
			DeleteOnTermination: true,
			GuestFormat:         "ext4",
			DeviceType:          "disk",
			DiskBus:             "virtio",
		},
		{
			SourceType:      bootfromvolume.SourceBlank,
			DestinationType: bootfromvolume.DestinationLocal,
			VolumeSize:      10,
			BootIndex:       -1,
		},
	}
	if !reflect.DeepEqual(devices, want) {
		t.Fatalf("unexpected block devices:\nwant %+v\ngot  %+v", want, devices)
	}
}

func TestResourceInstanceBlockDevicesV2UnknownTypes(t *testing.T) {
	base := func(src, dst string) []interface{} {
		return []interface{}{map[string]interface{}{
			"uuid": "x", "volume_size": 1, "boot_index": 0, "delete_on_termination": false,
			"source_type": src, "destination_type": dst,
		}}
	}
	if _, err := resourceInstanceBlockDevicesV2(nil, base("bogus", "volume")); err == nil {
		t.Error("expected error for unknown source type")
	}
	if _, err := resourceInstanceBlockDevicesV2(nil, base("volume", "bogus")); err == nil {
		t.Error("expected error for unknown destination type")
	}
}

func TestFlattenInstanceBlockDevicesV2ImportDefaults(t *testing.T) {
	attachments := []volumeattach.VolumeAttachment{
		{VolumeID: "vol-data", Device: "/dev/vdb"},
		{VolumeID: "vol-root", Device: "/dev/vda"},
	}
	sizes := map[string]int{"vol-root": 40, "vol-data": 100}

	got := flattenInstanceBlockDevicesV2(attachments, sizes, nil)
	want := []map[string]interface{}{
		{
			"uuid": "vol-root", "volume_size": 40, "source_type": "volume",
			"destination_type": "volume", "boot_index": 0, "delete_on_termination": false,
			"guest_format": "", "device_type": "", "disk_bus": "",
		},
		{
			"uuid": "vol-data", "volume_size": 100, "source_type": "volume",
			"destination_type": "volume", "boot_index": -1, "delete_on_termination": false,
			"guest_format": "", "device_type": "", "disk_bus": "",
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected block devices:\nwant %+v\ngot  %+v", want, got)
	}
}

func TestFlattenInstanceBlockDevicesV2PreservesState(t *testing.T) {
	attachments := []volumeattach.VolumeAttachment{
		{VolumeID: "vol-root", Device: "/dev/vda"},
		{VolumeID: "vol-new", Device: "/dev/vdb"},
	}
	sizes := map[string]int{"vol-root": 40, "vol-new": 10}
	existing := []interface{}{
		map[string]interface{}{
			"uuid": "vol-root", "volume_size": 40, "source_type": "image",
			"destination_type": "volume", "boot_index": 0, "delete_on_termination": true,
			"guest_format": "ext4", "device_type": "disk", "disk_bus": "virtio",
		},
	}

	got := flattenInstanceBlockDevicesV2(attachments, sizes, existing)
	if len(got) != 2 {
		t.Fatalf("expected 2 devices, got %d", len(got))
	}
	if !reflect.DeepEqual(got[0], existing[0].(map[string]interface{})) {
		t.Errorf("state entry was not preserved: %+v", got[0])
	}
	if got[1]["uuid"] != "vol-new" || got[1]["boot_index"] != -1 || got[1]["source_type"] != "volume" {
		t.Errorf("unexpected defaults for new entry: %+v", got[1])
	}
}

func TestGetInstanceAddressesIsDeterministic(t *testing.T) {
	nic := func(addr, mac string) []interface{} {
		return []interface{}{map[string]interface{}{
			"addr": addr, "version": float64(4),
			"OS-EXT-IPS:type": "fixed", "OS-EXT-IPS-MAC:mac_addr": mac,
		}}
	}
	addresses := map[string]interface{}{
		"private": nic("10.0.0.5", "fa:16:3e:00:00:01"),
		"public":  nic("203.0.113.5", "fa:16:3e:00:00:02"),
		"alpha":   nic("192.0.2.5", "fa:16:3e:00:00:03"),
		"zulu":    nic("198.51.100.5", "fa:16:3e:00:00:04"),
	}

	wantOrder := []string{"alpha", "private", "public", "zulu"}
	for i := 0; i < 50; i++ {
		got := getInstanceAddresses(addresses)
		names := make([]string, len(got))
		for j, a := range got {
			names[j] = a.NetworkName
		}
		if !reflect.DeepEqual(names, wantOrder) {
			t.Fatalf("iteration %d: want order %v, got %v", i, wantOrder, names)
		}
	}

	got := getInstanceAddresses(addresses)
	if got[1].InstanceNICs[0].FixedIPv4 != "10.0.0.5" || got[1].InstanceNICs[0].MAC != "fa:16:3e:00:00:01" {
		t.Errorf("unexpected NIC for private: %+v", got[1].InstanceNICs)
	}
}

func TestFindPortIDByMAC(t *testing.T) {
	allPorts := []ports.Port{
		{ID: "port-a", MACAddress: "fa:16:3e:00:00:01"},
		{ID: "port-b", MACAddress: "FA:16:3E:00:00:02"},
		{ID: "port-c", MACAddress: "fa:16:3e:00:00:03"},
		{ID: "port-d", MACAddress: "fa:16:3e:00:00:03"},
	}

	cases := map[string]string{
		"fa:16:3e:00:00:01": "port-a",
		"fa:16:3e:00:00:02": "port-b", // case-insensitive
		"fa:16:3e:00:00:03": "",       // ambiguous
		"fa:16:3e:00:00:99": "",       // unknown
		"":                  "",
	}
	for mac, want := range cases {
		if got := findPortIDByMAC(allPorts, mac); got != want {
			t.Errorf("findPortIDByMAC(%q) = %q, want %q", mac, got, want)
		}
	}
}

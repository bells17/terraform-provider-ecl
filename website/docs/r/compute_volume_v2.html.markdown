---
layout: "ecl"
page_title: "Enterprise Cloud: ecl_compute_volume_v2"
sidebar_current: "docs-ecl-resource-compute-volume-v2"
description: |-
  Manages a V2 volume resource within Enterprise Cloud.
---

# ecl\_compute\_volume\_v2

Manages a V2 volume resource within Enterprise Cloud.

## Example Usage

```hcl
resource "ecl_compute_volume_v2" "volume_1" {
  name        = "volume_1"
  description = "new volume"
  size        = 15
}
```

## Argument Reference

The following arguments are supported:

* `region` - (Optional, **DEPRECATED**) The region in which to create the volume. If
    omitted, the `region` argument of the provider is used. Changing this
    creates a new volume.

* `size` - (Required) The size of the volume (in gigabytes). Must be at least 1.
    Increasing this extends the existing volume in place and waits for it to
    return to `available` or `in-use`. Volumes cannot be shrunk: a smaller size
    is rejected at plan time. Which sizes are actually accepted (for example
    the fixed sizes offered by Smart Data Platform such as 15, 40, 80, 100, 300,
    500, 1024, 2048, 3072 and 4096) depends on the platform and volume type and
    is enforced by the API.

* `name` - (Optional) A unique name for the volume. Changing this updates the
    volume's name.

* `description` - (Optional) A description of the volume. Changing this updates
    the volume's description.

* `availability_zone` - (Optional) The availability zone for the volume.
    Changing this creates a new volume.

* `metadata` - (Optional) Metadata key/value pairs to associate with the volume.
    Changing this updates the existing volume metadata.

* `image_id` - (Optional) The image ID from which to create the volume.
    Changing this creates a new volume.

* `volume_type` - (Optional) The type of volume to create.
    Changing this creates a new volume.

* `source_replica` - (Optional) The volume ID to replicate with.

* `snapshot_id` - (Optional) The snapshot ID from which to create the volume.
    Changing this creates a new volume.

* `source_volid` - (Optional) The volume ID from which to create the volume.
    Changing this creates a new volume.

* `consistencygroup_id` - (Optional) The consistency group ID in which to
    create the volume. Changing this creates a new volume.


## Attributes Reference

The following attributes are exported:

* `region` - See Argument Reference above.
* `availability_zone` - See Argument Reference above.
* `metadata` - See Argument Reference above.
* `volume_type` - See Argument Reference above.
* `snapshot_id` - See Argument Reference above.
* `source_volid` - See Argument Reference above.
* `consistencygroup_id` - See Argument Reference above.
* `attachment` - If a volume is attached to an instance, this attribute will
    display the Attachment ID, Instance ID, and the Device as the Instance
    sees it.

## Import

Volumes can be imported using the `id`, e.g.

```
$ terraform import ecl_compute_volume_v2.volume_1 <volume-id>
```

On import, `image_id` is restored from the volume's image metadata when the
volume was created from an image. `image_name` and `source_replica` cannot be
restored.

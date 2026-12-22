package ecl

import (
	"bytes"
	"fmt"
	"log"
	"time"

	"github.com/hashicorp/terraform/helper/hashcode"
	"github.com/hashicorp/terraform/helper/resource"
	"github.com/hashicorp/terraform/helper/schema"
	"github.com/hashicorp/terraform/helper/validation"
	"github.com/nttcom/eclcloud/v3"
	"github.com/nttcom/eclcloud/v3/ecl/compute/v2/extensions/volumeattach"
	"github.com/nttcom/eclcloud/v3/ecl/compute/v2/images"
	"github.com/nttcom/eclcloud/v3/ecl/computevolume/extensions/volumeactions"
	"github.com/nttcom/eclcloud/v3/ecl/computevolume/v2/volumes"
)

// volumeV2ExtendPollDelay is the initial delay before polling a volume that is
// being extended. It is a variable so that tests can shorten it.
var volumeV2ExtendPollDelay = 5 * time.Second

func resourceComputeVolumeV2() *schema.Resource {
	return &schema.Resource{
		Create: resourceComputeVolumeV2Create,
		Read:   resourceComputeVolumeV2Read,
		Update: resourceComputeVolumeV2Update,
		Delete: resourceComputeVolumeV2Delete,
		Importer: &schema.ResourceImporter{
			State: resourceComputeVolumeV2Import,
		},

		CustomizeDiff: resourceComputeVolumeV2CustomizeDiff,

		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(10 * time.Minute),
			Update: schema.DefaultTimeout(10 * time.Minute),
			Delete: schema.DefaultTimeout(10 * time.Minute),
		},

		Schema: map[string]*schema.Schema{
			"region": &schema.Schema{
				Type:       schema.TypeString,
				Optional:   true,
				Computed:   true,
				ForceNew:   true,
				Deprecated: "This attribute is not used to set up the resource.",
			},
			"size": &schema.Schema{
				Type:         schema.TypeInt,
				Required:     true,
				ValidateFunc: validation.IntAtLeast(1),
			},
			"name": &schema.Schema{
				Type:     schema.TypeString,
				Optional: true,
			},
			"description": &schema.Schema{
				Type:     schema.TypeString,
				Optional: true,
			},
			"availability_zone": &schema.Schema{
				Type:     schema.TypeString,
				Optional: true,
				ForceNew: true,
				Computed: true,
			},
			"metadata": &schema.Schema{
				Type:     schema.TypeMap,
				Optional: true,
				Computed: true,
			},
			"image_id": &schema.Schema{
				Type:     schema.TypeString,
				Optional: true,
				ForceNew: true,
			},
			"image_name": &schema.Schema{
				Type:     schema.TypeString,
				Optional: true,
				ForceNew: true,
			},
			"volume_type": &schema.Schema{
				Type:     schema.TypeString,
				Optional: true,
				ForceNew: true,
				Computed: true,
			},
			"source_replica": &schema.Schema{
				Type:     schema.TypeString,
				Optional: true,
				ForceNew: true,
			},
			"snapshot_id": &schema.Schema{
				Type:     schema.TypeString,
				Optional: true,
				ForceNew: true,
			},
			"source_volid": &schema.Schema{
				Type:     schema.TypeString,
				Optional: true,
				ForceNew: true,
			},
			"consistencygroup_id": &schema.Schema{
				Type:     schema.TypeString,
				Optional: true,
				ForceNew: true,
			},
			"attachment": &schema.Schema{
				Type:     schema.TypeSet,
				Computed: true,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"id": &schema.Schema{
							Type:     schema.TypeString,
							Computed: true,
						},
						"instance_id": &schema.Schema{
							Type:     schema.TypeString,
							Computed: true,
						},
						"device": &schema.Schema{
							Type:     schema.TypeString,
							Computed: true,
						},
					},
				},
				Set: resourceVolumeV2AttachmentHash,
			},
		},
	}
}

func resourceContainerMetadataV2(d *schema.ResourceData) map[string]string {
	m := make(map[string]string)
	for key, val := range d.Get("metadata").(map[string]interface{}) {
		m[key] = val.(string)
	}
	return m
}

func getVolumeImageID(client *eclcloud.ServiceClient, d *schema.ResourceData) (string, error) {
	// If image_id is specified(regardless of image_name), return the image_id
	if imageID := d.Get("image_id").(string); imageID != "" {
		return imageID, nil
	}

	// if image_id is not specified and image_name is specified, return image_id which is found by image_name
	if imageName := d.Get("image_name").(string); imageName != "" {
		return images.IDFromName(client, imageName)
	}

	// in case both are not specified, return blank string
	return "", nil
}

func resourceComputeVolumeV2Create(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*Config)
	computeVolumeClient, err := config.computeVolumeV2Client(GetRegion(d, config))
	if err != nil {
		return fmt.Errorf("Error creating ECL compute volume client: %s", err)
	}

	computeClient, err := config.computeV2Client(GetRegion(d, config))
	if err != nil {
		return fmt.Errorf("Error creating ECL compute client: %s", err)
	}

	imageID, err := getVolumeImageID(computeClient, d)
	if err != nil {
		return err
	}

	createOpts := &volumes.CreateOpts{
		AvailabilityZone: d.Get("availability_zone").(string),
		Description:      d.Get("description").(string),
		ImageID:          imageID,
		Metadata:         resourceContainerMetadataV2(d),
		Name:             d.Get("name").(string),
		Size:             d.Get("size").(int),
		VolumeType:       d.Get("volume_type").(string),

		SnapshotID:         d.Get("snapshot_id").(string),
		SourceVolID:        d.Get("source_volid").(string),
		ConsistencyGroupID: d.Get("consistencygroup_id").(string),
	}

	log.Printf("[DEBUG] Create Options: %#v", createOpts)
	v, err := volumes.Create(computeVolumeClient, createOpts).Extract()
	if err != nil {
		return fmt.Errorf("Error creating ECL compute volume: %s", err)
	}

	// Store the ID now
	d.SetId(v.ID)

	log.Printf("[INFO] Volume ID: %s", v.ID)

	// Wait for the volume to become available.
	log.Printf(
		"[DEBUG] Waiting for volume (%s) to become available",
		v.ID)

	stateConf := &resource.StateChangeConf{
		Pending:    []string{"downloading", "creating"},
		Target:     []string{"available"},
		Refresh:    VolumeV2StateRefreshFunc(computeVolumeClient, v.ID),
		Timeout:    d.Timeout(schema.TimeoutCreate),
		Delay:      10 * time.Second,
		MinTimeout: 3 * time.Second,
	}

	_, err = stateConf.WaitForState()
	if err != nil {
		return fmt.Errorf(
			"Error waiting for volume (%s) to become ready: %s",
			v.ID, err)
	}

	return resourceComputeVolumeV2Read(d, meta)
}

func resourceComputeVolumeV2Read(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*Config)
	computeVolumeClient, err := config.computeVolumeV2Client(GetRegion(d, config))
	if err != nil {
		return fmt.Errorf("Error creating ECL compute volume client: %s", err)
	}

	v, err := volumes.Get(computeVolumeClient, d.Id()).Extract()
	if err != nil {
		return CheckDeleted(d, err, "volume")
	}

	log.Printf("[DEBUG] Retrieved volume %s: %+v", d.Id(), v)

	d.Set("size", v.Size)
	d.Set("description", v.Description)
	d.Set("availability_zone", v.AvailabilityZone)
	d.Set("name", v.Name)
	d.Set("volume_type", v.VolumeType)
	d.Set("metadata", v.Metadata)
	d.Set("snapshot_id", v.SnapshotID)
	d.Set("source_volid", v.SourceVolID)
	d.Set("consistencygroup_id", v.ConsistencyGroupID)
	d.Set("region", GetRegion(d, config))

	attachments := make([]map[string]interface{}, len(v.Attachments))
	for i, attachment := range v.Attachments {
		attachments[i] = make(map[string]interface{})
		attachments[i]["id"] = attachment.ID
		attachments[i]["instance_id"] = attachment.ServerID
		attachments[i]["device"] = attachment.Device
		log.Printf("[DEBUG] attachment: %v", attachment)
	}
	d.Set("attachment", attachments)

	return nil
}

func resourceComputeVolumeV2Update(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*Config)
	computeVolumeClient, err := config.computeVolumeV2Client(GetRegion(d, config))
	if err != nil {
		return fmt.Errorf("Error creating ECL compute volume client: %s", err)
	}

	var updateOpts = volumes.UpdateOpts{}
	needsUpdate := false

	if d.HasChange("name") {
		name := d.Get("name").(string)
		updateOpts.Name = &name
		needsUpdate = true
	}

	if d.HasChange("description") {
		description := d.Get("description").(string)
		updateOpts.Description = &description
		needsUpdate = true
	}

	if d.HasChange("metadata") {
		metadata := resourceVolumeMetadataV2(d)
		updateOpts.Metadata = &metadata
		needsUpdate = true
	}

	if needsUpdate {
		_, err = volumes.Update(computeVolumeClient, d.Id(), updateOpts).Extract()
		if err != nil {
			return fmt.Errorf("Error updating ECL compute volume: %s", err)
		}
	}

	if d.HasChange("size") {
		oldSize, newSize := d.GetChange("size")
		if err := validateVolumeV2SizeChange(oldSize.(int), newSize.(int)); err != nil {
			return err
		}

		log.Printf("[DEBUG] Extending volume %s from %d GB to %d GB", d.Id(), oldSize.(int), newSize.(int))
		extendOpts := volumeactions.ExtendSizeOpts{NewSize: newSize.(int)}
		if err := volumeactions.ExtendSize(computeVolumeClient, d.Id(), extendOpts).ExtractErr(); err != nil {
			return fmt.Errorf("Error extending ECL compute volume (%s): %s", d.Id(), err)
		}

		stateConf := &resource.StateChangeConf{
			Pending:    []string{"extending"},
			Target:     []string{"available", "in-use"},
			Refresh:    VolumeV2StateRefreshFunc(computeVolumeClient, d.Id()),
			Timeout:    d.Timeout(schema.TimeoutUpdate),
			Delay:      volumeV2ExtendPollDelay,
			MinTimeout: 3 * time.Second,
		}

		if _, err := stateConf.WaitForState(); err != nil {
			return fmt.Errorf("Error waiting for volume (%s) to finish extending: %s", d.Id(), err)
		}
	}

	return resourceComputeVolumeV2Read(d, meta)
}

// validateVolumeV2SizeChange rejects shrinking a volume, because Cinder only
// supports extending volumes.
func validateVolumeV2SizeChange(oldSize, newSize int) error {
	if newSize < oldSize {
		return fmt.Errorf(
			"Volumes cannot be shrunk: size can only be increased (current: %d GB, requested: %d GB)",
			oldSize, newSize)
	}
	return nil
}

func resourceComputeVolumeV2CustomizeDiff(d *schema.ResourceDiff, meta interface{}) error {
	// Nothing to compare while the resource is being created.
	if d.Id() == "" || !d.HasChange("size") {
		return nil
	}

	oldSize, newSize := d.GetChange("size")
	return validateVolumeV2SizeChange(oldSize.(int), newSize.(int))
}

// resourceComputeVolumeV2Import imports a volume and restores the image_id the
// volume was created from, which the volume API only reports through
// volume_image_metadata.
func resourceComputeVolumeV2Import(d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
	if err := resourceComputeVolumeV2Read(d, meta); err != nil {
		return nil, err
	}
	if d.Id() == "" {
		return nil, fmt.Errorf("volume not found")
	}

	config := meta.(*Config)
	client, err := config.computeVolumeV2Client(GetRegion(d, config))
	if err != nil {
		return nil, fmt.Errorf("Error creating ECL compute volume client: %s", err)
	}

	// ExtractInto already unwraps the top-level "volume" key.
	var body struct {
		ImageMetadata map[string]string `json:"volume_image_metadata"`
	}
	if err := volumes.Get(client, d.Id()).ExtractInto(&body); err != nil {
		return nil, CheckDeleted(d, err, "volume")
	}

	if imageID := body.ImageMetadata["image_id"]; imageID != "" {
		d.Set("image_id", imageID)
	}

	return []*schema.ResourceData{d}, nil
}

func resourceComputeVolumeV2Delete(d *schema.ResourceData, meta interface{}) error {
	config := meta.(*Config)
	computeVolumeClient, err := config.computeVolumeV2Client(GetRegion(d, config))
	if err != nil {
		return fmt.Errorf("Error creating ECL compute volume client: %s", err)
	}

	v, err := volumes.Get(computeVolumeClient, d.Id()).Extract()
	if err != nil {
		return CheckDeleted(d, err, "volume")
	}

	// make sure this volume is detached from all instances before deleting
	if len(v.Attachments) > 0 {
		log.Printf("[DEBUG] detaching volumes")
		if computeClient, err := config.computeV2Client(GetRegion(d, config)); err != nil {
			return err
		} else {
			for _, volumeAttachment := range v.Attachments {
				log.Printf("[DEBUG] Attachment: %v", volumeAttachment)
				if err := volumeattach.Delete(computeClient, volumeAttachment.ServerID, volumeAttachment.ID).ExtractErr(); err != nil {
					return err
				}
			}

			stateConf := &resource.StateChangeConf{
				Pending:    []string{"in-use", "attaching", "detaching"},
				Target:     []string{"available"},
				Refresh:    VolumeV2StateRefreshFunc(computeVolumeClient, d.Id()),
				Timeout:    10 * time.Minute,
				Delay:      10 * time.Second,
				MinTimeout: 3 * time.Second,
			}

			_, err = stateConf.WaitForState()
			if err != nil {
				return fmt.Errorf(
					"Error waiting for volume (%s) to become available: %s",
					d.Id(), err)
			}
		}
	}

	// It's possible that this volume was used as a boot device and is currently
	// in a "deleting" state from when the instance was terminated.
	// If this is true, just move on. It'll eventually delete.
	if v.Status != "deleting" {
		if err := volumes.Delete(computeVolumeClient, d.Id()).ExtractErr(); err != nil {
			return CheckDeleted(d, err, "volume")
		}
	}

	// Wait for the volume to delete before moving on.
	log.Printf("[DEBUG] Waiting for volume (%s) to delete", d.Id())

	stateConf := &resource.StateChangeConf{
		Pending:    []string{"deleting", "downloading", "available"},
		Target:     []string{"deleted"},
		Refresh:    VolumeV2StateRefreshFunc(computeVolumeClient, d.Id()),
		Timeout:    d.Timeout(schema.TimeoutDelete),
		Delay:      10 * time.Second,
		MinTimeout: 3 * time.Second,
	}

	_, err = stateConf.WaitForState()
	if err != nil {
		return fmt.Errorf(
			"Error waiting for volume (%s) to delete: %s",
			d.Id(), err)
	}

	d.SetId("")
	return nil
}

func resourceVolumeMetadataV2(d *schema.ResourceData) map[string]string {
	m := make(map[string]string)
	for key, val := range d.Get("metadata").(map[string]interface{}) {
		m[key] = val.(string)
	}
	return m
}

// VolumeV2StateRefreshFunc returns a resource.StateRefreshFunc
// that is used to watch an ECL volume.
func VolumeV2StateRefreshFunc(client *eclcloud.ServiceClient, volumeID string) resource.StateRefreshFunc {
	return func() (interface{}, string, error) {
		v, err := volumes.Get(client, volumeID).Extract()
		if err != nil {
			if _, ok := err.(eclcloud.ErrDefault404); ok {
				return v, "deleted", nil
			}
			return nil, "", err
		}

		if v.Status == "error" {
			return v, v.Status, fmt.Errorf("There was an error creating the volume. " +
				"Please check with your cloud admin.")
		}

		return v, v.Status, nil
	}
}

func resourceVolumeV2AttachmentHash(v interface{}) int {
	var buf bytes.Buffer
	m := v.(map[string]interface{})
	if m["instance_id"] != nil {
		buf.WriteString(fmt.Sprintf("%s-", m["instance_id"].(string)))
	}
	return hashcode.String(buf.String())
}

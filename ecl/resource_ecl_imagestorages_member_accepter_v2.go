package ecl

import (
	"fmt"
	"log"
	"time"

	"github.com/hashicorp/terraform/helper/schema"
	"github.com/hashicorp/terraform/helper/validation"
)

func resourceImageStoragesMemberAccepterV2() *schema.Resource {
	return &schema.Resource{
		Create: resourceImageStoragesMemberAccepterV2Create,
		Read:   resourceImageStoragesMemberV2Read,
		Update: resourceImageStoragesMemberV2Update,
		Delete: resourceImageStoragesMemberAccepterV2Delete,
		Importer: &schema.ResourceImporter{
			State: resourceImageStoragesMemberAccepterV2Import,
		},

		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(30 * time.Minute),
		},

		Schema: map[string]*schema.Schema{
			"region": &schema.Schema{
				Type:       schema.TypeString,
				Optional:   true,
				Computed:   true,
				ForceNew:   true,
				Deprecated: "This attribute is not used to set up the resource.",
			},

			"image_member_id": &schema.Schema{
				Type:     schema.TypeString,
				Required: true,
				ForceNew: true,
			},

			"status": &schema.Schema{
				Type:     schema.TypeString,
				Required: true,
				ValidateFunc: validation.StringInSlice([]string{
					"accepted", "rejected",
				}, true),
			},
		},
	}
}

// resourceImageStoragesMemberAccepterV2Import accepts an ID of the form
// "<image_id>/<member_id>" and restores image_member_id, which Read does not
// populate but which is a required, ForceNew attribute.
func resourceImageStoragesMemberAccepterV2Import(d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
	if _, _, err := imageStoragesMemberV2ParseID(d.Id()); err != nil {
		return nil, fmt.Errorf("invalid import ID %q, expected <image_id>/<member_id>: %s", d.Id(), err)
	}

	d.Set("image_member_id", d.Id())

	return []*schema.ResourceData{d}, nil
}

func resourceImageStoragesMemberAccepterV2Create(d *schema.ResourceData, meta interface{}) error {
	id := d.Get("image_member_id").(string)
	d.SetId(id)

	return resourceImageStoragesMemberV2Update(d, meta)
}

func resourceImageStoragesMemberAccepterV2Delete(d *schema.ResourceData, meta interface{}) error {
	log.Printf("[WARN] Will not delete Image Member. Terraform will remove this resource from the state file, however resources may remain.")
	return nil
}

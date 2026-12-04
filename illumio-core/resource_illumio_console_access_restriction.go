// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"fmt"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/illumio/terraform-provider-illumio-core/models"
)

const consoleAccessRestrictionResourceName = "illumio-core_console_access_restriction"

var consoleEnforcementExclusions = []string{"user_sessions", "api_keys"}

func resourceIllumioConsoleAccessRestriction() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIllumioConsoleAccessRestrictionCreate,
		ReadContext:   resourceIllumioConsoleAccessRestrictionRead,
		UpdateContext: resourceIllumioConsoleAccessRestrictionUpdate,
		DeleteContext: resourceIllumioConsoleAccessRestrictionDelete,

		SchemaVersion: 1,
		Description: "Manages an access restriction of the Illumio Console: a named list of IP addresses and " +
			"CIDR blocks that users, service accounts and API keys referencing it may connect from. An " +
			"access restriction that already exists with the same name is adopted rather than duplicated. " +
			"Requires `console_host` on the provider.",

		Schema: map[string]*schema.Schema{
			"name": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: nameValidation,
				Description:      "Name of the access restriction. Unique per tenant, ignoring case",
			},
			"description": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Description",
			},
			"ips": {
				Type:     schema.TypeSet,
				Required: true,
				MinItems: 1,
				Elem:     &schema.Schema{Type: schema.TypeString, ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty)},
				Description: "IPv4 or IPv6 addresses or CIDR blocks access is restricted to. No duplicates, " +
					"including the same network written two ways; the tenant limits how many entries are allowed",
			},
			"enforcement_exclusions": {
				Type:     schema.TypeSet,
				Optional: true,
				Elem: &schema.Schema{Type: schema.TypeString,
					ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice(consoleEnforcementExclusions, false))},
				Description: "What the restriction is not enforced on: `user_sessions`, `api_keys` or both",
			},
			"created_at": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "When the access restriction was created",
			},
			"updated_at": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "When the access restriction was last changed",
			},
		},
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
	}
}

func expandConsoleAccessRestrictionSpec(d *schema.ResourceData) *models.ConsoleAccessRestrictionSpec {
	return &models.ConsoleAccessRestrictionSpec{
		Name:                  d.Get("name").(string),
		Description:           d.Get("description").(string),
		EnforcementExclusions: setToStrings(d.Get("enforcement_exclusions")),
		IPs:                   setToStrings(d.Get("ips")),
	}
}

func setConsoleAccessRestrictionState(data *gabs.Container, d *schema.ResourceData) {
	for _, key := range []string{"name", "description", "created_at", "updated_at"} {
		d.Set(key, gabsString(data, key))
	}
	d.Set("ips", gabsStrings(data, "ips"))
	d.Set("enforcement_exclusions", gabsStrings(data, "enforcement_exclusions"))
}

func resourceIllumioConsoleAccessRestrictionCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, consoleAccessRestrictionResourceName)
	if diags.HasError() {
		return diags
	}

	spec := expandConsoleAccessRestrictionSpec(d)
	_, id, adopted, err := consoleCreateOrAdopt(console, "/access_restrictions", spec, func() (string, error) {
		return consoleFindByField(console, "/access_restrictions", "access_restrictions", "name", spec.Name)
	})
	if err != nil {
		return diag.FromErr(fmt.Errorf("creating Console access restriction %s: %w", spec.Name, err))
	}
	d.SetId(id)

	if adopted {
		// Bring the existing one in line with the configuration.
		return resourceIllumioConsoleAccessRestrictionUpdate(ctx, d, m)
	}
	return resourceIllumioConsoleAccessRestrictionRead(ctx, d, m)
}

func resourceIllumioConsoleAccessRestrictionRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, consoleAccessRestrictionResourceName)
	if diags.HasError() {
		return diags
	}

	_, data, err := console.Get("/access_restrictions/"+d.Id(), nil)
	if err != nil {
		return handleReadError(err, d, consoleAccessRestrictionResourceName)
	}
	setConsoleAccessRestrictionState(data, d)
	return nil
}

func resourceIllumioConsoleAccessRestrictionUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, consoleAccessRestrictionResourceName)
	if diags.HasError() {
		return diags
	}

	// A PUT replaces everything and clears what is omitted, so the whole
	// object is sent.
	if _, err := console.Update("/access_restrictions/"+d.Id(), expandConsoleAccessRestrictionSpec(d)); err != nil {
		return diag.FromErr(fmt.Errorf("updating Console access restriction %s: %w", d.Id(), err))
	}
	return resourceIllumioConsoleAccessRestrictionRead(ctx, d, m)
}

func resourceIllumioConsoleAccessRestrictionDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, consoleAccessRestrictionResourceName)
	if diags.HasError() {
		return diags
	}

	_, err := console.Delete("/access_restrictions/" + d.Id())
	if err := consoleDeleted(err); err != nil {
		return diag.FromErr(fmt.Errorf("removing Console access restriction %s: %w", d.Id(), err))
	}
	d.SetId("")
	return nil
}

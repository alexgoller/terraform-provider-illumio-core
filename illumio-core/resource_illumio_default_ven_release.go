// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"fmt"
	"log"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/illumio/terraform-provider-illumio-core/models"
)

const defaultVENReleaseResourceName = "illumio-core_default_ven_release"

func resourceIllumioDefaultVENRelease() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIllumioDefaultVENReleaseCreate,
		ReadContext:   resourceIllumioDefaultVENReleaseRead,
		UpdateContext: resourceIllumioDefaultVENReleaseCreate,
		DeleteContext: resourceIllumioDefaultVENReleaseDelete,

		SchemaVersion: 1,
		Description: "Manages which VEN release the PCE pairs new workloads with by default " +
			"(`PUT /orgs/{org}/software/ven/releases/default`). With `ven_types` the release becomes the default for " +
			"those VEN types only (`.../releases/defaults`); without it, for every type. The release must already be " +
			"in the PCE's VEN library; see `illumio-core_ven_releases`. Destroying the resource only forgets it.",

		Schema: map[string]*schema.Schema{
			"release": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty),
				Description:      "Release version, e.g. `25.2.40-4047`",
			},
			"ven_types": {
				Type:     schema.TypeSet,
				Optional: true,
				Elem: &schema.Schema{Type: schema.TypeString,
					ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice(validVENTypes, false))},
				Description: "VEN types the release is the default for: `server`, `endpoint`. Omit for all types",
			},
			"href": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "URI of the release",
			},
			"default_release_ven_types": {
				Type:        schema.TypeList,
				Computed:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Description: "VEN types the PCE reports the release as default for",
			},
		},
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
	}
}

func venReleasesEndpoint(orgID int) string {
	return fmt.Sprintf("/orgs/%d/software/ven/releases", orgID)
}

func resourceIllumioDefaultVENReleaseCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient
	base := venReleasesEndpoint(illumioClient.OrgID)
	release := d.Get("release").(string)

	venTypes := setToStrings(d.Get("ven_types"))
	if len(venTypes) == 0 {
		if _, err := illumioClient.Update(base+"/default", &models.VENReleaseDefault{Release: release}); err != nil {
			return diag.FromErr(fmt.Errorf("setting default VEN release %s: %w", release, err))
		}
	} else {
		defaults := models.VENReleaseDefaultList{}
		href := base + "/" + release
		for _, t := range venTypes {
			defaults = append(defaults, models.VENReleaseDefaultByType{Href: href, VENType: t})
		}
		if _, err := illumioClient.Update(base+"/defaults", defaults); err != nil {
			return diag.FromErr(fmt.Errorf("setting default VEN release %s for %v: %w", release, venTypes, err))
		}
	}
	d.SetId(base + "/default")
	return resourceIllumioDefaultVENReleaseRead(ctx, d, m)
}

// defaultVENRelease picks the release that is the default for the configured
// VEN types, or the one flagged default when no type is configured.
func defaultVENRelease(releases *gabs.Container, venTypes []string) *gabs.Container {
	for _, r := range releases.Children() {
		if len(venTypes) == 0 {
			if gabsBool(r, "default") {
				return r
			}
			continue
		}
		have := gabsStrings(r, "default_release_ven_types")
		all := true
		for _, want := range venTypes {
			found := false
			for _, h := range have {
				if h == want {
					found = true
				}
			}
			all = all && found
		}
		if all {
			return r
		}
	}
	return nil
}

func resourceIllumioDefaultVENReleaseRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient
	base := venReleasesEndpoint(illumioClient.OrgID)

	_, data, err := illumioClient.Get(base, nil)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing VEN releases: %w", err))
	}
	d.SetId(base + "/default")
	r := defaultVENRelease(data, setToStrings(d.Get("ven_types")))
	if r == nil {
		// No default is set; the resource exists in state but has nothing to show.
		d.Set("release", "")
		d.Set("href", "")
		d.Set("default_release_ven_types", []string{})
		return nil
	}
	d.Set("release", gabsString(r, "release"))
	d.Set("href", gabsString(r, "href"))
	d.Set("default_release_ven_types", gabsStrings(r, "default_release_ven_types"))
	return nil
}

func resourceIllumioDefaultVENReleaseDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[WARN] %s: the default VEN release cannot be unset; removing it from state only", defaultVENReleaseResourceName)
	d.SetId("")
	return nil
}

func datasourceIllumioVENReleases() *schema.Resource {
	return &schema.Resource{
		ReadContext:   datasourceIllumioVENReleasesRead,
		SchemaVersion: 1,
		Description:   "Represents the VEN releases in the PCE's VEN library and which of them is the default.",
		Schema: map[string]*schema.Schema{
			"ven_type": {
				Type:             schema.TypeString,
				Optional:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{"server", "endpoint", "all"}, false)),
				Description:      "Only releases that support this VEN type (`server`, `endpoint`), or `all` for releases that support both",
			},
			"items": {
				Type: schema.TypeList, Computed: true, Description: "List of releases",
				Elem: &schema.Resource{Schema: map[string]*schema.Schema{
					"release":                   {Type: schema.TypeString, Computed: true, Description: "Release version"},
					"href":                      {Type: schema.TypeString, Computed: true, Description: "URI of the release"},
					"default":                   {Type: schema.TypeBool, Computed: true, Description: "Whether this is the default release"},
					"default_release_ven_types": {Type: schema.TypeList, Computed: true, Elem: &schema.Schema{Type: schema.TypeString}, Description: "VEN types it is the default for"},
					"ven_types":                 {Type: schema.TypeList, Computed: true, Elem: &schema.Schema{Type: schema.TypeString}, Description: "VEN types the release supports"},
				}},
			},
		},
	}
}

func datasourceIllumioVENReleasesRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	params := map[string]string{}
	if v := d.Get("ven_type").(string); v != "" {
		params["ven_type"] = v
	}
	endpoint := venReleasesEndpoint(illumioClient.OrgID)
	_, data, err := illumioClient.Get(endpoint, &params)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing VEN releases: %w", err))
	}
	items := []interface{}{}
	for _, r := range data.Children() {
		items = append(items, map[string]interface{}{
			"release":                   gabsString(r, "release"),
			"href":                      gabsString(r, "href"),
			"default":                   gabsBool(r, "default"),
			"default_release_ven_types": gabsStrings(r, "default_release_ven_types"),
			"ven_types":                 gabsStrings(r, "ven_types"),
		})
	}
	d.SetId(fmt.Sprintf("%v", hashcode(endpoint+"?"+params["ven_type"])))
	d.Set("items", items)
	return nil
}

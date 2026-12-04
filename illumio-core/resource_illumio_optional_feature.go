// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"fmt"
	"log"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/illumio/terraform-provider-illumio-core/models"
)

const optionalFeatureResourceName = "illumio-core_optional_feature"

// optionalFeatureNames are the features the Core 26.1 schema lets an
// organization switch; the two client-rule features also need an unlock key.
var optionalFeatureNames = []string{
	"ip_forwarding_firewall_setting", "ui_analytics", "illumination_classic", "ransomware_readiness_dashboard",
	"per_rule_flow_log_setting", "lightning_default", "collector_scanner_filters", "corporate_ips_groups",
	"labels_editing_warning_for_enforcement_mode", "label_based_network_detection", "cloudsecure_enabled",
	"windows_outbound_process_enforcement", "rule_based_label_mapping", "core_insights", "rule_info_exposure_to_syslog",
	"workload_usages_enabled", "hybrid_policy", "container_cluster_label_set_based_kubernetes_workload_instructions",
	"quarantine_policy", "ugm_support", "policy_perspective_externalization", "ven_ingestion",
	"editable_dns_client_rule", "editable_dhcp_client_rule",
}

func resourceIllumioOptionalFeature() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIllumioOptionalFeatureCreate,
		ReadContext:   resourceIllumioOptionalFeatureRead,
		UpdateContext: resourceIllumioOptionalFeatureCreate,
		DeleteContext: resourceIllumioOptionalFeatureDelete,

		SchemaVersion: 1,
		Description: "Manages one optional feature switch of the PCE (`PUT /orgs/{org}/optional_features`). Features " +
			"are built in: destroying this resource only forgets it and leaves the switch as it is. " +
			"`editable_dns_client_rule` and `editable_dhcp_client_rule` need a `key` from Illumio Support.",

		Schema: map[string]*schema.Schema{
			"name": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice(optionalFeatureNames, false)),
				Description:      "Name of the feature, e.g. `ransomware_readiness_dashboard`",
			},
			"enabled": {
				Type:        schema.TypeBool,
				Required:    true,
				Description: "Whether the feature is on",
			},
			"key": {
				Type:        schema.TypeString,
				Optional:    true,
				Sensitive:   true,
				Description: "Unlock key for the features that need one. Never returned by the PCE",
			},
			"preview": {
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "Whether the PCE marks the feature as a preview",
			},
		},
		Importer: &schema.ResourceImporter{
			StateContext: func(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
				d.Set("name", d.Id())
				return []*schema.ResourceData{d}, nil
			},
		},
	}
}

func optionalFeaturesEndpoint(orgID int) string {
	return fmt.Sprintf("/orgs/%d/optional_features", orgID)
}

func resourceIllumioOptionalFeatureCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	feature := models.OptionalFeature{Name: d.Get("name").(string), Enabled: d.Get("enabled").(bool), Key: d.Get("key").(string)}
	if _, err := illumioClient.Update(optionalFeaturesEndpoint(illumioClient.OrgID), models.OptionalFeatureList{feature}); err != nil {
		return diag.FromErr(fmt.Errorf("setting optional feature %s: %w", feature.Name, err))
	}
	d.SetId(feature.Name)
	return resourceIllumioOptionalFeatureRead(ctx, d, m)
}

func resourceIllumioOptionalFeatureRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	_, data, err := illumioClient.Get(optionalFeaturesEndpoint(illumioClient.OrgID), nil)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing optional features: %w", err))
	}
	name := d.Get("name").(string)
	for _, f := range data.Children() {
		if gabsString(f, "name") == name {
			d.SetId(name)
			d.Set("enabled", gabsBool(f, "enabled"))
			d.Set("preview", gabsBool(f, "preview"))
			return nil
		}
	}
	// A feature this PCE version does not know cannot be managed.
	log.Printf("[WARN] %s: the PCE lists no optional feature named %q; removing it from state", optionalFeatureResourceName, name)
	d.SetId("")
	return nil
}

func resourceIllumioOptionalFeatureDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[WARN] %s: optional features cannot be deleted; %s is only removed from state", optionalFeatureResourceName, d.Id())
	d.SetId("")
	return nil
}

func datasourceIllumioOptionalFeatures() *schema.Resource {
	return &schema.Resource{
		ReadContext:   datasourceIllumioOptionalFeaturesRead,
		SchemaVersion: 1,
		Description:   "Represents the PCE's optional feature switches and their state.",
		Schema: map[string]*schema.Schema{
			"items": {
				Type: schema.TypeList, Computed: true, Description: "List of features",
				Elem: &schema.Resource{Schema: map[string]*schema.Schema{
					"name":    {Type: schema.TypeString, Computed: true, Description: "Name of the feature"},
					"enabled": {Type: schema.TypeBool, Computed: true, Description: "Whether it is on"},
					"preview": {Type: schema.TypeBool, Computed: true, Description: "Whether the PCE marks it as a preview"},
				}},
			},
		},
	}
}

func datasourceIllumioOptionalFeaturesRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	endpoint := optionalFeaturesEndpoint(illumioClient.OrgID)
	_, data, err := illumioClient.Get(endpoint, nil)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing optional features: %w", err))
	}
	items := []interface{}{}
	for _, f := range data.Children() {
		items = append(items, map[string]interface{}{
			"name":    gabsString(f, "name"),
			"enabled": gabsBool(f, "enabled"),
			"preview": gabsBool(f, "preview"),
		})
	}
	d.SetId(endpoint)
	d.Set("items", items)
	return nil
}

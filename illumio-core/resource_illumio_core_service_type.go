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

const coreServiceTypeResourceName = "illumio-core_core_service_type"

// Core service types (DNS, LDAP, NTP, ...) are built into the PCE's core
// service detection; an organization tunes the ports each is recognised on,
// the labels suggested for it and its priority. Like report templates, they
// are keyed by name and never created or deleted.
func resourceIllumioCoreServiceType() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIllumioCoreServiceTypeCreate,
		ReadContext:   resourceIllumioCoreServiceTypeRead,
		UpdateContext: resourceIllumioCoreServiceTypeCreate,
		DeleteContext: resourceIllumioCoreServiceTypeDelete,

		SchemaVersion: 1,
		Description: "Manages how the PCE's core service detection recognises one built-in core service type " +
			"(`PUT /orgs/{org}/core_service_types/{id}`): the ports, the labels it suggests and its priority. Types " +
			"cannot be created or removed; destroying this resource only forgets it. Only the arguments written in the " +
			"configuration are sent. Needs the `core_services` optional feature; find the names with " +
			"`illumio-core_core_service_types`.",

		Schema: map[string]*schema.Schema{
			"name": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty),
				Description:      "Name of the core service type, as the PCE lists it",
			},
			"href": {Type: schema.TypeString, Computed: true, Description: "URI of the type"},
			"labels": {
				Type:        schema.TypeSet,
				Optional:    true,
				Computed:    true,
				Description: "Labels suggested for workloads detected as this core service",
				Elem:        hrefSchemaRequired("Label", isLabelHref),
			},
			"required_ports": {
				Type:        schema.TypeSet,
				Optional:    true,
				Computed:    true,
				Description: "Ports a workload must listen on to be detected",
				Elem:        &schema.Resource{Schema: portRangeSchema()},
			},
			"optional_ports": {
				Type:        schema.TypeSet,
				Optional:    true,
				Computed:    true,
				Description: "Ports that count towards `num_optional_ports_required`",
				Elem:        &schema.Resource{Schema: portRangeSchema()},
			},
			"num_optional_ports_required": {
				Type:             schema.TypeInt,
				Optional:         true,
				Computed:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.IntBetween(0, 65535)),
				Description:      "How many of the optional ports must be seen",
			},
			"priority": {
				Type:             schema.TypeInt,
				Optional:         true,
				Computed:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.IntAtLeast(1)),
				Description:      "Order in which types are tried; a workload is identified as one type only",
			},
			// "provider" is reserved by Terraform, hence the longer name; the
			// API field is still "provider".
			"is_provider": {
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
				Description: "Whether the detected side is the provider of the service",
			},
			"created_at": {Type: schema.TypeString, Computed: true, Description: "When the type was created"},
			"updated_at": {Type: schema.TypeString, Computed: true, Description: "When the type was last changed"},
		},
		Importer: &schema.ResourceImporter{
			StateContext: func(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
				// The import id is the type's name; Read resolves it to the href.
				d.Set("name", d.Id())
				return []*schema.ResourceData{d}, nil
			},
		},
	}
}

func portRangeSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"port": {Type: schema.TypeInt, Required: true, ValidateDiagFunc: validation.ToDiagFunc(validation.IntBetween(0, 65535)),
			Description: "Port, or first port of a range"},
		"to_port": {Type: schema.TypeInt, Optional: true, ValidateDiagFunc: validation.ToDiagFunc(validation.IntBetween(0, 65535)),
			Description: "Last port of a range; omit for one port"},
	}
}

func coreServiceTypesEndpoint(orgID int) string {
	return fmt.Sprintf("/orgs/%d/core_service_types", orgID)
}

// findCoreServiceType returns the type named name from the listing.
func findCoreServiceType(list *gabs.Container, name string) *gabs.Container {
	for _, t := range list.Children() {
		if gabsString(t, "name") == name {
			return t
		}
	}
	return nil
}

func expandPortRanges(v interface{}) []interface{} {
	out := []interface{}{}
	set, ok := v.(*schema.Set)
	if !ok {
		return out
	}
	for _, item := range set.List() {
		block := item.(map[string]interface{})
		entry := map[string]interface{}{"port": block["port"]}
		if to, _ := block["to_port"].(int); to > 0 {
			entry["to_port"] = to
		}
		out = append(out, entry)
	}
	return out
}

func flattenPortRanges(data *gabs.Container, key string) []interface{} {
	out := []interface{}{}
	for _, p := range data.S(key).Children() {
		out = append(out, map[string]interface{}{"port": gabsInt(p, "port"), "to_port": gabsInt(p, "to_port")})
	}
	return out
}

func flattenCoreServiceType(t *gabs.Container) map[string]interface{} {
	labels := []interface{}{}
	for _, l := range t.S("labels").Children() {
		if href := gabsString(l, "href"); href != "" {
			labels = append(labels, map[string]interface{}{"href": href})
		}
	}
	return map[string]interface{}{
		"href":                        gabsString(t, "href"),
		"name":                        gabsString(t, "name"),
		"labels":                      labels,
		"required_ports":              flattenPortRanges(t, "required_ports"),
		"optional_ports":              flattenPortRanges(t, "optional_ports"),
		"num_optional_ports_required": gabsInt(t, "num_optional_ports_required"),
		"priority":                    gabsInt(t, "priority"),
		"is_provider":                 gabsBool(t, "provider"),
		"created_at":                  gabsString(t, "created_at"),
		"updated_at":                  gabsString(t, "updated_at"),
	}
}

func resourceIllumioCoreServiceTypeCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	_, list, err := illumioClient.Get(coreServiceTypesEndpoint(illumioClient.OrgID), nil)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing core service types: %w", err))
	}
	name := d.Get("name").(string)
	t := findCoreServiceType(list, name)
	if t == nil {
		return diag.Errorf("[%s] the PCE has no core service type named %q%s", coreServiceTypeResourceName, name,
			suggestionText(coreServiceTypeNames(list)))
	}
	href := gabsString(t, "href")

	// Only what is written in the configuration is sent.
	body := models.ConsoleFields{}
	if isConfigured(d, "labels") {
		labels := []interface{}{}
		for _, l := range d.Get("labels").(*schema.Set).List() {
			labels = append(labels, map[string]interface{}{"href": l.(map[string]interface{})["href"]})
		}
		body["labels"] = labels
	}
	for _, key := range []string{"required_ports", "optional_ports"} {
		if isConfigured(d, key) {
			body[key] = expandPortRanges(d.Get(key))
		}
	}
	for _, key := range []string{"num_optional_ports_required", "priority"} {
		if isConfigured(d, key) {
			body[key] = d.Get(key)
		}
	}
	if isConfigured(d, "is_provider") {
		body["provider"] = d.Get("is_provider")
	}
	if len(body) > 0 {
		if _, err := illumioClient.Update(href, body); err != nil {
			return diag.FromErr(fmt.Errorf("updating core service type %s: %w", name, err))
		}
	}
	d.SetId(href)
	return resourceIllumioCoreServiceTypeRead(ctx, d, m)
}

func coreServiceTypeNames(list *gabs.Container) []string {
	names := []string{}
	for _, t := range list.Children() {
		if n := gabsString(t, "name"); n != "" {
			names = append(names, n)
		}
	}
	return names
}

func resourceIllumioCoreServiceTypeRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	_, list, err := illumioClient.Get(coreServiceTypesEndpoint(illumioClient.OrgID), nil)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing core service types: %w", err))
	}
	t := findCoreServiceType(list, d.Get("name").(string))
	if t == nil {
		log.Printf("[WARN] %s: the PCE lists no core service type named %q; removing it from state", coreServiceTypeResourceName, d.Get("name"))
		d.SetId("")
		return nil
	}
	d.SetId(gabsString(t, "href"))
	for key, value := range flattenCoreServiceType(t) {
		d.Set(key, value)
	}
	return nil
}

func resourceIllumioCoreServiceTypeDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[WARN] %s: core service types are built in; %s is only removed from state", coreServiceTypeResourceName, d.Id())
	d.SetId("")
	return nil
}

func datasourceIllumioCoreServiceTypes() *schema.Resource {
	item := map[string]*schema.Schema{}
	for k, v := range resourceIllumioCoreServiceType().Schema {
		c := computedCopy(v)
		// Read-only collections are lists, as everywhere else in the provider.
		if c.Type == schema.TypeSet {
			c.Type = schema.TypeList
		}
		item[k] = c
	}
	return &schema.Resource{
		ReadContext:   datasourceIllumioCoreServiceTypesRead,
		SchemaVersion: 1,
		Description:   "Represents the core service types the PCE's core service detection knows, with their ports, labels and priority.",
		Schema: map[string]*schema.Schema{
			"items": {Type: schema.TypeList, Computed: true, Description: "List of core service types", Elem: &schema.Resource{Schema: item}},
		},
	}
}

func datasourceIllumioCoreServiceTypesRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	endpoint := coreServiceTypesEndpoint(illumioClient.OrgID)
	_, data, err := illumioClient.Get(endpoint, nil)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing core service types: %w", err))
	}
	items := []interface{}{}
	for _, t := range data.Children() {
		items = append(items, flattenCoreServiceType(t))
	}
	d.SetId(endpoint)
	d.Set("items", items)
	return nil
}

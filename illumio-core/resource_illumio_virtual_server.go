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

const virtualServerResourceName = "illumio-core_virtual_server"

var (
	validVirtualServerModes       = []string{"unmanaged", "enforced"}
	isDiscoveredVirtualServerHref = generateHrefValidationFunction("discovered_virtual_servers/"+UUID_V4_REGEX, "Discovered Virtual Server")
	isVirtualServerHref           = generateHrefValidationFunction(SEC_POLICY_PREFIX+"virtual_servers/"+UUID_V4_REGEX, "Virtual Server")
)

// A virtual server is the policy object for a load balancer VIP that a Network
// Enforcement Node has discovered: it names the discovered VIP, the service it
// fronts, the labels policy sees it under, and the workloads or labels behind
// it, and it is provisioned like any other sec_policy object.
func resourceIllumioVirtualServer() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIllumioVirtualServerCreate,
		ReadContext:   resourceIllumioVirtualServerRead,
		UpdateContext: resourceIllumioVirtualServerUpdate,
		DeleteContext: resourceIllumioVirtualServerDelete,

		SchemaVersion: 1,
		Description: "Manages an Illumio virtual server: the security policy object for a load balancer virtual IP " +
			"discovered through a Network Enforcement Node. It binds the discovered VIP to a service, gives it labels, " +
			"and names the providers behind it. A virtual server is a draft policy object until provisioned.",

		Schema: map[string]*schema.Schema{
			"pending_deletion": pendingDeletionSchema(),
			"href": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "URI of this virtual server",
			},
			"name": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: nameValidation,
				Description:      "Name of the virtual server",
			},
			"description": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Description",
			},
			"mode": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice(validVirtualServerModes, false)),
				Description:      "Management mode: `unmanaged` or `enforced`",
			},
			"discovered_virtual_server_href": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: isDiscoveredVirtualServerHref,
				Description:      "URI of the discovered virtual server (the VIP the NEN found on the load balancer)",
			},
			"service_href": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: isServiceHref,
				Description:      "URI of the service the virtual server fronts",
			},
			"labels": {
				Type:        schema.TypeSet,
				Optional:    true,
				Description: "Labels of the virtual server, as policy sees it",
				Elem:        hrefSchemaRequired("Label", isLabelHref),
			},
			"providers": {
				Type:        schema.TypeSet,
				Optional:    true,
				Description: "What is behind the virtual server. Each block names one label or one workload",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"label": {
							Type:        schema.TypeList,
							Optional:    true,
							MaxItems:    1,
							Description: "Href of a label",
							Elem:        hrefSchemaRequired("Label", isLabelHref),
						},
						"workload": {
							Type:        schema.TypeList,
							Optional:    true,
							MaxItems:    1,
							Description: "Href of a workload",
							Elem:        hrefSchemaRequired("Workload", isWorkloadHref),
						},
					},
				},
			},
			"external_data_set": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "External data set identifier",
			},
			"external_data_reference": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "External data reference identifier",
			},
			"discovered_virtual_server": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "What the NEN reports about the discovered VIP",
				Elem:        &schema.Resource{Schema: discoveredVirtualServerSchema()},
			},
			"update_type": {Type: schema.TypeString, Computed: true, Description: "Type of pending change: `create`, `update`, `delete` or empty"},
			"created_at":  {Type: schema.TypeString, Computed: true, Description: "Timestamp when this virtual server was first created"},
			"updated_at":  {Type: schema.TypeString, Computed: true, Description: "Timestamp when this virtual server was last updated"},
			"deleted_at":  {Type: schema.TypeString, Computed: true, Description: "Timestamp when this virtual server was deleted"},
			"created_by":  {Type: schema.TypeMap, Computed: true, Elem: &schema.Schema{Type: schema.TypeString}, Description: "User who created this virtual server"},
			"updated_by":  {Type: schema.TypeMap, Computed: true, Elem: &schema.Schema{Type: schema.TypeString}, Description: "User who last updated this virtual server"},
			"deleted_by":  {Type: schema.TypeMap, Computed: true, Elem: &schema.Schema{Type: schema.TypeString}, Description: "User who deleted this virtual server"},
		},
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
	}
}

func discoveredVirtualServerSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"href":           {Type: schema.TypeString, Computed: true, Description: "URI of the discovered virtual server"},
		"name":           {Type: schema.TypeString, Computed: true, Description: "Name configured on the load balancer"},
		"dvs_identifier": {Type: schema.TypeString, Computed: true, Description: "Identifier the NEN generated"},
		"mode":           {Type: schema.TypeString, Computed: true, Description: "Operating mode reported by the NEN"},
		"vip":            {Type: schema.TypeString, Computed: true, Description: "Virtual IP"},
		"protocol":       {Type: schema.TypeString, Computed: true, Description: "Protocol of the VIP"},
		"port":           {Type: schema.TypeString, Computed: true, Description: "Port(s) of the VIP"},
	}
}

func expandVirtualServer(d *schema.ResourceData) *models.VirtualServer {
	vs := &models.VirtualServer{
		Name:                    d.Get("name").(string),
		Mode:                    d.Get("mode").(string),
		Service:                 models.Href{Href: d.Get("service_href").(string)},
		DiscoveredVirtualServer: models.Href{Href: d.Get("discovered_virtual_server_href").(string)},
		Labels:                  []models.Href{},
		Providers:               []models.VirtualServerActor{},
	}
	if v := d.Get("description").(string); v != "" {
		vs.Description = PtrTo(v)
	}
	if v := d.Get("external_data_set").(string); v != "" {
		vs.ExternalDataSet = PtrTo(v)
	}
	if v := d.Get("external_data_reference").(string); v != "" {
		vs.ExternalDataReference = PtrTo(v)
	}
	for _, l := range d.Get("labels").(*schema.Set).List() {
		vs.Labels = append(vs.Labels, models.Href{Href: l.(map[string]interface{})["href"].(string)})
	}
	for _, p := range d.Get("providers").(*schema.Set).List() {
		block := p.(map[string]interface{})
		actor := models.VirtualServerActor{}
		if labels, _ := block["label"].([]interface{}); len(labels) > 0 {
			actor.Label = &models.Href{Href: labels[0].(map[string]interface{})["href"].(string)}
		}
		if workloads, _ := block["workload"].([]interface{}); len(workloads) > 0 {
			actor.Workload = &models.Href{Href: workloads[0].(map[string]interface{})["href"].(string)}
		}
		vs.Providers = append(vs.Providers, actor)
	}
	return vs
}

func resourceIllumioVirtualServerCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	vs := expandVirtualServer(d)
	_, data, err := illumioClient.Create(fmt.Sprintf("/orgs/%d/sec_policy/draft/virtual_servers", illumioClient.OrgID), vs)
	if err != nil {
		return diag.FromErr(fmt.Errorf("creating virtual server %s: %w", vs.Name, err))
	}
	href := gabsString(data, "href")
	if href == "" {
		return diag.Errorf("[%s] the PCE returned no href for virtual server %s", virtualServerResourceName, vs.Name)
	}
	pConfig.StoreHref("virtual_servers", href)
	d.SetId(href)
	return resourceIllumioVirtualServerRead(ctx, d, m)
}

// flattenVirtualServer writes a virtual server into state; shared with the
// data sources, which is why it returns a map.
func flattenVirtualServer(data *gabs.Container) map[string]interface{} {
	labels := []interface{}{}
	for _, l := range data.S("labels").Children() {
		labels = append(labels, map[string]interface{}{"href": gabsString(l, "href")})
	}
	providers := []interface{}{}
	for _, p := range data.S("providers").Children() {
		block := map[string]interface{}{"label": []interface{}{}, "workload": []interface{}{}}
		if href := gabsString(p, "label", "href"); href != "" {
			block["label"] = []interface{}{map[string]interface{}{"href": href}}
		}
		if href := gabsString(p, "workload", "href"); href != "" {
			block["workload"] = []interface{}{map[string]interface{}{"href": href}}
		}
		providers = append(providers, block)
	}
	dvs := []interface{}{}
	if d := data.S("discovered_virtual_server"); d != nil && d.Data() != nil {
		dvs = append(dvs, map[string]interface{}{
			"href":           gabsString(d, "href"),
			"name":           gabsString(d, "name"),
			"dvs_identifier": gabsString(d, "dvs_identifier"),
			"mode":           gabsString(d, "mode"),
			"vip":            gabsString(d, "vip_port", "vip"),
			"protocol":       fmt.Sprint(gabsInt(d, "vip_port", "protocol")),
			"port":           gabsString(d, "vip_port", "port"),
		})
	}
	out := map[string]interface{}{
		"href":                           gabsString(data, "href"),
		"name":                           gabsString(data, "name"),
		"description":                    gabsString(data, "description"),
		"mode":                           gabsString(data, "mode"),
		"discovered_virtual_server_href": gabsString(data, "discovered_virtual_server", "href"),
		"service_href":                   gabsString(data, "service", "href"),
		"labels":                         labels,
		"providers":                      providers,
		"external_data_set":              gabsString(data, "external_data_set"),
		"external_data_reference":        gabsString(data, "external_data_reference"),
		"discovered_virtual_server":      dvs,
		"update_type":                    gabsString(data, "update_type"),
		"created_at":                     gabsString(data, "created_at"),
		"updated_at":                     gabsString(data, "updated_at"),
		"deleted_at":                     gabsString(data, "deleted_at"),
	}
	for _, key := range []string{"created_by", "updated_by", "deleted_by"} {
		if href := gabsString(data, key, "href"); href != "" {
			out[key] = map[string]interface{}{"href": href}
		} else {
			out[key] = map[string]interface{}{}
		}
	}
	return out
}

func resourceIllumioVirtualServerRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	_, data, err := illumioClient.Get(d.Id(), nil)
	if err != nil {
		return handleReadError(err, d, virtualServerResourceName)
	}
	diags := recordPendingDeletion(d, data, virtualServerResourceName)
	for key, value := range flattenVirtualServer(data) {
		d.Set(key, value)
	}
	return diags
}

func resourceIllumioVirtualServerUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	if _, err := illumioClient.Update(d.Id(), expandVirtualServer(d)); err != nil {
		return diag.FromErr(fmt.Errorf("updating virtual server %s: %w", d.Id(), err))
	}
	pConfig.StoreHref("virtual_servers", d.Id())
	return resourceIllumioVirtualServerRead(ctx, d, m)
}

func resourceIllumioVirtualServerDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	if _, err := illumioClient.Delete(d.Id()); err != nil {
		return diag.FromErr(fmt.Errorf("deleting virtual server %s: %w", d.Id(), err))
	}
	pConfig.StoreHref("virtual_servers", d.Id())
	d.SetId("")
	return nil
}

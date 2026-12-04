// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// virtualServerComputedSchema is the read-only shape shared by both data
// sources; the resource schema has the same attributes with arguments.
func virtualServerComputedSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"href":                           {Type: schema.TypeString, Computed: true, Description: "URI of the virtual server"},
		"name":                           {Type: schema.TypeString, Computed: true, Description: "Name"},
		"description":                    {Type: schema.TypeString, Computed: true, Description: "Description"},
		"mode":                           {Type: schema.TypeString, Computed: true, Description: "`unmanaged` or `enforced`"},
		"discovered_virtual_server_href": {Type: schema.TypeString, Computed: true, Description: "URI of the discovered virtual server"},
		"service_href":                   {Type: schema.TypeString, Computed: true, Description: "URI of the service"},
		"labels": {Type: schema.TypeList, Computed: true, Description: "Labels of the virtual server",
			Elem: hrefSchemaComputed("Label", isLabelHref)},
		"providers": {Type: schema.TypeList, Computed: true, Description: "Labels and workloads behind the virtual server",
			Elem: &schema.Resource{Schema: map[string]*schema.Schema{
				"label":    {Type: schema.TypeList, Computed: true, Elem: hrefSchemaComputed("Label", isLabelHref), Description: "Href of a label"},
				"workload": {Type: schema.TypeList, Computed: true, Elem: hrefSchemaComputed("Workload", isWorkloadHref), Description: "Href of a workload"},
			}}},
		"external_data_set":         {Type: schema.TypeString, Computed: true, Description: "External data set identifier"},
		"external_data_reference":   {Type: schema.TypeString, Computed: true, Description: "External data reference identifier"},
		"discovered_virtual_server": {Type: schema.TypeList, Computed: true, Description: "What the NEN reports about the VIP", Elem: &schema.Resource{Schema: discoveredVirtualServerSchema()}},
		"update_type":               {Type: schema.TypeString, Computed: true, Description: "Type of pending change"},
		"created_at":                {Type: schema.TypeString, Computed: true, Description: "Timestamp when this virtual server was first created"},
		"updated_at":                {Type: schema.TypeString, Computed: true, Description: "Timestamp when this virtual server was last updated"},
		"deleted_at":                {Type: schema.TypeString, Computed: true, Description: "Timestamp when this virtual server was deleted"},
		"created_by":                {Type: schema.TypeMap, Computed: true, Elem: &schema.Schema{Type: schema.TypeString}, Description: "User who created this virtual server"},
		"updated_by":                {Type: schema.TypeMap, Computed: true, Elem: &schema.Schema{Type: schema.TypeString}, Description: "User who last updated this virtual server"},
		"deleted_by":                {Type: schema.TypeMap, Computed: true, Elem: &schema.Schema{Type: schema.TypeString}, Description: "User who deleted this virtual server"},
	}
}

func datasourceIllumioVirtualServer() *schema.Resource {
	s := virtualServerComputedSchema()
	s["href"] = &schema.Schema{
		Type: schema.TypeString, Optional: true, Computed: true,
		ValidateDiagFunc: isVirtualServerHref,
		ExactlyOneOf:     []string{"href", "name"},
		Description:      "URI of the virtual server",
	}
	s["name"] = &schema.Schema{
		Type: schema.TypeString, Optional: true, Computed: true,
		ExactlyOneOf: []string{"href", "name"},
		Description:  "Name of the virtual server, matched exactly against the draft policy",
	}
	return &schema.Resource{
		ReadContext:   datasourceIllumioVirtualServerRead,
		SchemaVersion: 1,
		Description:   "Represents one Illumio virtual server, found by `href` or by `name`.",
		Schema:        s,
	}
}

func datasourceIllumioVirtualServerRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	href, err := resolveDataSourceHref(d, illumioClient, lookupSpec{
		collection:   "/orgs/%d/sec_policy/%s/virtual_servers",
		policyScoped: true,
		fields:       []string{"name"},
		kind:         "virtual server",
	})
	if err != nil {
		return diag.FromErr(err)
	}
	_, data, err := illumioClient.Get(href, nil)
	if err != nil {
		return diag.FromErr(fmt.Errorf("reading virtual server %s: %w", href, err))
	}
	d.SetId(href)
	for key, value := range flattenVirtualServer(data) {
		d.Set(key, value)
	}
	return nil
}

func datasourceIllumioVirtualServers() *schema.Resource {
	return &schema.Resource{
		ReadContext:   datasourceIllumioVirtualServersRead,
		SchemaVersion: 1,
		Description:   "Represents the Illumio virtual servers of a policy version, optionally filtered.",
		Schema: map[string]*schema.Schema{
			"pversion": {
				Type:             schema.TypeString,
				Optional:         true,
				Default:          "draft",
				ValidateDiagFunc: isValidPversion(),
				Description:      `pversion of the security policy. Allowed values are "draft", "active", and numbers greater than 0. Default value: "draft"`,
			},
			"name":                      {Type: schema.TypeString, Optional: true, Description: "Name of the virtual server(s) to return, matched as a substring"},
			"discovered_virtual_server": {Type: schema.TypeString, Optional: true, Description: "URI of the discovered virtual server to filter by"},
			"external_data_set":         {Type: schema.TypeString, Optional: true, Description: "External data set identifier"},
			"external_data_reference":   {Type: schema.TypeString, Optional: true, Description: "External data reference identifier"},
			"labels":                    {Type: schema.TypeString, Optional: true, Description: "List of label URIs, encoded as a JSON string"},
			"max_results":               {Type: schema.TypeString, Optional: true, Description: "Maximum number of virtual servers to return"},
			"items": {
				Type: schema.TypeList, Computed: true, Description: "List of virtual servers",
				Elem: &schema.Resource{Schema: virtualServerComputedSchema()},
			},
		},
	}
}

func datasourceIllumioVirtualServersRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	params := resourceDataToMap(d, []string{"name", "discovered_virtual_server", "external_data_set", "external_data_reference", "labels", "max_results"})
	endpoint := fmt.Sprintf("/orgs/%d/sec_policy/%s/virtual_servers", illumioClient.OrgID, d.Get("pversion").(string))
	_, data, err := illumioClient.AsyncGet(endpoint, &params)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing virtual servers: %w", err))
	}
	items := []interface{}{}
	for _, vs := range data.Children() {
		items = append(items, flattenVirtualServer(vs))
	}
	d.SetId(fmt.Sprintf("%v", hashcode(endpoint+paramsString(params))))
	d.Set("items", items)
	return nil
}

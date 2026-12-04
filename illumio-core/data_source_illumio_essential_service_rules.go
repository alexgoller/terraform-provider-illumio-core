// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// Essential service rules are the rules every VEN needs to keep talking to the
// PCE and to its network (DNS, DHCP, IPsec, ICMPv6, traceroute). The API
// reference documents only GET for them, so this is a data source.
func datasourceIllumioEssentialServiceRules() *schema.Resource {
	return &schema.Resource{
		ReadContext:   datasourceIllumioEssentialServiceRulesRead,
		SchemaVersion: 1,
		Description: "Represents the PCE's essential service rules (`/orgs/{org}/sec_policy/{pversion}/essential_service_rules`): " +
			"the built-in rules that let VENs reach DNS, DHCP, IPsec, ICMPv6 and traceroute peers. Each rule reports whether " +
			"it is enabled, whether it can be edited, and the IP lists and services it allows.",
		Schema: map[string]*schema.Schema{
			"pversion": {
				Type:             schema.TypeString,
				Optional:         true,
				Default:          "draft",
				ValidateDiagFunc: isValidPversion(),
				Description:      `pversion of the security policy. Allowed values are "draft", "active", and numbers greater than 0. Default value: "draft"`,
			},
			"href":       {Type: schema.TypeString, Computed: true, Description: "URI of the essential service rules"},
			"created_at": {Type: schema.TypeString, Computed: true, Description: "When the rules were created"},
			"updated_at": {Type: schema.TypeString, Computed: true, Description: "When the rules were last changed"},
			"rules": {
				Type: schema.TypeList, Computed: true, Description: "The rules, one per essential service and direction",
				Elem: &schema.Resource{Schema: map[string]*schema.Schema{
					"name":      {Type: schema.TypeString, Computed: true, Description: "Rule name as the API keys it, e.g. `dns_egress`"},
					"direction": {Type: schema.TypeString, Computed: true, Description: "`ingress` or `egress`"},
					"enabled":   {Type: schema.TypeBool, Computed: true, Description: "Whether the rule is on"},
					"readonly":  {Type: schema.TypeBool, Computed: true, Description: "Whether the PCE allows the rule to be changed"},
					"ip_lists": {Type: schema.TypeList, Computed: true, Description: "IP lists the rule allows",
						Elem: &schema.Resource{Schema: map[string]*schema.Schema{
							"href": {Type: schema.TypeString, Computed: true, Description: "URI of the IP list"},
							"name": {Type: schema.TypeString, Computed: true, Description: "Name of the IP list"},
						}}},
					"services": {Type: schema.TypeList, Computed: true, Description: "Services the rule allows",
						Elem: &schema.Resource{Schema: map[string]*schema.Schema{
							"proto":       {Type: schema.TypeInt, Computed: true, Description: "IP protocol number"},
							"port":        {Type: schema.TypeString, Computed: true, Description: "Port, or first port of a range"},
							"to_port":     {Type: schema.TypeString, Computed: true, Description: "Last port of a range"},
							"source_port": {Type: schema.TypeString, Computed: true, Description: "Source port, for DHCP"},
							"icmp_type":   {Type: schema.TypeString, Computed: true, Description: "ICMP type"},
							"icmp_code":   {Type: schema.TypeString, Computed: true, Description: "ICMP code"},
						}}},
				}},
			},
		},
	}
}

func datasourceIllumioEssentialServiceRulesRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	href := fmt.Sprintf("/orgs/%d/sec_policy/%s/essential_service_rules", illumioClient.OrgID, d.Get("pversion").(string))
	_, data, err := illumioClient.Get(href, nil)
	if err != nil {
		return diag.FromErr(fmt.Errorf("reading essential service rules: %w", err))
	}

	d.SetId(gabsString(data, "href"))
	d.Set("href", gabsString(data, "href"))
	d.Set("created_at", gabsString(data, "created_at"))
	d.Set("updated_at", gabsString(data, "updated_at"))
	d.Set("rules", flattenEssentialServiceRules(data))
	return nil
}

// flattenEssentialServiceRules turns the object's rule keys (dns_egress,
// dhcp_v4_ingress, ...) into a stable, sorted list.
func flattenEssentialServiceRules(data *gabs.Container) []interface{} {
	names := []string{}
	for key := range data.ChildrenMap() {
		if strings.HasSuffix(key, "_ingress") || strings.HasSuffix(key, "_egress") {
			names = append(names, key)
		}
	}
	sort.Strings(names)

	rules := []interface{}{}
	for _, name := range names {
		rule := data.S(name)
		ipLists := []interface{}{}
		for _, l := range rule.S("ip_lists").Children() {
			ipLists = append(ipLists, map[string]interface{}{"href": gabsString(l, "href"), "name": gabsString(l, "name")})
		}
		services := []interface{}{}
		for _, s := range rule.S("ingress_services").Children() {
			services = append(services, map[string]interface{}{
				"proto":       gabsInt(s, "proto"),
				"port":        gabsString(s, "port"),
				"to_port":     gabsString(s, "to_port"),
				"source_port": gabsString(s, "source_port"),
				"icmp_type":   gabsString(s, "icmp_type"),
				"icmp_code":   gabsString(s, "icmp_code"),
			})
		}
		rules = append(rules, map[string]interface{}{
			"name":      name,
			"direction": gabsString(rule, "direction"),
			"enabled":   gabsBool(rule, "enabled"),
			"readonly":  gabsBool(rule, "readonly"),
			"ip_lists":  ipLists,
			"services":  services,
		})
	}
	return rules
}

// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/illumio/terraform-provider-illumio-core/models"
)

// Read-only views of the PCE: Kubernetes workloads, the PCE version, and the
// two policy analysis endpoints (policy check, rule search).

// ---- kubernetes workloads ----

func datasourceIllumioKubernetesWorkloads() *schema.Resource {
	return &schema.Resource{
		ReadContext:   datasourceIllumioKubernetesWorkloadsRead,
		SchemaVersion: 1,
		Description: "Represents the Kubernetes workloads (Deployments, StatefulSets, ...) the PCE knows through its " +
			"container clusters, optionally filtered.",
		Schema: map[string]*schema.Schema{
			"name":               {Type: schema.TypeString, Optional: true, Description: "Name to match, as a substring"},
			"namespace":          {Type: schema.TypeString, Optional: true, Description: "Namespace to match, as a substring"},
			"kind":               {Type: schema.TypeString, Optional: true, Description: "Kubernetes kind, e.g. `Deployment`"},
			"container_clusters": {Type: schema.TypeString, Optional: true, Description: "Container cluster URIs, as a JSON array string"},
			"enforcement_mode":   {Type: schema.TypeString, Optional: true, Description: "Enforcement mode to match"},
			"visibility_level":   {Type: schema.TypeString, Optional: true, Description: "Visibility level to match"},
			"labels":             {Type: schema.TypeString, Optional: true, Description: "Label URIs to include, as a JSON string"},
			"max_results":        {Type: schema.TypeInt, Optional: true, Description: "Maximum number of workloads to return"},
			"items": {
				Type: schema.TypeList, Computed: true, Description: "List of Kubernetes workloads",
				Elem: &schema.Resource{Schema: map[string]*schema.Schema{
					"href":                            {Type: schema.TypeString, Computed: true, Description: "URI of the workload"},
					"name":                            {Type: schema.TypeString, Computed: true, Description: "Name"},
					"namespace":                       {Type: schema.TypeString, Computed: true, Description: "Namespace"},
					"kind":                            {Type: schema.TypeString, Computed: true, Description: "Kubernetes kind"},
					"enforcement_mode":                {Type: schema.TypeString, Computed: true, Description: "Enforcement mode"},
					"visibility_level":                {Type: schema.TypeString, Computed: true, Description: "Visibility level"},
					"container_cluster_href":          {Type: schema.TypeString, Computed: true, Description: "URI of the cluster"},
					"container_workload_profile_href": {Type: schema.TypeString, Computed: true, Description: "URI of the workload profile"},
					"labels": {Type: schema.TypeList, Computed: true, Description: "Labels on the workload",
						Elem: &schema.Resource{Schema: map[string]*schema.Schema{
							"href":  {Type: schema.TypeString, Computed: true, Description: "URI of the label"},
							"key":   {Type: schema.TypeString, Computed: true, Description: "Label type"},
							"value": {Type: schema.TypeString, Computed: true, Description: "Label value"},
						}}},
				}},
			},
		},
	}
}

func datasourceIllumioKubernetesWorkloadsRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	params := resourceDataToMap(d, []string{"name", "namespace", "kind", "container_clusters", "enforcement_mode", "visibility_level", "labels", "max_results"})
	endpoint := fmt.Sprintf("/orgs/%d/kubernetes_workloads", illumioClient.OrgID)
	_, data, err := illumioClient.AsyncGet(endpoint, &params)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing Kubernetes workloads: %w", err))
	}
	items := []interface{}{}
	for _, w := range data.Children() {
		labels := []interface{}{}
		for _, l := range w.S("labels").Children() {
			labels = append(labels, map[string]interface{}{"href": gabsString(l, "href"), "key": gabsString(l, "key"), "value": gabsString(l, "value")})
		}
		items = append(items, map[string]interface{}{
			"href":                            gabsString(w, "href"),
			"name":                            gabsString(w, "name"),
			"namespace":                       gabsString(w, "namespace"),
			"kind":                            gabsString(w, "kind"),
			"enforcement_mode":                gabsString(w, "enforcement_mode"),
			"visibility_level":                gabsString(w, "visibility_level"),
			"container_cluster_href":          gabsString(w, "container_cluster", "href"),
			"container_workload_profile_href": gabsString(w, "container_workload_profile", "href"),
			"labels":                          labels,
		})
	}
	d.SetId(fmt.Sprintf("%v", hashcode(endpoint+paramsString(params))))
	d.Set("items", items)
	return nil
}

// ---- product version ----

func datasourceIllumioProductVersion() *schema.Resource {
	return &schema.Resource{
		ReadContext:   datasourceIllumioProductVersionRead,
		SchemaVersion: 1,
		Description:   "Represents the version of the PCE the provider talks to (`GET /api/v2/product_version`).",
		Schema: map[string]*schema.Schema{
			"version":       {Type: schema.TypeString, Computed: true, Description: "major.minor.patch"},
			"build":         {Type: schema.TypeInt, Computed: true, Description: "Build number"},
			"product_name":  {Type: schema.TypeString, Computed: true, Description: "Product name, e.g. `core`"},
			"long_display":  {Type: schema.TypeString, Computed: true, Description: "Version with build, e.g. `26.40.2-63`"},
			"short_display": {Type: schema.TypeString, Computed: true, Description: "Version without build"},
			"release_info":  {Type: schema.TypeString, Computed: true, Description: "Extra release designator, when set"},
		},
	}
}

func datasourceIllumioProductVersionRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	_, data, err := illumioClient.Get("/product_version", nil)
	if err != nil {
		return diag.FromErr(fmt.Errorf("reading the PCE version: %w", err))
	}
	d.SetId(gabsString(data, "long_display"))
	for _, key := range []string{"version", "product_name", "long_display", "short_display", "release_info"} {
		d.Set(key, gabsString(data, key))
	}
	d.Set("build", gabsInt(data, "build"))
	return nil
}

// ---- policy check and rule search ----

// policyRuleItemSchema is the shape both analysis data sources return per rule.
func policyRuleItemSchema() *schema.Schema {
	return &schema.Schema{
		Type: schema.TypeList, Computed: true,
		Elem: &schema.Resource{Schema: map[string]*schema.Schema{
			"href":          {Type: schema.TypeString, Computed: true, Description: "URI of the rule"},
			"rule_set_href": {Type: schema.TypeString, Computed: true, Description: "URI of the rule set the rule belongs to"},
			"rule_set_name": {Type: schema.TypeString, Computed: true, Description: "Name of the rule set"},
			"enabled":       {Type: schema.TypeBool, Computed: true, Description: "Whether the rule is enabled"},
			"description":   {Type: schema.TypeString, Computed: true, Description: "Description of the rule"},
			"update_type":   {Type: schema.TypeString, Computed: true, Description: "Pending change on the rule"},
			"rule":          {Type: schema.TypeString, Computed: true, Description: "The whole rule as JSON, for anything not broken out"},
		}},
	}
}

func flattenPolicyRules(data *gabs.Container, key string) []interface{} {
	out := []interface{}{}
	for _, r := range data.S(key).Children() {
		out = append(out, map[string]interface{}{
			"href":          gabsString(r, "href"),
			"rule_set_href": gabsString(r, "rule_set", "href"),
			"rule_set_name": gabsString(r, "rule_set", "name"),
			"enabled":       gabsBool(r, "enabled"),
			"description":   gabsString(r, "description"),
			"update_type":   gabsString(r, "update_type"),
			"rule":          jsonAttribute(r),
		})
	}
	return out
}

func datasourceIllumioPolicyCheck() *schema.Resource {
	return &schema.Resource{
		ReadContext:   datasourceIllumioPolicyCheckRead,
		SchemaVersion: 1,
		Description: "Asks the PCE which rules allow or deny one connection (`GET /sec_policy/{pversion}/policy_check`): " +
			"a source and a destination (workload, container workload, Kubernetes workload or external IP) and a port " +
			"and protocol or a service. Useful to assert in Terraform that a flow is covered after a change.",
		Schema: map[string]*schema.Schema{
			"pversion": {Type: schema.TypeString, Optional: true, Default: "draft", ValidateDiagFunc: isValidPversion(),
				Description: `pversion of the security policy. Allowed values are "draft", "active", and numbers greater than 0. Default value: "draft"`},
			"src_workload":            {Type: schema.TypeString, Optional: true, Description: "URI of the source workload"},
			"src_container_workload":  {Type: schema.TypeString, Optional: true, Description: "URI of the source container workload"},
			"src_kubernetes_workload": {Type: schema.TypeString, Optional: true, Description: "URI of the source Kubernetes workload"},
			"src_external_ip":         {Type: schema.TypeString, Optional: true, Description: "Source IP outside the PCE"},
			"dst_workload":            {Type: schema.TypeString, Optional: true, Description: "URI of the destination workload"},
			"dst_container_workload":  {Type: schema.TypeString, Optional: true, Description: "URI of the destination container workload"},
			"dst_kubernetes_workload": {Type: schema.TypeString, Optional: true, Description: "URI of the destination Kubernetes workload"},
			"dst_external_ip":         {Type: schema.TypeString, Optional: true, Description: "Destination IP outside the PCE"},
			"port":                    {Type: schema.TypeInt, Optional: true, Description: "Port to check"},
			"protocol":                {Type: schema.TypeInt, Optional: true, Description: "Protocol number to check, e.g. 6"},
			"service":                 {Type: schema.TypeString, Optional: true, Description: "URI of a service to check instead of port and protocol"},
			"network_type": {Type: schema.TypeString, Optional: true, ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{"brn", "non_brn"}, false)),
				Description: "Network the connection crosses: `brn` (the corporate network) or `non_brn`. Required by the PCE between two " +
					"workloads; defaults to `brn` when neither end is an external IP"},
			"sec_rules":           policyRuleItemSchema(),
			"deny_rules":          policyRuleItemSchema(),
			"override_deny_rules": policyRuleItemSchema(),
		},
	}
}

func datasourceIllumioPolicyCheckRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	params := resourceDataToMap(d, []string{"src_workload", "src_container_workload", "src_kubernetes_workload", "src_external_ip",
		"dst_workload", "dst_container_workload", "dst_kubernetes_workload", "dst_external_ip", "port", "protocol", "service", "network_type"})
	// A check between two PCE-known endpoints is refused without a network
	// type; a check against an external IP is refused with one.
	if _, set := params["network_type"]; !set {
		if _, srcExt := params["src_external_ip"]; !srcExt {
			if _, dstExt := params["dst_external_ip"]; !dstExt {
				params["network_type"] = "brn"
			}
		}
	}
	endpoint := fmt.Sprintf("/orgs/%d/sec_policy/%s/policy_check", illumioClient.OrgID, d.Get("pversion").(string))
	_, data, err := illumioClient.Get(endpoint, &params)
	if err != nil {
		return diag.FromErr(fmt.Errorf("checking policy: %w", err))
	}
	d.SetId(fmt.Sprintf("%v", hashcode(endpoint+paramsString(params))))
	for _, key := range []string{"sec_rules", "deny_rules", "override_deny_rules"} {
		d.Set(key, flattenPolicyRules(data, key))
	}
	return nil
}

var ruleSearchRuleTypes = []string{"sec_rules", "deny_rules", "override_deny_rules", "ip_tables_rules"}

func datasourceIllumioRuleSearch() *schema.Resource {
	return &schema.Resource{
		ReadContext:   datasourceIllumioRuleSearchRead,
		SchemaVersion: 1,
		Description: "Searches the rules of a policy version (`POST /sec_policy/{pversion}/rule_search`) by their " +
			"properties, providers, consumers and services. Actors and services are given as the JSON arrays the " +
			"PCE API takes, e.g. `providers = jsonencode([{ label = { href = \"...\" } }])`.",
		Schema: map[string]*schema.Schema{
			"pversion": {Type: schema.TypeString, Optional: true, Default: "draft", ValidateDiagFunc: isValidPversion(),
				Description: `pversion of the security policy. Allowed values are "draft", "active", and numbers greater than 0. Default value: "draft"`},
			"enabled":            {Type: schema.TypeBool, Optional: true, Description: "Only enabled (true) or disabled (false) rules"},
			"description":        {Type: schema.TypeString, Optional: true, Description: "Text the rule description must contain"},
			"providers":          {Type: schema.TypeString, Optional: true, Description: "Provider actors as a JSON array"},
			"consumers":          {Type: schema.TypeString, Optional: true, Description: "Consumer actors as a JSON array"},
			"ingress_services":   {Type: schema.TypeString, Optional: true, Description: "Services as a JSON array of `{href}` or port objects"},
			"sec_connect":        {Type: schema.TypeBool, Optional: true, Description: "Only rules with SecureConnect"},
			"machine_auth":       {Type: schema.TypeBool, Optional: true, Description: "Only rules with machine authentication"},
			"stateless":          {Type: schema.TypeBool, Optional: true, Description: "Only stateless rules"},
			"unscoped_consumers": {Type: schema.TypeBool, Optional: true, Description: "Only rules whose consumers are unscoped"},
			"update_type": {Type: schema.TypeString, Optional: true, ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{"create", "update", "delete"}, false)),
				Description: "Only rules with this pending change"},
			"resolve_actors": {Type: schema.TypeBool, Optional: true, Description: "Resolve actors for a deep search"},
			"rule_types": {Type: schema.TypeSet, Optional: true, Elem: &schema.Schema{Type: schema.TypeString,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice(ruleSearchRuleTypes, false))},
				Description: "Kinds of rules to return: `sec_rules`, `deny_rules`, `override_deny_rules`, `ip_tables_rules`"},
			"sec_rules":           policyRuleItemSchema(),
			"deny_rules":          policyRuleItemSchema(),
			"override_deny_rules": policyRuleItemSchema(),
			"ip_tables_rules":     policyRuleItemSchema(),
		},
	}
}

func datasourceIllumioRuleSearchRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	body := models.ConsoleFields{}
	for _, key := range []string{"enabled", "sec_connect", "machine_auth", "stateless", "unscoped_consumers", "resolve_actors"} {
		if isConfigured(d, key) {
			body[key] = d.Get(key).(bool)
		}
	}
	for _, key := range []string{"description", "update_type"} {
		if v := d.Get(key).(string); v != "" {
			body[key] = v
		}
	}
	for _, key := range []string{"providers", "consumers", "ingress_services"} {
		if v := d.Get(key).(string); v != "" {
			var parsed interface{}
			if err := json.Unmarshal([]byte(v), &parsed); err != nil {
				return diag.FromErr(fmt.Errorf("%s is not valid JSON: %w", key, err))
			}
			body[key] = parsed
		}
	}
	if types := setToStrings(d.Get("rule_types")); len(types) > 0 {
		body["rule_types"] = types
	}

	endpoint := fmt.Sprintf("/orgs/%d/sec_policy/%s/rule_search", illumioClient.OrgID, d.Get("pversion").(string))
	_, data, err := illumioClient.Create(endpoint, body)
	if err != nil {
		return diag.FromErr(fmt.Errorf("searching rules: %w", err))
	}
	encoded, _ := json.Marshal(body)
	d.SetId(fmt.Sprintf("%v", hashcode(endpoint+string(encoded))))
	for _, key := range []string{"sec_rules", "deny_rules", "override_deny_rules", "ip_tables_rules"} {
		d.Set(key, flattenPolicyRules(data, key))
	}
	return nil
}

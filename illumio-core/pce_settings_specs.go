// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// The PCE's organisation-level settings, on the same table-driven framework
// as the Console settings. Field semantics follow the Core 26.1 JSON schemas
// (settings_put, settings_reports_put, settings_trusted_proxy_ips_put): a PUT
// keeps every field it does not mention, except the trusted proxy list, which
// is replaced as a whole.

var pceSettingsAll = []consoleSettings{
	pceOrgSettings,
	pceReportSettings,
	pceTrustedProxyIPs,
	pceAuthenticationSettings,
	pcePasswordPolicy,
}

func pceSettingsResources() map[string]*schema.Resource {
	out := map[string]*schema.Resource{}
	for _, s := range pceSettingsAll {
		out[s.resourceName()] = s.resource()
	}
	return out
}

func pceSettingsDataSources() map[string]*schema.Resource {
	out := map[string]*schema.Resource{}
	for _, s := range pceSettingsAll {
		out[s.resourceName()] = s.dataSource()
	}
	return out
}

var labelMakerFrequencies = []string{"daily", "weekly", "monthly"}

// saasWriteCaveat records what a SaaS PCE did with these writes, so nobody
// spends an afternoon on a 500 the provider cannot do anything about.
const saasWriteCaveat = " On a SaaS PCE the API may refuse the write: the demo PCE answered 500 for the organization " +
	"settings and 403 for the report endpoints whatever the body was sent, while the data sources work everywhere."

var pceOrgSettings = consoleSettings{
	pce:  true,
	name: "pce_settings",
	path: "/orgs/%d/settings",
	noun: "organization settings",
	description: "Manages the organization-wide settings of the PCE (`GET`/`PUT /orgs/{org}/settings`): API key " +
		"lifetimes, the rule-based label maker schedule, ruleset display, VEN tamper protection and the ransomware " +
		"dashboard's asset count. A field left out keeps its current value. Event forwarding lives in " +
		"`illumio-core_organization_settings`, workload timeouts in `illumio-core_workload_settings`." +
		saasWriteCaveat,
	fields: []consoleField{
		consoleStringField("href", "URI of the settings", consoleFieldReadOnly),
		withValidation(consoleIntField("max_api_key_expiration_in_seconds", "Lifetime of new API keys in seconds; `-1` for keys "+
			"that never expire", consoleFieldConfigured), keyLifetime),
		withValidation(consoleIntField("expired_api_keys_retention_in_seconds", "How long expired API keys are kept, "+
			"0 to 31536000 seconds", consoleFieldConfigured), validation.ToDiagFunc(validation.IntBetween(0, 31536000))),
		withValidation(consoleIntField("num_assets_requiring_ransomware_protection", "Number of assets the ransomware "+
			"readiness dashboard measures protection against, 1 to 9999999", consoleFieldConfigured),
			validation.ToDiagFunc(validation.IntBetween(1, 9999999))),
		consoleBoolField("automatic_label_application_on_ven_activation", "Whether label mapping rules run when a VEN activates", consoleFieldConfigured),
		consoleBoolField("rule_based_label_maker_schedule_enabled", "Whether label mapping rules run on the schedule below", consoleFieldConfigured),
		{key: "rule_based_label_maker_schedule", mode: consoleFieldConfigured,
			schema: &schema.Schema{Type: schema.TypeList, Optional: true, Computed: true, MaxItems: 1,
				Description: "When the label mapping rules run",
				Elem: &schema.Resource{Schema: map[string]*schema.Schema{
					"schedule_time": {Type: schema.TypeString, Required: true, Description: "Time of day the rules run, e.g. `02:00`"},
					"frequency": {Type: schema.TypeString, Required: true, Description: "`daily`, `weekly` or `monthly`",
						ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice(labelMakerFrequencies, false))},
					"day_of_week": {Type: schema.TypeList, Optional: true, Elem: &schema.Schema{Type: schema.TypeString},
						Description: "Days the weekly schedule runs on"},
					"day_of_month": {Type: schema.TypeInt, Optional: true, Description: "Day the monthly schedule runs on, 1 to 31",
						ValidateDiagFunc: validation.ToDiagFunc(validation.IntBetween(1, 31))},
				}}},
			expand:  expandLabelMakerSchedule,
			flatten: flattenLabelMakerSchedule},
		consoleBoolField("advanced_ruleset_display", "Whether the UI shows rulesets in advanced mode, with scopes on every ruleset", consoleFieldConfigured),
		consoleBoolField("ven_maintenance_token_required", "Whether VEN tamper protection requires a maintenance token", consoleFieldConfigured),
		consoleStringField("cloud_secure_tenant_id", "CloudSecure tenant id paired with this organization", consoleFieldConfigured),
		consoleIntField("max_explorer_query_timespan_days", "Longest timespan an Explorer query may cover", consoleFieldReadOnly),
		consoleIntField("max_rule_search_provider_consumer_entities", "Most providers and consumers a rule search may name", consoleFieldReadOnly),
		consoleBoolField("use_census_permissions", "Whether permissions come from the Console (census) rather than the PCE database", consoleFieldReadOnly),
		consoleStringField("label_display", "How the UI shows labels", consoleFieldReadOnly),
		consoleBoolField("clone_detection_enabled", "Whether cloned VENs are detected", consoleFieldReadOnly),
		consoleStringField("automatic_clone_reactivation", "Which cloned workloads are reactivated automatically", consoleFieldReadOnly),
	},
}

func expandLabelMakerSchedule(v interface{}) interface{} {
	list, _ := v.([]interface{})
	if len(list) == 0 || list[0] == nil {
		return map[string]interface{}{}
	}
	block := list[0].(map[string]interface{})
	out := map[string]interface{}{
		"schedule_time": block["schedule_time"],
		"frequency":     block["frequency"],
	}
	if days := listToStrings(block["day_of_week"]); len(days) > 0 {
		out["day_of_week"] = days
	}
	if dom, _ := block["day_of_month"].(int); dom > 0 {
		out["day_of_month"] = dom
	}
	return out
}

func flattenLabelMakerSchedule(data *gabs.Container) interface{} {
	sched := data.S("rule_based_label_maker_schedule")
	if sched == nil || sched.Data() == nil {
		return []interface{}{}
	}
	return []interface{}{map[string]interface{}{
		"schedule_time": gabsString(sched, "schedule_time"),
		"frequency":     gabsString(sched, "frequency"),
		"day_of_week":   gabsStrings(sched, "day_of_week"),
		"day_of_month":  gabsInt(sched, "day_of_month"),
	}}
}

var pceReportSettings = consoleSettings{
	pce:  true,
	name: "report_settings",
	path: "/orgs/%d/settings/reports",
	noun: "report settings",
	description: "Manages how long the PCE keeps generated reports and how many may be queued " +
		"(`/orgs/{org}/settings/reports`). A field left out keeps its current value." + saasWriteCaveat,
	fields: []consoleField{
		consoleStringField("href", "URI of the settings", consoleFieldReadOnly),
		withValidation(consoleIntField("report_retention_days", "Days a generated report is kept, 1 to 7", consoleFieldConfigured),
			validation.ToDiagFunc(validation.IntBetween(1, 7))),
		withValidation(consoleIntField("max_queued_reports", "Most reports that may be queued at once, 1 to 25", consoleFieldConfigured),
			validation.ToDiagFunc(validation.IntBetween(1, 25))),
	},
}

var pceTrustedProxyIPs = consoleSettings{
	pce:  true,
	name: "trusted_proxy_ips",
	path: "/orgs/%d/settings/trusted_proxy_ips",
	noun: "trusted proxy IPs",
	description: "Manages the PCE's trusted proxy IP addresses (`/orgs/{org}/settings/trusted_proxy_ips`): the proxies " +
		"whose `X-Forwarded-For` header is believed when recording a client's address. The list is replaced as a " +
		"whole; an absent `trusted_proxy_ips` clears it. In a supercluster each entry names the PCE region it applies to.",
	fields: []consoleField{
		{key: "trusted_proxy_ips", mode: consoleFieldAlways,
			schema: &schema.Schema{Type: schema.TypeSet, Optional: true,
				Description: "Trusted proxies",
				Elem: &schema.Resource{Schema: map[string]*schema.Schema{
					"ip": {Type: schema.TypeString, Required: true, Description: "IPv4 or IPv6 address or CIDR block of the proxy",
						ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty)},
					"pce_fqdn": {Type: schema.TypeString, Optional: true,
						Description: "FQDN of the PCE region the entry applies to; leave empty outside a supercluster"},
				}}},
			expand:  expandTrustedProxyIPs,
			flatten: flattenTrustedProxyIPs},
		consoleIntField("max_trusted_proxy_ips_per_region", "Most entries each PCE region allows", consoleFieldReadOnly),
	},
}

func expandTrustedProxyIPs(v interface{}) interface{} {
	out := []interface{}{}
	set, ok := v.(*schema.Set)
	if !ok {
		return out
	}
	for _, item := range set.List() {
		block := item.(map[string]interface{})
		entry := map[string]interface{}{"ip": block["ip"]}
		if fqdn, _ := block["pce_fqdn"].(string); fqdn != "" {
			entry["pce_fqdn"] = fqdn
		} else {
			entry["pce_fqdn"] = nil
		}
		out = append(out, entry)
	}
	return out
}

func flattenTrustedProxyIPs(data *gabs.Container) interface{} {
	out := []interface{}{}
	for _, entry := range data.S("trusted_proxy_ips").Children() {
		out = append(out, map[string]interface{}{
			"ip":       gabsString(entry, "ip"),
			"pce_fqdn": gabsString(entry, "pce_fqdn"),
		})
	}
	return out
}

// The PCE's own authentication settings, which an on-prem PCE manages here
// and a SaaS tenant in the Console (the demo SaaS PCE answers 404 for them).
var pceAuthenticationSettings = consoleSettings{
	pce:  true,
	name: "authentication_settings",
	path: "/orgs/%d/authentication_settings",
	noun: "authentication settings",
	description: "Manages which authentication type the PCE uses for its users (`/orgs/{org}/authentication_settings`): " +
		"`Local`, `RADIUS`, `SAML` or `LDAP`. On illumio.ai tenants this lives in the Console " +
		"(`illumio-core_console_authentication_settings`) and the PCE endpoint answers 404.",
	fields: []consoleField{
		withValidation(consoleStringField("authentication_type", "`Local`, `RADIUS`, `SAML` or `LDAP`", consoleFieldAlways),
			validation.ToDiagFunc(validation.StringInSlice([]string{"Local", "RADIUS", "SAML", "LDAP"}, false))),
	},
}

var pcePasswordPolicy = consoleSettings{
	pce:  true,
	name: "password_policy",
	path: "/orgs/%d/authentication_settings/password_policy",
	noun: "password policy",
	description: "Manages the password policy of local PCE users (`/orgs/{org}/authentication_settings/password_policy`). " +
		"A field left out keeps its current value. On illumio.ai tenants this lives in the Console " +
		"(`illumio-core_console_password_policy`) and the PCE endpoint answers 404.",
	fields: []consoleField{
		consoleBoolField("require_type_number", "Whether a digit is required", consoleFieldConfigured),
		consoleBoolField("require_type_lowercase", "Whether a lower-case letter is required", consoleFieldConfigured),
		consoleBoolField("require_type_uppercase", "Whether an upper-case letter is required", consoleFieldConfigured),
		consoleBoolField("require_type_symbol", "Whether a symbol is required", consoleFieldConfigured),
		withValidation(consoleIntField("min_characters_per_type", "Minimum characters of each required type", consoleFieldConfigured),
			validation.ToDiagFunc(validation.IntAtLeast(0))),
		withValidation(consoleIntField("min_length", "Minimum password length", consoleFieldConfigured),
			validation.ToDiagFunc(validation.IntAtLeast(1))),
		withValidation(consoleIntField("min_changed_characters", "Characters a new password must differ in", consoleFieldConfigured),
			validation.ToDiagFunc(validation.IntAtLeast(0))),
		withValidation(consoleIntField("history_count", "Previous passwords that cannot be reused", consoleFieldConfigured),
			validation.ToDiagFunc(validation.IntAtLeast(0))),
		withValidation(consoleIntField("expire_time_days", "Days before a password expires; 0 means never", consoleFieldConfigured),
			validation.ToDiagFunc(validation.IntAtLeast(0))),
		withValidation(consoleIntField("session_timeout_minutes", "Minutes of inactivity before a session ends", consoleFieldConfigured),
			validation.ToDiagFunc(validation.IntAtLeast(1))),
		consoleStringField("updated_at", "When the policy was last changed", consoleFieldReadOnly),
	},
}

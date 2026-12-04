// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestPCESettingsResources(t *testing.T) {
	cases := []struct {
		settings   consoleSettings
		config     map[string]interface{}
		wantBody   map[string]interface{}
		absentKeys []string
		wantState  map[string]string
	}{
		{
			settings: pceOrgSettings,
			config: map[string]interface{}{
				"max_api_key_expiration_in_seconds":       -1,
				"ven_maintenance_token_required":          false,
				"rule_based_label_maker_schedule_enabled": true,
				"rule_based_label_maker_schedule": []interface{}{map[string]interface{}{
					"schedule_time": "02:00", "frequency": "weekly", "day_of_week": []interface{}{"monday", "thursday"},
				}},
			},
			wantBody: map[string]interface{}{
				"max_api_key_expiration_in_seconds": float64(-1), "ven_maintenance_token_required": false,
				"rule_based_label_maker_schedule": map[string]interface{}{"schedule_time": "02:00", "frequency": "weekly",
					"day_of_week": []interface{}{"monday", "thursday"}},
			},
			absentKeys: []string{"advanced_ruleset_display", "expired_api_keys_retention_in_seconds", "href", "label_display", "num_assets_requiring_ransomware_protection"},
			wantState: map[string]string{"id": "/orgs/1/settings", "max_api_key_expiration_in_seconds": "-1",
				"expired_api_keys_retention_in_seconds": "7776000", "advanced_ruleset_display": "true", "label_display": "icon",
				"rule_based_label_maker_schedule.0.frequency": "weekly", "rule_based_label_maker_schedule.0.day_of_week.#": "2",
				"num_assets_requiring_ransomware_protection": "166", "href": "/orgs/1/settings"},
		},
		{
			settings:   pceReportSettings,
			config:     map[string]interface{}{"report_retention_days": 3},
			wantBody:   map[string]interface{}{"report_retention_days": float64(3)},
			absentKeys: []string{"max_queued_reports"},
			wantState:  map[string]string{"id": "/orgs/1/settings/reports", "report_retention_days": "3", "max_queued_reports": "25"},
		},
		{
			settings: pceTrustedProxyIPs,
			config: map[string]interface{}{"trusted_proxy_ips": []interface{}{
				map[string]interface{}{"ip": "10.0.0.5"},
				map[string]interface{}{"ip": "10.1.0.0/24", "pce_fqdn": "pce-eu.example.com"},
			}},
			wantState: map[string]string{"id": "/orgs/1/settings/trusted_proxy_ips", "trusted_proxy_ips.#": "2", "max_trusted_proxy_ips_per_region": "100"},
		},
		{
			settings:  pceTrustedProxyIPs,
			config:    map[string]interface{}{},
			wantBody:  map[string]interface{}{"trusted_proxy_ips": []interface{}{}},
			wantState: map[string]string{"trusted_proxy_ips.#": "0"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.settings.name, func(t *testing.T) {
			fake, meta := newFakePCE(t)
			r := tc.settings.resource()
			state := applyConfig(t, r, nil, tc.config, meta)

			puts := fake.calls("PUT", tc.settings.endpoint(meta.IllumioClient))
			if len(puts) != 1 {
				t.Fatalf("expected one PUT, got %v", fake.requests)
			}
			for k, want := range tc.wantBody {
				if got := puts[0].Body[k]; !jsonEqual(got, want) {
					t.Errorf("PUT %s = %#v, want %#v", k, got, want)
				}
			}
			for _, k := range tc.absentKeys {
				if _, present := puts[0].Body[k]; present {
					t.Errorf("PUT carried %s although it was not configured: %v", k, puts[0].Body)
				}
			}
			for k, want := range tc.wantState {
				got := state.Attributes[k]
				if k == "id" {
					got = state.ID
				}
				if got != want {
					t.Errorf("state %s = %q, want %q (all: %v)", k, got, want, state.Attributes)
				}
			}

			diff, err := r.Diff(context.Background(), state, terraform.NewResourceConfigRaw(tc.config), meta)
			if err != nil {
				t.Fatal(err)
			}
			if diff != nil && len(diff.Attributes) > 0 {
				t.Errorf("unexpected drift after apply: %v", diff.Attributes)
			}

			fake.requests = nil
			applyConfig(t, r, state, nil, meta)
			if len(fake.requests) != 0 {
				t.Errorf("destroy touched the PCE: %v", fake.requests)
			}

			d := readDataSource(t, tc.settings.dataSource(), map[string]interface{}{}, meta)
			if d.Id() != tc.settings.endpoint(meta.IllumioClient) {
				t.Errorf("data source id = %q", d.Id())
			}
		})
	}
}

// Trusted proxies: an entry without a region is sent with pce_fqdn null, as
// the schema wants, and the list is replaced rather than merged.
func TestPCETrustedProxyIPsBody(t *testing.T) {
	fake, meta := newFakePCE(t)
	r := pceTrustedProxyIPs.resource()
	state := applyConfig(t, r, nil, map[string]interface{}{"trusted_proxy_ips": []interface{}{
		map[string]interface{}{"ip": "10.0.0.5"}, map[string]interface{}{"ip": "10.1.0.0/24", "pce_fqdn": "pce-eu.example.com"},
	}}, meta)
	put := fake.calls("PUT", "/orgs/1/settings/trusted_proxy_ips")[0]
	ips := put.Body["trusted_proxy_ips"].([]interface{})
	if len(ips) != 2 {
		t.Fatalf("body = %v", put.Body)
	}
	for _, e := range ips {
		m := e.(map[string]interface{})
		if m["ip"] == "10.0.0.5" && m["pce_fqdn"] != nil {
			t.Errorf("pce_fqdn should be null for a plain entry: %v", m)
		}
		if m["ip"] == "10.1.0.0/24" && m["pce_fqdn"] != "pce-eu.example.com" {
			t.Errorf("pce_fqdn lost: %v", m)
		}
	}
	fake.requests = nil
	applyConfig(t, r, state, map[string]interface{}{"trusted_proxy_ips": []interface{}{map[string]interface{}{"ip": "192.0.2.1"}}}, meta)
	if len(fake.proxies) != 1 {
		t.Errorf("list not replaced: %v", fake.proxies)
	}
}

func TestReportTemplateLifecycle(t *testing.T) {
	fake, meta := newFakePCE(t)
	r := resourceIllumioReportTemplate()
	state := applyConfig(t, r, nil, map[string]interface{}{"template_type": "rule_hit_count_report", "enabled": true}, meta)
	if state.ID != "/orgs/1/report_templates/rule_hit_count_report" || state.Attributes["name"] != "Rule Hit Count Report" || state.Attributes["enabled"] != "true" {
		t.Fatalf("state: %v %v", state.ID, state.Attributes)
	}
	if fake.templates["rule_hit_count_report"]["enabled"] != true {
		t.Error("template not enabled on the PCE")
	}
	if put := fake.calls("PUT", "/orgs/1/report_templates/rule_hit_count_report"); len(put) != 1 || len(put[0].Body) != 1 {
		t.Errorf("PUT body must carry enabled only: %v", put)
	}

	state = applyConfig(t, r, state, map[string]interface{}{"template_type": "rule_hit_count_report", "enabled": false}, meta)
	if fake.templates["rule_hit_count_report"]["enabled"] != false || state.Attributes["enabled"] != "false" {
		t.Error("template not disabled")
	}

	// Import by type or by href.
	for _, id := range []string{"rule_hit_count_report", "/orgs/1/report_templates/rule_hit_count_report"} {
		imported, err := r.Importer.StateContext(context.Background(), r.Data(&terraform.InstanceState{ID: id}), meta)
		if err != nil || imported[0].Get("template_type") != "rule_hit_count_report" {
			t.Errorf("import %q: %v %v", id, err, imported[0].Get("template_type"))
		}
	}

	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"template_type": "nope", "enabled": true})
	if diags := r.CreateContext(context.Background(), d, meta); !diags.HasError() {
		t.Error("unknown template accepted")
	}

	ds := readDataSource(t, datasourceIllumioReportTemplates(), map[string]interface{}{}, meta)
	if ds.Get("items.#") != 2 || ds.Get("items.1.template_type") != "rule_hit_count_report" {
		t.Errorf("templates listed: %v", ds.Get("items"))
	}

	fake.requests = nil
	applyConfig(t, r, state, nil, meta)
	if len(fake.requests) != 0 {
		t.Error("destroy must not touch the PCE")
	}
}

func TestOptionalFeatureLifecycle(t *testing.T) {
	fake, meta := newFakePCE(t)
	r := resourceIllumioOptionalFeature()
	state := applyConfig(t, r, nil, map[string]interface{}{"name": "ransomware_readiness_dashboard", "enabled": false}, meta)
	if state.ID != "ransomware_readiness_dashboard" || state.Attributes["enabled"] != "false" {
		t.Fatalf("state: %v", state.Attributes)
	}
	put := fake.calls("PUT", "/orgs/1/optional_features")
	items, _ := put[0].Body["___items___"].([]interface{})
	if len(put) != 1 || len(items) != 1 || items[0].(map[string]interface{})["key"] != nil {
		t.Errorf("PUT body = %v", put)
	}

	// A keyed feature carries its key; the fake refuses to enable it without one.
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"name": "editable_dns_client_rule", "enabled": true})
	if diags := r.CreateContext(context.Background(), d, meta); !diags.HasError() {
		t.Error("enabling a keyed feature without a key should fail")
	}
	keyed := applyConfig(t, r, nil, map[string]interface{}{"name": "editable_dns_client_rule", "enabled": true, "key": "unlock-me"}, meta)
	if keyed.Attributes["enabled"] != "true" || keyed.Attributes["key"] != "unlock-me" {
		t.Errorf("keyed feature state: %v", keyed.Attributes)
	}

	// A feature the PCE does not list leaves state.
	rd := r.Data(&terraform.InstanceState{ID: "ui_analytics", Attributes: map[string]string{"name": "ui_analytics"}})
	if diags := r.ReadContext(context.Background(), rd, meta); diags.HasError() || rd.Id() != "" {
		t.Errorf("unknown feature kept in state: %v %q", diags, rd.Id())
	}

	ds := readDataSource(t, datasourceIllumioOptionalFeatures(), map[string]interface{}{}, meta)
	if ds.Get("items.#") != 3 || ds.Get("items.0.preview") != true {
		t.Errorf("features listed: %v", ds.Get("items"))
	}
}

func TestDefaultVENReleaseLifecycle(t *testing.T) {
	fake, meta := newFakePCE(t)
	r := resourceIllumioDefaultVENRelease()

	// For every type: PUT .../default {release}.
	state := applyConfig(t, r, nil, map[string]interface{}{"release": "26.2.21-2110"}, meta)
	if put := fake.calls("PUT", "/orgs/1/software/ven/releases/default"); len(put) != 1 || put[0].Path != "/orgs/1/software/ven/releases/default" || put[0].Body["release"] != "26.2.21-2110" {
		t.Errorf("PUT = %v", put)
	}
	if state.ID != "/orgs/1/software/ven/releases/default" || state.Attributes["href"] != "/orgs/1/software/ven/releases/26.2.21-2110" || state.Attributes["default_release_ven_types.#"] != "2" {
		t.Errorf("state: %v", state.Attributes)
	}

	// Per type: PUT .../defaults [{href, ven_type}].
	fake.requests = nil
	config := map[string]interface{}{"release": "25.2.40-4047", "ven_types": []interface{}{"endpoint"}}
	state = applyConfig(t, r, state, config, meta)
	puts := fake.calls("PUT", "/orgs/1/software/ven/releases/defaults")
	items, _ := puts[0].Body["___items___"].([]interface{})
	if len(puts) != 1 || len(items) != 1 || items[0].(map[string]interface{})["ven_type"] != "endpoint" ||
		items[0].(map[string]interface{})["href"] != "/orgs/1/software/ven/releases/25.2.40-4047" {
		t.Errorf("defaults PUT = %v", puts)
	}
	if state.Attributes["release"] != "25.2.40-4047" || state.Attributes["default_release_ven_types.0"] != "endpoint" {
		t.Errorf("state after per-type default: %v", state.Attributes)
	}
	diff, _ := r.Diff(context.Background(), state, terraform.NewResourceConfigRaw(config), meta)
	if diff != nil && len(diff.Attributes) > 0 {
		t.Errorf("drift: %v", diff.Attributes)
	}

	ds := readDataSource(t, datasourceIllumioVENReleases(), map[string]interface{}{"ven_type": "server"}, meta)
	if ds.Get("items.#") != 2 || ds.Get("items.0.release") == "" {
		t.Errorf("releases listed: %v", ds.Get("items"))
	}
	if got := fake.calls("GET", "/orgs/1/software/ven/releases"); !strings.Contains(got[len(got)-1].Path, "releases") {
		t.Errorf("listing path: %v", got)
	}
}

func TestVirtualServerLifecycle(t *testing.T) {
	fake, meta := newFakePCE(t)
	r := resourceIllumioVirtualServer()
	config := map[string]interface{}{
		"name": "web-vip", "mode": "unmanaged",
		"discovered_virtual_server_href": "/orgs/1/discovered_virtual_servers/11111111-2222-4333-8444-555555555555",
		"service_href":                   "/orgs/1/sec_policy/draft/services/7",
		"labels":                         []interface{}{map[string]interface{}{"href": "/orgs/1/labels/1"}, map[string]interface{}{"href": "/orgs/1/labels/2"}},
		"providers": []interface{}{
			map[string]interface{}{"label": []interface{}{map[string]interface{}{"href": "/orgs/1/labels/3"}}},
			map[string]interface{}{"workload": []interface{}{map[string]interface{}{"href": "/orgs/1/workloads/11111111-2222-4333-8444-555555555556"}}},
		},
	}
	state := applyConfig(t, r, nil, config, meta)
	if !strings.HasPrefix(state.ID, "/orgs/1/sec_policy/draft/virtual_servers/") || state.Attributes["href"] != state.ID {
		t.Fatalf("id = %q", state.ID)
	}
	post := fake.calls("POST", "/orgs/1/sec_policy/draft/virtual_servers")[0].Body
	if post["description"] != nil || len(post["labels"].([]interface{})) != 2 || len(post["providers"].([]interface{})) != 2 {
		t.Errorf("create body = %v", post)
	}
	if state.Attributes["discovered_virtual_server.0.vip"] != "10.0.0.10" || state.Attributes["discovered_virtual_server.0.protocol"] != "6" || state.Attributes["update_type"] != "create" {
		t.Errorf("computed fields: %v", state.Attributes)
	}
	if state.Attributes["providers.#"] != "2" || state.Attributes["labels.#"] != "2" {
		t.Errorf("sets: %v", state.Attributes)
	}
	diff, _ := r.Diff(context.Background(), state, terraform.NewResourceConfigRaw(config), meta)
	if diff != nil && len(diff.Attributes) > 0 {
		t.Errorf("drift after create: %v", diff.Attributes)
	}

	// Update: drop labels and providers, change mode; empty arrays must be sent.
	fake.requests = nil
	config["mode"] = "enforced"
	delete(config, "labels")
	delete(config, "providers")
	config["description"] = "front door"
	state = applyConfig(t, r, state, config, meta)
	put := fake.calls("PUT", state.ID)[0].Body
	if l, ok := put["labels"].([]interface{}); !ok || len(l) != 0 {
		t.Errorf("labels must be sent as an empty array: %v", put)
	}
	if p, ok := put["providers"].([]interface{}); !ok || len(p) != 0 {
		t.Errorf("providers must be sent as an empty array: %v", put)
	}
	if state.Attributes["mode"] != "enforced" || state.Attributes["description"] != "front door" || state.Attributes["update_type"] != "update" {
		t.Errorf("state after update: %v", state.Attributes)
	}

	// Data sources: by name, by href, the listing.
	one := readDataSource(t, datasourceIllumioVirtualServer(), map[string]interface{}{"name": "web-vip"}, meta)
	if one.Id() != state.ID || one.Get("service_href") != "/orgs/1/sec_policy/draft/services/7" {
		t.Errorf("by name: %v", one.Id())
	}
	one = readDataSource(t, datasourceIllumioVirtualServer(), map[string]interface{}{"href": state.ID}, meta)
	if one.Get("name") != "web-vip" {
		t.Errorf("by href: %v", one.Get("name"))
	}
	msg := readDataSourceErr(t, datasourceIllumioVirtualServer(), map[string]interface{}{"name": "db-vip"}, meta)
	if !strings.Contains(msg, "web-vip") {
		t.Errorf("miss should suggest: %s", msg)
	}
	many := readDataSource(t, datasourceIllumioVirtualServers(), map[string]interface{}{"name": "web"}, meta)
	if many.Get("items.#") != 1 || many.Get("items.0.discovered_virtual_server.0.port") != "443" {
		t.Errorf("listing: %v", many.Get("items"))
	}

	// Removed out of band, then delete.
	applyConfig(t, r, state, nil, meta)
	if len(fake.virtualServers) != 0 {
		t.Error("not deleted")
	}
	rd := r.Data(state)
	if diags := r.ReadContext(context.Background(), rd, meta); diags.HasError() || rd.Id() != "" {
		t.Errorf("deleted object still in state: %v %q", diags, rd.Id())
	}
}

func TestEssentialServiceRulesDataSource(t *testing.T) {
	_, meta := newFakePCE(t)
	d := readDataSource(t, datasourceIllumioEssentialServiceRules(), map[string]interface{}{}, meta)
	if d.Id() != "/orgs/1/sec_policy/draft/essential_service_rules" || d.Get("rules.#") != 2 {
		t.Fatalf("rules: %v", d.Get("rules"))
	}
	// Sorted by name: dns_egress before traceroute_ingress.
	if d.Get("rules.0.name") != "dns_egress" || d.Get("rules.0.readonly") != true || d.Get("rules.0.services.#") != 2 ||
		d.Get("rules.0.ip_lists.0.name") != "Any (0.0.0.0/0 and ::/0)" {
		t.Errorf("dns rule: %v", d.Get("rules.0"))
	}
	if d.Get("rules.1.name") != "traceroute_ingress" || d.Get("rules.1.enabled") != false || d.Get("rules.1.services.0.to_port") != "33523" {
		t.Errorf("traceroute rule: %v", d.Get("rules.1"))
	}
}

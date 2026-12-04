// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestLabelMappingRuleLifecycle(t *testing.T) {
	fake, meta := newFakePCE(t)
	r := resourceIllumioLabelMappingRule()

	first := applyConfig(t, r, nil, map[string]interface{}{
		"expression":        `{"property": "hostname", "operator": "starts_with", "values": ["web"]}`,
		"label_assignments": []interface{}{map[string]interface{}{"href": "/orgs/1/labels/1"}},
	}, meta)
	// A disabled rule with a new label, placed first; whitespace in the JSON must not matter.
	config := map[string]interface{}{
		"expression": `{ "logical_operator": "and",
		  "child_expressions": [ {"property": "os", "operator": "contains", "values": ["Windows"]},
		                         {"property": "port", "operator": "is_in", "values": [{"port": 3389, "proto": 6}]} ] }`,
		"label_assignments": []interface{}{map[string]interface{}{"key": "role", "value": "rdp-host"}},
		"enabled":           false,
		"overwrite":         true,
		"position":          0,
	}
	second := applyConfig(t, r, nil, config, meta)

	if second.Attributes["position"] != "0" || second.Attributes["enabled"] != "false" || second.Attributes["overwrite"] != "true" {
		t.Fatalf("state: %v", second.Attributes)
	}
	post := fake.calls("POST", "/orgs/1/label_mapping_rules")
	if len(post) != 2 || post[1].Body["enabled"] != nil || post[1].Body["overwrite"] != true {
		t.Errorf("create body = %v", post[1].Body)
	}
	la := post[1].Body["label_assignments"].([]interface{})[0].(map[string]interface{})["label"].(map[string]interface{})
	if la["key"] != "role" || la["href"] != nil {
		t.Errorf("label assignment by key/value = %v", la)
	}
	if puts := fake.calls("PUT", second.ID); len(puts) != 2 || puts[0].Body["enabled"] != false || puts[1].Path != second.ID+"/reorder" || puts[1].Body["position"] != float64(0) {
		t.Errorf("post-create PUTs = %v", puts)
	}
	if fake.round2().rules[0]["href"] != second.ID || fake.round2().rules[1]["href"] != first.ID {
		t.Error("rule not moved to the front")
	}

	// Re-plan is empty although the JSON was written loosely and came back compact.
	diff, _ := r.Diff(context.Background(), second, terraform.NewResourceConfigRaw(config), meta)
	if diff != nil && len(diff.Attributes) > 0 {
		t.Errorf("drift after apply: %v", diff.Attributes)
	}
	// The first rule now reads back at position 1.
	rd := r.Data(first)
	if diags := r.ReadContext(context.Background(), rd, meta); diags.HasError() || rd.Get("position") != 1 {
		t.Errorf("first rule position = %v (%v)", rd.Get("position"), diags)
	}

	// Update: enable and move to the end; only the reorder and one PUT.
	fake.requests = nil
	config["enabled"] = true
	config["position"] = 1
	second = applyConfig(t, r, second, config, meta)
	puts := fake.calls("PUT", second.ID)
	if len(puts) != 2 || puts[1].Path != second.ID+"/reorder" || puts[1].Body["position"] != float64(1) {
		t.Errorf("update PUTs = %v", puts)
	}
	if second.Attributes["position"] != "1" || second.Attributes["enabled"] != "true" {
		t.Errorf("state after update: %v", second.Attributes)
	}

	// Mixed assignment is rejected before any request.
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{
		"expression":        `{"property": "hostname", "operator": "equals", "values": ["x"]}`,
		"label_assignments": []interface{}{map[string]interface{}{"href": "/orgs/1/labels/1", "key": "role", "value": "x"}},
	})
	if diags := r.CreateContext(context.Background(), d, meta); !diags.HasError() || !strings.Contains(diags[0].Summary, "not both") {
		t.Errorf("mixed assignment accepted: %v", diags)
	}

	ds := readDataSource(t, datasourceIllumioLabelMappingRules(), map[string]interface{}{}, meta)
	if ds.Get("items.#") != 2 || ds.Get("items.1.position") != 1 || ds.Get("items.1.label_assignments.0.key") != "role" {
		t.Errorf("rules listed: %v", ds.Get("items"))
	}

	applyConfig(t, r, second, nil, meta)
	if len(fake.round2().rules) != 1 {
		t.Error("rule not deleted")
	}
}

func TestJSONAttributeHelpers(t *testing.T) {
	if !suppressEquivalentJSON("", `{"a": 1, "b": [1, 2]}`, `{"b":[1,2],"a":1}`, nil) {
		t.Error("equivalent JSON reported as different")
	}
	if suppressEquivalentJSON("", `{"a": 1}`, `{"a": 2}`, nil) {
		t.Error("different JSON reported as equal")
	}
	if diags := validateJSONObject(`[1]`, nil); !diags.HasError() {
		t.Error("an array passed as a JSON object")
	}
	if diags := validateJSONObject(`{"x": {"y": "<tag>"}}`, nil); diags.HasError() {
		t.Error("a valid object was rejected")
	}
	if got := normalizeJSON(`{"x": "<tag>"}`); got != `{"x":"<tag>"}` {
		t.Errorf("HTML escaped: %s", got)
	}
}

func TestReportScheduleLifecycle(t *testing.T) {
	fake, meta := newFakePCE(t)
	r := resourceIllumioReportSchedule()
	config := map[string]interface{}{
		"name": "weekly summary", "report_template_href": "/orgs/1/report_templates/executive_summary_report",
		"report_generation_frequency": "weekly", "report_parameters": `{"report_time_range": {"last_num_days": 7}}`,
		"send_by_email": true,
	}
	state := applyConfig(t, r, nil, config, meta)
	if !strings.HasPrefix(state.ID, "/orgs/1/report_schedules/") || state.Attributes["report_template_name"] != "Executive Summary Report" ||
		state.Attributes["scheduled_at"] == "" || state.Attributes["report_format"] != "pdf" {
		t.Fatalf("state: %v", state.Attributes)
	}
	post := fake.calls("POST", "/orgs/1/report_schedules")[0].Body
	if post["scheduled_at"] != nil || post["report_format"] != nil || post["send_by_email"] != true {
		t.Errorf("create body = %v", post)
	}
	if params, ok := post["report_parameters"].(map[string]interface{}); !ok || params["report_time_range"] == nil {
		t.Errorf("report_parameters not sent as an object: %v", post["report_parameters"])
	}
	diff, _ := r.Diff(context.Background(), state, terraform.NewResourceConfigRaw(config), meta)
	if diff != nil && len(diff.Attributes) > 0 {
		t.Errorf("drift: %v", diff.Attributes)
	}

	config["report_generation_frequency"] = "monthly"
	config["report_format"] = "json"
	state = applyConfig(t, r, state, config, meta)
	if state.Attributes["report_generation_frequency"] != "monthly" || state.Attributes["report_format"] != "json" {
		t.Errorf("state after update: %v", state.Attributes)
	}

	ds := readDataSource(t, datasourceIllumioReportSchedules(), map[string]interface{}{}, meta)
	if ds.Get("items.#") != 1 || ds.Get("items.0.name") != "weekly summary" {
		t.Errorf("schedules listed: %v", ds.Get("items"))
	}
	applyConfig(t, r, state, nil, meta)
	if len(fake.round2().reports) != 0 {
		t.Error("not deleted")
	}
}

func TestInactiveVENCleanupScheduleLifecycle(t *testing.T) {
	fake, meta := newFakePCE(t)
	r := resourceIllumioInactiveVENCleanupSchedule()
	config := map[string]interface{}{
		"name": "stale dev VENs", "inactivity_threshold_in_hours": 72,
		"labels": []interface{}{map[string]interface{}{"href": "/orgs/1/labels/4"}},
	}
	state := applyConfig(t, r, nil, config, meta)
	if state.Attributes["enabled"] != "true" || state.Attributes["uuid"] == "" || state.Attributes["labels.#"] != "1" {
		t.Fatalf("state: %v", state.Attributes)
	}
	config["enabled"] = false
	config["inactivity_threshold_in_hours"] = 24
	state = applyConfig(t, r, state, config, meta)
	put := fake.calls("PUT", state.ID)[0].Body
	if put["enabled"] != false || put["inactivity_threshold_in_hours"] != float64(24) || len(put["labels"].([]interface{})) != 1 {
		t.Errorf("update body = %v", put)
	}
	ds := readDataSource(t, datasourceIllumioInactiveVENCleanupSchedules(), map[string]interface{}{}, meta)
	if ds.Get("items.#") != 1 || ds.Get("items.0.enabled") != false {
		t.Errorf("listed: %v", ds.Get("items"))
	}
	applyConfig(t, r, state, nil, meta)
	rd := r.Data(state)
	if diags := r.ReadContext(context.Background(), rd, meta); diags.HasError() || rd.Id() != "" {
		t.Errorf("deleted schedule still in state: %v", diags)
	}
}

func TestCoreServiceTypeLifecycle(t *testing.T) {
	fake, meta := newFakePCE(t)
	r := resourceIllumioCoreServiceType()
	state := applyConfig(t, r, nil, map[string]interface{}{"name": "DNS", "priority": 3,
		"optional_ports": []interface{}{map[string]interface{}{"port": 5353}, map[string]interface{}{"port": 8000, "to_port": 8010}}}, meta)
	if state.ID != "/orgs/1/core_service_types/1" || state.Attributes["priority"] != "3" || state.Attributes["required_ports.#"] != "1" || state.Attributes["labels.#"] != "1" {
		t.Fatalf("state: %v", state.Attributes)
	}
	put := fake.calls("PUT", "/orgs/1/core_service_types/1")
	if len(put) != 1 || put[0].Body["priority"] != float64(3) || put[0].Body["required_ports"] != nil || put[0].Body["labels"] != nil {
		t.Errorf("only configured fields may be sent: %v", put)
	}
	ports := put[0].Body["optional_ports"].([]interface{})
	if len(ports) != 2 || ports[0].(map[string]interface{})["to_port"] != nil {
		t.Errorf("optional ports = %v", ports)
	}

	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"name": "LDAP", "priority": 1})
	if diags := r.CreateContext(context.Background(), d, meta); !diags.HasError() || !strings.Contains(diags[0].Summary, "NTP") {
		t.Errorf("unknown type should fail with suggestions: %v", diags)
	}
	imported, _ := r.Importer.StateContext(context.Background(), r.Data(&terraform.InstanceState{ID: "NTP"}), meta)
	rd := imported[0]
	if diags := r.ReadContext(context.Background(), rd, meta); diags.HasError() || rd.Id() != "/orgs/1/core_service_types/2" {
		t.Errorf("import by name: %v %q", diags, rd.Id())
	}

	ds := readDataSource(t, datasourceIllumioCoreServiceTypes(), map[string]interface{}{}, meta)
	if ds.Get("items.#") != 2 || ds.Get("items.0.required_ports.0.port") != 53 {
		t.Errorf("types listed: %v", ds.Get("items"))
	}
}

func TestReadOnlyPCEDataSources(t *testing.T) {
	_, meta := newFakePCE(t)

	k := readDataSource(t, datasourceIllumioKubernetesWorkloads(), map[string]interface{}{"namespace": "shop"}, meta)
	if k.Get("items.#") != 1 || k.Get("items.0.kind") != "Deployment" || k.Get("items.0.labels.0.value") != "shop" || k.Get("items.0.container_cluster_href") == "" {
		t.Errorf("kubernetes workloads: %v", k.Get("items"))
	}
	if none := readDataSource(t, datasourceIllumioKubernetesWorkloads(), map[string]interface{}{"namespace": "other"}, meta); none.Get("items.#") != 0 {
		t.Error("namespace filter not sent")
	}

	v := readDataSource(t, datasourceIllumioProductVersion(), map[string]interface{}{}, meta)
	if v.Id() != "26.40.2-63" || v.Get("build") != 63 || v.Get("product_name") != "core" {
		t.Errorf("product version: %v %v", v.Id(), v.Get("version"))
	}

	pc := readDataSource(t, datasourceIllumioPolicyCheck(), map[string]interface{}{
		"src_workload": "/orgs/1/workloads/11111111-2222-4333-8444-555555555556", "dst_external_ip": "10.0.0.9", "port": 443, "protocol": 6}, meta)
	if pc.Get("sec_rules.#") != 1 || pc.Get("sec_rules.0.rule_set_name") != "shop" || pc.Get("deny_rules.#") != 0 || !strings.Contains(pc.Get("sec_rules.0.rule").(string), "allow web") {
		t.Errorf("policy check: %v", pc.Get("sec_rules"))
	}
	// Two workloads: brn is filled in; the fake refuses a check without it.
	ww := readDataSource(t, datasourceIllumioPolicyCheck(), map[string]interface{}{
		"src_workload": "/orgs/1/workloads/11111111-2222-4333-8444-555555555556", "dst_workload": "/orgs/1/workloads/11111111-2222-4333-8444-555555555559", "port": 22, "protocol": 6}, meta)
	if ww.Get("sec_rules.#") != 1 {
		t.Errorf("workload to workload check: %v", ww.Get("sec_rules"))
	}
	if msg := readDataSourceErr(t, datasourceIllumioPolicyCheck(), map[string]interface{}{"dst_external_ip": "10.0.0.9"}, meta); msg == "" {
		t.Error("the PCE's rejection must surface")
	}

	rs := readDataSource(t, datasourceIllumioRuleSearch(), map[string]interface{}{
		"description": "allow web", "enabled": true, "rule_types": []interface{}{"sec_rules"},
		"providers": `[{"label": {"href": "/orgs/1/labels/1"}}]`}, meta)
	if rs.Get("sec_rules.#") != 1 || rs.Get("sec_rules.0.description") != "allow web" || rs.Get("sec_rules.0.update_type") != "update" {
		t.Errorf("rule search: %v", rs.Get("sec_rules"))
	}
	if msg := readDataSourceErr(t, datasourceIllumioRuleSearch(), map[string]interface{}{"providers": `not json`}, meta); !strings.Contains(msg, "valid JSON") {
		t.Errorf("bad JSON must be reported: %s", msg)
	}
}

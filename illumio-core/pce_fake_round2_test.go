// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"fmt"
	"net/http"
	"strings"
)

// The fake PCE's second round: ordered label mapping rules, the two schedule
// collections, core service types, Kubernetes workloads, the version and the
// two policy analysis endpoints.

type fakeRound2 struct {
	rules     []map[string]interface{}
	reports   map[string]map[string]interface{}
	cleanups  map[string]map[string]interface{}
	coreTypes []map[string]interface{}
	seq       int
}

func (f *fakePCE) round2() *fakeRound2 {
	if f.extra == nil {
		f.extra = &fakeRound2{
			reports:  map[string]map[string]interface{}{},
			cleanups: map[string]map[string]interface{}{},
			coreTypes: []map[string]interface{}{
				{"href": "/orgs/1/core_service_types/1", "name": "DNS", "priority": 1, "provider": true, "num_optional_ports_required": 0,
					"required_ports": []interface{}{map[string]interface{}{"port": 53}}, "optional_ports": []interface{}{},
					"labels":     []interface{}{map[string]interface{}{"href": "/orgs/1/labels/9", "key": "role", "value": "DNS"}},
					"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z"},
				{"href": "/orgs/1/core_service_types/2", "name": "NTP", "priority": 2, "provider": true, "num_optional_ports_required": 0,
					"required_ports": []interface{}{map[string]interface{}{"port": 123}}, "optional_ports": []interface{}{}, "labels": []interface{}{},
					"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z"},
			},
		}
	}
	return f.extra
}

// serveRound2 handles the second-round paths; it reports whether it did.
func (f *fakePCE) serveRound2(w http.ResponseWriter, r *http.Request, rel, path string, body map[string]interface{}) bool {
	x := f.round2()
	switch {
	case rel == "label_mapping_rules" || strings.HasPrefix(rel, "label_mapping_rules/"):
		f.serveLabelMappingRules(w, r, rel, path, body)
	case rel == "report_schedules" || strings.HasPrefix(rel, "report_schedules/"):
		f.serveCRUD(w, r, path, body, x.reports, "/orgs/1/report_schedules", func(o map[string]interface{}) {
			tpl, _ := body["report_template"].(map[string]interface{})
			o["report_template"] = map[string]interface{}{"href": tpl["href"], "name": "Executive Summary Report"}
			if o["scheduled_at"] == nil {
				o["scheduled_at"] = "2026-12-05T02:00:00Z"
			}
			if o["report_format"] == nil {
				o["report_format"] = "pdf"
			}
		}, []string{"report_template", "name", "report_generation_frequency", "report_parameters"})
	case rel == "inactive_ven_cleanup_schedules" || strings.HasPrefix(rel, "inactive_ven_cleanup_schedules/"):
		f.serveCRUD(w, r, path, body, x.cleanups, "/orgs/1/inactive_ven_cleanup_schedules", func(o map[string]interface{}) {
			o["uuid"] = strings.TrimPrefix(o["href"].(string), "/orgs/1/inactive_ven_cleanup_schedules/")
			if o["enabled"] == nil {
				o["enabled"] = true
			}
		}, []string{"name", "labels", "inactivity_threshold_in_hours"})
	case rel == "core_service_types" && r.Method == http.MethodGet:
		writeJSON(w, 200, x.coreTypes)
	case strings.HasPrefix(rel, "core_service_types/") && r.Method == http.MethodPut:
		for _, t := range x.coreTypes {
			if t["href"] == path {
				for k, v := range body {
					t[k] = v
				}
				w.WriteHeader(http.StatusNoContent)
				return true
			}
		}
		w.WriteHeader(http.StatusNotFound)
	case rel == "kubernetes_workloads" && r.Method == http.MethodGet:
		list := []interface{}{map[string]interface{}{
			"href": "/orgs/1/kubernetes_workloads/11111111-2222-4333-8444-555555555557", "name": "web", "namespace": "shop", "kind": "Deployment",
			"enforcement_mode": "visibility_only", "visibility_level": "flow_summary",
			"container_cluster":          map[string]interface{}{"href": "/orgs/1/container_clusters/11111111-2222-4333-8444-555555555558"},
			"container_workload_profile": map[string]interface{}{"href": "/orgs/1/container_clusters/11111111-2222-4333-8444-555555555558/container_workload_profiles/1"},
			"labels":                     []interface{}{map[string]interface{}{"href": "/orgs/1/labels/1", "key": "app", "value": "shop"}},
		}}
		if ns := r.URL.Query().Get("namespace"); ns != "" && ns != "shop" {
			list = []interface{}{}
		}
		writeJSON(w, 200, list)
	case path == "/product_version":
		writeJSON(w, 200, map[string]interface{}{"version": "26.40.2", "build": 63, "product_name": "core", "long_display": "26.40.2-63", "short_display": "26.40.2"})
	case strings.HasSuffix(rel, "/policy_check") && r.Method == http.MethodGet:
		q := r.URL.Query()
		bothInternal := q.Get("src_external_ip") == "" && q.Get("dst_external_ip") == ""
		if (bothInternal && q.Get("network_type") == "") || (!bothInternal && q.Get("network_type") != "") {
			writeJSON(w, http.StatusNotAcceptable, map[string]string{"token": "input_validation_error", "message": "Invalid combination of network_type and source / destination."})
			return true
		}
		if r.URL.Query().Get("src_workload") == "" || r.URL.Query().Get("port") == "" {
			writeJSON(w, http.StatusNotAcceptable, map[string]string{"token": "invalid_request", "message": "src and port required"})
			return true
		}
		writeJSON(w, 200, map[string]interface{}{
			"sec_rules": []interface{}{map[string]interface{}{"href": "/orgs/1/sec_policy/draft/rule_sets/5/sec_rules/9", "enabled": true,
				"description": "allow web", "rule_set": map[string]interface{}{"href": "/orgs/1/sec_policy/draft/rule_sets/5", "name": "shop"}}},
			"deny_rules": []interface{}{}, "override_deny_rules": []interface{}{},
		})
	case strings.HasSuffix(rel, "/rule_search") && r.Method == http.MethodPost:
		writeJSON(w, 200, map[string]interface{}{
			"sec_rules": []interface{}{map[string]interface{}{"href": "/orgs/1/sec_policy/draft/rule_sets/5/sec_rules/9", "enabled": true,
				"description": fmt.Sprint(body["description"]), "update_type": "update", "rule_set": map[string]interface{}{"href": "/orgs/1/sec_policy/draft/rule_sets/5", "name": "shop"}}},
			"deny_rules": []interface{}{},
		})
	default:
		return false
	}
	return true
}

// serveCRUD is a plain href-keyed collection: POST creates (201 with the
// object), GET lists or reads, PUT replaces fields (204), DELETE removes (204).
func (f *fakePCE) serveCRUD(w http.ResponseWriter, r *http.Request, path string, body map[string]interface{},
	store map[string]map[string]interface{}, collection string, decorate func(map[string]interface{}), required []string) {
	switch {
	case path == collection && r.Method == http.MethodGet:
		list := []interface{}{}
		for _, o := range store {
			list = append(list, o)
		}
		writeJSON(w, 200, list)
	case path == collection && r.Method == http.MethodPost:
		for _, k := range required {
			if body[k] == nil {
				writeJSON(w, http.StatusNotAcceptable, map[string]string{"token": "invalid_request", "message": k + " is required"})
				return
			}
		}
		f.round2().seq++
		o := map[string]interface{}{"href": fmt.Sprintf("%s/00000000-0000-4000-8000-%012d", collection, f.round2().seq),
			"created_at": "2026-12-04T10:00:00Z", "updated_at": "2026-12-04T10:00:00Z"}
		for k, v := range body {
			o[k] = v
		}
		decorate(o)
		store[o["href"].(string)] = o
		writeJSON(w, http.StatusCreated, o)
	default:
		o, ok := store[path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, 200, o)
		case http.MethodPut:
			for k, v := range body {
				o[k] = v
			}
			decorate(o)
			o["updated_at"] = "2026-12-04T11:00:00Z"
			w.WriteHeader(http.StatusNoContent)
		case http.MethodDelete:
			delete(store, path)
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

func (f *fakePCE) serveLabelMappingRules(w http.ResponseWriter, r *http.Request, rel, path string, body map[string]interface{}) {
	x := f.round2()
	collection := "/orgs/1/label_mapping_rules"
	find := func(href string) int {
		for i, rule := range x.rules {
			if rule["href"] == href {
				return i
			}
		}
		return -1
	}
	switch {
	case path == collection && r.Method == http.MethodGet:
		list := []interface{}{}
		for _, rule := range x.rules {
			list = append(list, rule)
		}
		writeJSON(w, 200, list)
	case path == collection && r.Method == http.MethodPost:
		if body["expression"] == nil || body["label_assignments"] == nil {
			writeJSON(w, http.StatusNotAcceptable, map[string]string{"token": "invalid_request", "message": "expression and label_assignments are required"})
			return
		}
		if body["enabled"] != nil {
			writeJSON(w, http.StatusNotAcceptable, map[string]string{"token": "invalid_request", "message": "enabled is not allowed on create"})
			return
		}
		x.seq++
		rule := map[string]interface{}{"href": fmt.Sprintf("%s/00000000-0000-4000-8000-%012d", collection, x.seq), "enabled": true,
			"overwrite": false, "created_at": "2026-12-04T10:00:00Z", "updated_at": "2026-12-04T10:00:00Z"}
		for k, v := range body {
			rule[k] = v
		}
		x.rules = append(x.rules, rule)
		writeJSON(w, http.StatusCreated, rule)
	case strings.HasSuffix(rel, "/reorder") && r.Method == http.MethodPut:
		href := strings.TrimSuffix(path, "/reorder")
		i := find(href)
		pos, _ := body["position"].(float64)
		if i < 0 || int(pos) < 0 || int(pos) >= len(x.rules) {
			writeJSON(w, http.StatusNotAcceptable, map[string]string{"token": "invalid_request", "message": "bad position"})
			return
		}
		rule := x.rules[i]
		x.rules = append(x.rules[:i], x.rules[i+1:]...)
		rest := append([]map[string]interface{}{}, x.rules[int(pos):]...)
		x.rules = append(append(x.rules[:int(pos)], rule), rest...)
		w.WriteHeader(http.StatusNoContent)
	default:
		i := find(path)
		if i < 0 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, 200, x.rules[i])
		case http.MethodPut:
			for k, v := range body {
				x.rules[i][k] = v
			}
			w.WriteHeader(http.StatusNoContent)
		case http.MethodDelete:
			x.rules = append(x.rules[:i], x.rules[i+1:]...)
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"golang.org/x/time/rate"

	"github.com/illumio/terraform-provider-illumio-core/client"
)

// fakePCE is an in-memory stand-in for the parts of the PCE REST API the
// settings and virtual server resources use, with the shapes of the Core 26.1
// JSON schemas and a live 26.40 PCE: settings PUTs answer 204 and keep what
// they are not sent, the trusted proxy list and optional features are arrays,
// virtual servers are draft policy objects keyed by href.
type fakePCE struct {
	mu             sync.Mutex
	settings       map[string]interface{}
	reportSettings map[string]interface{}
	proxies        []interface{}
	templates      map[string]map[string]interface{}
	features       []map[string]interface{}
	releases       []map[string]interface{}
	virtualServers map[string]map[string]interface{}
	seq            int
	requests       []fakeRequest
	// extra holds the second-round collections; see pce_fake_round2_test.go.
	extra *fakeRound2
	// extra3 holds access management; see pce_fake_round3_test.go.
	extra3 *fakeRound3
}

const fakeOrg = 1

func newFakePCE(t *testing.T) (*fakePCE, Config) {
	t.Helper()
	f := &fakePCE{
		settings: map[string]interface{}{
			"href": "/orgs/1/settings", "num_assets_requiring_ransomware_protection": 166,
			"automatic_label_application_on_ven_activation": false, "rule_based_label_maker_schedule_enabled": false,
			"rule_based_label_maker_schedule": nil, "max_explorer_query_timespan_days": 97,
			"max_api_key_expiration_in_seconds": 7776000, "expired_api_keys_retention_in_seconds": 7776000,
			"advanced_ruleset_display": true, "label_display": "icon", "ven_maintenance_token_required": false,
			"clone_detection_enabled": true, "automatic_clone_reactivation": "any_workloads", "use_census_permissions": true,
			"max_rule_search_provider_consumer_entities": 8, "cloud_secure_tenant_id": "tenant-1",
		},
		reportSettings: map[string]interface{}{"href": "/orgs/1/settings/reports", "report_retention_days": 7, "max_queued_reports": 25},
		proxies:        []interface{}{},
		templates: map[string]map[string]interface{}{
			"executive_summary_report": {"href": "/orgs/1/report_templates/executive_summary_report", "name": "Executive Summary Report", "enabled": true, "show_in_ui": true, "report_parameters": map[string]interface{}{}},
			"rule_hit_count_report":    {"href": "/orgs/1/report_templates/rule_hit_count_report", "name": "Rule Hit Count Report", "enabled": false, "show_in_ui": true, "report_parameters": map[string]interface{}{}},
		},
		features: []map[string]interface{}{
			{"name": "pki_authentication_enabled", "preview": true, "enabled": false},
			{"name": "ransomware_readiness_dashboard", "enabled": true},
			{"name": "editable_dns_client_rule", "enabled": false},
		},
		releases: []map[string]interface{}{
			{"href": "/orgs/1/software/ven/releases/25.2.40-4047", "org_id": 1, "release": "25.2.40-4047", "default": true,
				"default_release_ven_types": []interface{}{"server", "endpoint"}, "ven_types": []interface{}{"server", "endpoint"}},
			{"href": "/orgs/1/software/ven/releases/26.2.21-2110", "org_id": 1, "release": "26.2.21-2110", "default": false,
				"default_release_ven_types": []interface{}{}, "ven_types": []interface{}{"server", "endpoint"}},
		},
		virtualServers: map[string]map[string]interface{}{},
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)

	c, err := client.NewV2(srv.URL, fakeOrg, "api_user", "api_secret", 5, rate.NewLimiter(rate.Inf, 1), 0, 0, false, "", "", "")
	if err != nil {
		t.Fatalf("NewV2: %v", err)
	}
	return f, Config{IllumioClient: c}
}

func (f *fakePCE) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if u, p, ok := r.BasicAuth(); !ok || u != "api_user" || p != "api_secret" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/v2")
	raw, _ := io.ReadAll(r.Body)
	var body map[string]interface{}
	var list []interface{}
	if len(raw) > 0 {
		if raw[0] == '[' {
			_ = json.Unmarshal(raw, &list)
		} else {
			_ = json.Unmarshal(raw, &body)
		}
	}
	f.requests = append(f.requests, fakeRequest{Method: r.Method, Path: path, Body: body})
	if list != nil {
		f.requests[len(f.requests)-1].Body = map[string]interface{}{"___items___": list}
	}

	rel := strings.TrimPrefix(path, fmt.Sprintf("/orgs/%d/", fakeOrg))
	if f.serveRound2(w, r, rel, path, body) {
		return
	}
	if f.serveRound3(w, r, rel, path, body) {
		return
	}
	switch {
	case rel == "settings":
		f.serveMerge(w, r, f.settings, body)
	case rel == "settings/reports":
		f.serveMerge(w, r, f.reportSettings, body)
	case rel == "settings/trusted_proxy_ips":
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, 200, map[string]interface{}{"max_trusted_proxy_ips_per_region": 100, "trusted_proxy_ips": f.proxies})
		case http.MethodPut:
			ips, _ := body["trusted_proxy_ips"].([]interface{})
			if ips == nil {
				writeJSON(w, http.StatusNotAcceptable, map[string]string{"token": "invalid_request", "message": "trusted_proxy_ips is required"})
				return
			}
			f.proxies = ips
			w.WriteHeader(http.StatusNoContent)
		}
	case rel == "report_templates" && r.Method == http.MethodGet:
		list := []interface{}{}
		for _, k := range []string{"executive_summary_report", "rule_hit_count_report"} {
			list = append(list, f.templates[k])
		}
		writeJSON(w, 200, list)
	case strings.HasPrefix(rel, "report_templates/"):
		tpl, ok := f.templates[strings.TrimPrefix(rel, "report_templates/")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, 200, tpl)
		case http.MethodPut:
			if _, ok := body["enabled"].(bool); !ok {
				writeJSON(w, http.StatusNotAcceptable, map[string]string{"token": "invalid_request", "message": "enabled is required"})
				return
			}
			tpl["enabled"] = body["enabled"]
			w.WriteHeader(http.StatusNoContent)
		}
	case rel == "optional_features":
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, 200, f.features)
		case http.MethodPut:
			for _, item := range list {
				m := item.(map[string]interface{})
				if m["name"] == "editable_dns_client_rule" && m["enabled"] == true && m["key"] == nil {
					writeJSON(w, http.StatusNotAcceptable, map[string]string{"token": "invalid_request", "message": "key required"})
					return
				}
				found := false
				for _, feat := range f.features {
					if feat["name"] == m["name"] {
						feat["enabled"] = m["enabled"]
						found = true
					}
				}
				if !found {
					writeJSON(w, http.StatusNotAcceptable, map[string]string{"token": "invalid_request", "message": "unknown feature"})
					return
				}
			}
			w.WriteHeader(http.StatusNoContent)
		}
	case rel == "software/ven/releases" && r.Method == http.MethodGet:
		writeJSON(w, 200, f.releases)
	case rel == "software/ven/releases/default" && r.Method == http.MethodPut:
		if !f.setDefaultRelease(fmt.Sprint(body["release"]), []string{"server", "endpoint"}, true) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case rel == "software/ven/releases/defaults" && r.Method == http.MethodPut:
		for _, item := range list {
			m := item.(map[string]interface{})
			href := fmt.Sprint(m["href"])
			if !f.setDefaultRelease(href[strings.LastIndex(href, "/")+1:], []string{fmt.Sprint(m["ven_type"])}, false) {
				w.WriteHeader(http.StatusNotFound)
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	case rel == "sec_policy/draft/essential_service_rules" && r.Method == http.MethodGet:
		writeJSON(w, 200, map[string]interface{}{
			"href": "/orgs/1/sec_policy/draft/essential_service_rules", "created_at": "2026-08-29T01:40:22Z", "updated_at": "2026-08-29T01:40:22Z",
			"dns_egress": map[string]interface{}{"direction": "egress", "readonly": true, "enabled": true,
				"ip_lists":         []interface{}{map[string]interface{}{"href": "/orgs/1/sec_policy/draft/ip_lists/1", "name": "Any (0.0.0.0/0 and ::/0)"}},
				"ingress_services": []interface{}{map[string]interface{}{"proto": 17, "port": "53"}, map[string]interface{}{"proto": 6, "port": "53"}}},
			"traceroute_ingress": map[string]interface{}{"direction": "ingress", "readonly": false, "enabled": false,
				"ip_lists":         []interface{}{},
				"ingress_services": []interface{}{map[string]interface{}{"proto": 17, "port": "33434", "to_port": "33523"}}},
		})
	case strings.HasPrefix(rel, "sec_policy/draft/virtual_servers"):
		f.serveVirtualServers(w, r, path, body)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// serveMerge is a settings object: GET returns it, PUT merges and answers 204.
func (f *fakePCE) serveMerge(w http.ResponseWriter, r *http.Request, store map[string]interface{}, body map[string]interface{}) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, store)
	case http.MethodPut:
		if len(body) == 0 {
			writeJSON(w, http.StatusNotAcceptable, map[string]string{"token": "invalid_request", "message": "empty body"})
			return
		}
		for k, v := range body {
			if k == "href" {
				continue
			}
			store[k] = v
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (f *fakePCE) setDefaultRelease(release string, venTypes []string, exclusive bool) bool {
	var target map[string]interface{}
	for _, r := range f.releases {
		if r["release"] == release {
			target = r
		}
	}
	if target == nil {
		return false
	}
	for _, r := range f.releases {
		types := []interface{}{}
		for _, t := range r["default_release_ven_types"].([]interface{}) {
			keep := true
			for _, vt := range venTypes {
				if t == vt {
					keep = false
				}
			}
			if keep {
				types = append(types, t)
			}
		}
		r["default_release_ven_types"] = types
		r["default"] = len(types) > 0
	}
	types := target["default_release_ven_types"].([]interface{})
	for _, vt := range venTypes {
		types = append(types, vt)
	}
	target["default_release_ven_types"] = types
	target["default"] = true
	return true
}

func (f *fakePCE) serveVirtualServers(w http.ResponseWriter, r *http.Request, path string, body map[string]interface{}) {
	collection := fmt.Sprintf("/orgs/%d/sec_policy/draft/virtual_servers", fakeOrg)
	switch {
	case path == collection && r.Method == http.MethodGet:
		list := []interface{}{}
		name := r.URL.Query().Get("name")
		for _, vs := range f.virtualServers {
			if name != "" && !strings.Contains(strings.ToLower(fmt.Sprint(vs["name"])), strings.ToLower(name)) {
				continue
			}
			list = append(list, vs)
		}
		writeJSON(w, 200, list)
	case path == collection && r.Method == http.MethodPost:
		for _, k := range []string{"name", "service", "discovered_virtual_server", "mode", "labels", "providers"} {
			if body[k] == nil {
				writeJSON(w, http.StatusNotAcceptable, map[string]string{"token": "invalid_request", "message": k + " is required"})
				return
			}
		}
		f.seq++
		href := fmt.Sprintf("%s/00000000-0000-4000-8000-%012d", collection, f.seq)
		vs := map[string]interface{}{"href": href, "update_type": "create", "created_at": "2026-12-04T10:00:00Z",
			"updated_at": "2026-12-04T10:00:00Z", "created_by": map[string]interface{}{"href": "/users/1"}}
		for k, v := range body {
			vs[k] = v
		}
		dvs, _ := body["discovered_virtual_server"].(map[string]interface{})
		vs["discovered_virtual_server"] = map[string]interface{}{"href": dvs["href"], "name": "vip-web", "dvs_identifier": "dvs-1", "mode": "snat",
			"vip_port": map[string]interface{}{"vip": "10.0.0.10", "protocol": 6, "port": "443"}}
		f.virtualServers[href] = vs
		writeJSON(w, http.StatusCreated, vs)
	default:
		vs, ok := f.virtualServers[path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, 200, vs)
		case http.MethodPut:
			for k, v := range body {
				if k == "discovered_virtual_server" {
					vs[k].(map[string]interface{})["href"] = v.(map[string]interface{})["href"]
					continue
				}
				vs[k] = v
			}
			vs["update_type"] = "update"
			w.WriteHeader(http.StatusNoContent)
		case http.MethodDelete:
			delete(f.virtualServers, path)
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

func (f *fakePCE) calls(method, pathPrefix string) []fakeRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []fakeRequest
	for _, r := range f.requests {
		if r.Method == method && strings.HasPrefix(r.Path, pathPrefix) {
			out = append(out, r)
		}
	}
	return out
}

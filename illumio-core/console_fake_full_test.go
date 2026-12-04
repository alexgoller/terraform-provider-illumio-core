// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// The rest of the fake Console: access restrictions, API keys and the tenant
// settings, with the semantics the REST API reference documents for each.

// fakeKeyLifetime applies the tenant default (max_expiration_in_seconds) to a
// key created without an explicit lifetime.
func fakeKeyLifetime(v interface{}) interface{} {
	if v == nil {
		return 7776000
	}
	return v
}

func fakeConsoleDefaultSettings() map[string]map[string]interface{} {
	return map[string]map[string]interface{}{
		// The Console returns these two as strings.
		"/settings/api_keys":          {"max_expiration_in_seconds": "7776000", "expired_retention_in_seconds": "7776000"},
		"/settings/trusted_proxy_ips": {"trusted_proxy_ips": []interface{}{}, "max_trusted_proxy_ips_per_tenant": "100"},
		"/settings/authentication/password": {
			"min_length": 12, "min_lower_case": 1, "min_upper_case": 1, "min_number": 1, "min_symbol": 1,
			"exclude_username": true, "use_common_password_check": false, "max_age_days": 120, "history_count": 6,
			"mfa_required": true,
			"limits": map[string]interface{}{
				"min_length":    map[string]interface{}{"min": 8, "max": 16},
				"max_age_days":  map[string]interface{}{"min": 0, "max": 365},
				"history_count": map[string]interface{}{"min": 5, "max": 24},
			},
		},
		"/settings/authentication/saml": {
			"idp_cert": "", "idp_sso_target_url": "", "idp_slo_target_url": "", "authn_context": "Unspecified",
			"force_authn": false, "sign_request": false, "issuer_url": "", "identifier_format": "",
			"assertion_consumer_url": "https://acme.illumio.ai/login/acs/1", "consumer_logout_url": "https://acme.illumio.ai/logout",
			"enabled": false, "legacy": false, "logout_enabled": false,
		},
		"/settings/authentication/oidc": {
			"issuer_url": "", "client_id": "", "scope": "openid email profile", "logout_enabled": false,
			"flow": "oidc_server", "client_secret_active": false, "enabled": false,
		},
		"/settings/authentication/passkey": {
			"enabled": true, "require_user_verification": false, "resident_key_requirement": "preferred",
			"allowed_transports":       []interface{}{"usb", "nfc", "ble", "internal", "hybrid", "cable", "smart-card"},
			"authenticator_attachment": "none",
		},
		"/settings/authentication": {"oidc": false, "passkeys": true, "saml": false, "passwords": true},
		"/settings/session": {
			"access_token_expiry": 570, "refresh_token_expiry": 1200, "max_access_token_expiry": 3600,
			"max_refresh_token_expiry": 86400, "inactivity_warning_after_seconds": 600,
			"extend_session_while_active_for_seconds": 86400,
		},
	}
}

func (f *fakeConsole) serveAccessRestrictions(w http.ResponseWriter, r *http.Request, parts []string, body map[string]interface{}) {
	store := func(id string) map[string]interface{} {
		o := map[string]interface{}{
			"id": id, "name": body["name"], "description": body["description"],
			"ips": body["ips"], "enforcement_exclusions": body["enforcement_exclusions"],
			"created_at": "2026-12-03T10:00:00Z", "updated_at": "2026-12-03T10:00:00Z",
			"created_by": map[string]interface{}{"id": "u-1", "name": "Ada", "type": "user", "email": "ada@example.com"},
		}
		if o["enforcement_exclusions"] == nil {
			o["enforcement_exclusions"] = []interface{}{}
		}
		if ips, _ := o["ips"].([]interface{}); len(ips) == 0 {
			return nil
		}
		return o
	}
	switch {
	case len(parts) == 1 && r.Method == http.MethodGet:
		list := []map[string]interface{}{}
		for _, o := range f.restrictions {
			list = append(list, o)
		}
		writeJSON(w, 200, map[string]interface{}{"access_restrictions": list})
	case len(parts) == 1 && r.Method == http.MethodPost:
		for _, o := range f.restrictions {
			if strings.EqualFold(fmt.Sprint(o["name"]), fmt.Sprint(body["name"])) {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "name already in use"})
				return
			}
		}
		o := store(f.nextID("ar"))
		if o == nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "at least one ip is required"})
			return
		}
		f.restrictions[o["id"].(string)] = o
		writeJSON(w, http.StatusCreated, o)
	case len(parts) == 2:
		o, ok := f.restrictions[parts[1]]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, 200, o)
		case http.MethodPut:
			// Replace: omitted description / exclusions are cleared.
			updated := store(parts[1])
			if updated == nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "at least one ip is required"})
				return
			}
			updated["updated_at"] = "2026-12-04T10:00:00Z"
			f.restrictions[parts[1]] = updated
			writeJSON(w, 200, updated)
		case http.MethodDelete:
			delete(f.restrictions, parts[1])
			writeJSON(w, 200, map[string]bool{"deleted": true})
		}
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// serveServiceAccountKeys: POST adds a key (at most two unexpired), DELETE
// removes the ids named in key_ids.
func (f *fakeConsole) serveServiceAccountKeys(w http.ResponseWriter, r *http.Request, accountID string, body map[string]interface{}) {
	account, ok := f.accounts[accountID]
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	keys, _ := account["api_keys"].([]interface{})
	switch r.Method {
	case http.MethodPost:
		if len(keys) >= 2 {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "a service account can have at most 2 unexpired API keys"})
			return
		}
		if body["service_account_id"] != accountID {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "service_account_id must match the path"})
			return
		}
		id := f.nextID("key")
		key := map[string]interface{}{
			"key_id": id, "auth_username": "api_" + id, "state": "active", "created_at": "2026-12-04T10:00:00Z",
			"expires_in_seconds": fakeKeyLifetime(body["expires_in_seconds"]),
		}
		account["api_keys"] = append(keys, key)
		writeJSON(w, http.StatusCreated, map[string]interface{}{
			"key_id": id, "auth_username": "api_" + id, "secret": "s3cr3t-" + id,
			"expires_in_seconds": key["expires_in_seconds"], "created_at": key["created_at"],
		})
	case http.MethodDelete:
		wanted := r.URL.Query()["key_ids"]
		if len(wanted) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "key_ids is required"})
			return
		}
		kept := []interface{}{}
		removed := 0
		for _, k := range keys {
			km := k.(map[string]interface{})
			match := false
			for _, id := range wanted {
				if km["key_id"] == id {
					match = true
				}
			}
			if match {
				removed++
			} else {
				kept = append(kept, k)
			}
		}
		if removed == 0 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		account["api_keys"] = kept
		writeJSON(w, 200, map[string]bool{"deleted": true})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// serveUserAPIKeys handles /users/{id}/api_keys[/{key}]. Only the caller's
// own user may create or edit; the fake treats "user-1" as the caller.
func (f *fakeConsole) serveUserAPIKeys(w http.ResponseWriter, r *http.Request, userID string, rest []string, body map[string]interface{}) {
	own := userID == f.callerUserID()
	switch {
	case len(rest) == 0 && r.Method == http.MethodGet:
		list := []interface{}{}
		for id, k := range f.userKeys {
			if strings.HasPrefix(id, userID+"/") {
				list = append(list, k)
			}
		}
		writeJSON(w, 200, map[string]interface{}{"api_keys": list})
	case len(rest) == 0 && r.Method == http.MethodPost:
		if !own {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "you can only create API keys for your own user"})
			return
		}
		if body["name"] == nil || body["name"] == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name is required"})
			return
		}
		id := f.nextID("ukey")
		key := map[string]interface{}{
			"name": body["name"], "description": body["description"], "key_id": id, "auth_username": "api_" + id,
			"created_at": "2026-12-04T10:00:00Z", "last_login_time": "", "expires_in_seconds": -1,
			"created_by": map[string]interface{}{"id": userID, "name": "Ada", "type": "user", "email": "ada@example.com"},
		}
		if key["description"] == nil {
			key["description"] = ""
		}
		f.userKeys[userID+"/"+id] = key
		created := map[string]interface{}{"secret": "s3cr3t-" + id}
		for k, v := range key {
			created[k] = v
		}
		writeJSON(w, http.StatusCreated, created)
	case len(rest) == 1:
		key, ok := f.userKeys[userID+"/"+rest[0]]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, 200, key)
		case http.MethodPut:
			if !own {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "you can only edit your own API keys"})
				return
			}
			if body["name"] == nil && body["description"] == nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "send name or description"})
				return
			}
			for _, k := range []string{"name", "description"} {
				if v, ok := body[k]; ok {
					key[k] = v
				}
			}
			writeJSON(w, 200, key)
		case http.MethodDelete:
			delete(f.userKeys, userID+"/"+rest[0])
			writeJSON(w, 200, map[string]bool{"deleted": true})
		}
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// callerUserID is the user the fake's API key belongs to: the first user
// created, which the tests create for exactly this purpose.
func (f *fakeConsole) callerUserID() string {
	if _, ok := f.users["user-1"]; ok {
		return "user-1"
	}
	return ""
}

// serveOrgAPIKeys lists keys for one account type, two per page, so the
// pagination in the data source is exercised.
func (f *fakeConsole) serveOrgAPIKeys(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	typ := q.Get("type")
	if typ != "user" && typ != "service_account" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "type must be user or service_account"})
		return
	}
	if (typ == "user" && q.Get("name") != "") || (typ == "service_account" && q.Get("username") != "") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "filter does not apply to this type"})
		return
	}
	all := []map[string]interface{}{}
	if typ == "user" {
		for id, k := range f.userKeys {
			userID := strings.SplitN(id, "/", 2)[0]
			u := f.users[userID]
			if q.Get("username") != "" && (u == nil || !strings.EqualFold(fmt.Sprint(u["email"]), q.Get("username"))) {
				continue
			}
			item := map[string]interface{}{"account_type": "user", "user_id": userID, "service_account_id": "", "expired": false}
			for kk, vv := range k {
				item[kk] = vv
			}
			all = append(all, item)
		}
	} else {
		for id, a := range f.accounts {
			if q.Get("name") != "" && !strings.EqualFold(fmt.Sprint(a["name"]), q.Get("name")) {
				continue
			}
			for _, k := range a["api_keys"].([]interface{}) {
				item := map[string]interface{}{"account_type": "service_account", "user_id": "", "service_account_id": id,
					"name": "", "description": "", "expired": false}
				for kk, vv := range k.(map[string]interface{}) {
					item[kk] = vv
				}
				all = append(all, item)
			}
		}
	}
	// Deterministic order so paging is stable.
	for i := 1; i < len(all); i++ {
		for j := i; j > 0 && fmt.Sprint(all[j]["key_id"]) < fmt.Sprint(all[j-1]["key_id"]); j-- {
			all[j], all[j-1] = all[j-1], all[j]
		}
	}
	start := 0
	if tok := q.Get("page_token"); tok != "" {
		start, _ = strconv.Atoi(strings.TrimPrefix(tok, "page-"))
	}
	const pageSize = 2
	end := start + pageSize
	if end > len(all) {
		end = len(all)
	}
	resp := map[string]interface{}{"api_keys": all[start:end]}
	if end < len(all) {
		resp["next_page_token"] = fmt.Sprintf("page-%d", end)
	}
	writeJSON(w, 200, resp)
}

// serveSettings: GET returns the current value; PUT merges (keep what is
// omitted) except for the replace-everything endpoints, and validates the
// documented constraints that matter to the resources.
func (f *fakeConsole) serveSettings(w http.ResponseWriter, r *http.Request, path string, body map[string]interface{}) {
	current, ok := f.settings[path]
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, current)
	case http.MethodPut:
		switch path {
		case "/settings/trusted_proxy_ips":
			ips, _ := body["trusted_proxy_ips"].([]interface{})
			if ips == nil {
				ips = []interface{}{}
			}
			current["trusted_proxy_ips"] = ips
		case "/settings/authentication/passkey":
			for _, k := range []string{"require_user_verification", "resident_key_requirement", "allowed_transports", "authenticator_attachment"} {
				if body[k] == nil {
					writeJSON(w, http.StatusBadRequest, map[string]string{"error": k + " is required"})
					return
				}
				current[k] = body[k]
			}
		case "/settings/session":
			if body["refresh_token_expiry"] == nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "refresh_token_expiry is required"})
				return
			}
			for k, v := range body {
				current[k] = v
			}
		case "/settings/api_keys":
			// Documented and observed as strings.
			for k, v := range body {
				if _, isString := v.(string); !isString {
					writeJSON(w, http.StatusBadRequest, map[string]string{"error": k + " must be a string"})
					return
				}
				current[k] = v
			}
		case "/settings/authentication/oidc":
			for k, v := range body {
				if k == "client_secret" {
					current["client_secret_active"] = true
					continue
				}
				current[k] = v
			}
			if body["client_secret_active"] == false || body["flow"] == "oidc_client" {
				current["client_secret_active"] = false
			}
		case "/settings/authentication":
			for k, v := range body {
				current[k] = v
			}
			if body["saml"] == true {
				current["oidc"] = false
			} else if body["oidc"] == true {
				current["saml"] = false
			}
		default:
			for k, v := range body {
				if k == "idp_cert" && v == "" {
					continue
				}
				current[k] = v
			}
		}
		writeJSON(w, 200, current)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

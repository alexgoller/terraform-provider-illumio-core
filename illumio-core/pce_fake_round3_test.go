// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"fmt"
	"net/http"
	"strings"
)

// The fake PCE's access management: principals, permissions, service accounts
// with keys, access restrictions, AD security principals, SAML and LDAP
// configs, users with keys, roles.
type fakeRound3 struct {
	principals   map[string]map[string]interface{}
	permissions  map[string]map[string]interface{}
	accounts     map[string]map[string]interface{}
	restrictions map[string]map[string]interface{}
	adPrincipals map[string]map[string]interface{}
	ldap         map[string]map[string]interface{}
	saml         map[string]interface{}
	userKeys     map[string]map[string]interface{}
	authSettings map[string]interface{}
	password     map[string]interface{}
	seq          int
}

func (f *fakePCE) round3() *fakeRound3 {
	if f.extra3 == nil {
		f.extra3 = &fakeRound3{
			principals: map[string]map[string]interface{}{}, permissions: map[string]map[string]interface{}{},
			accounts: map[string]map[string]interface{}{}, restrictions: map[string]map[string]interface{}{},
			adPrincipals: map[string]map[string]interface{}{}, ldap: map[string]map[string]interface{}{},
			userKeys: map[string]map[string]interface{}{},
			saml: map[string]interface{}{"href": "/orgs/1/authentication_settings/saml_configs/11111111-2222-4333-8444-555555555560",
				"cluster_fqdn": "pce.example.com", "idp_sso_target_url": "", "idp_slo_target_url": "", "idp_cert": "", "authn_context": "",
				"force_authn": false, "sign_authn_request": false, "issuer": "https://pce.example.com/login", "consumer_service_url": "https://pce.example.com/login/acs",
				"consumer_logout_url": "https://pce.example.com/login/logout", "updated_at": "2026-01-01T00:00:00Z"},
			authSettings: map[string]interface{}{"authentication_type": "Local"},
			password: map[string]interface{}{"require_type_number": true, "require_type_lowercase": true, "require_type_uppercase": true, "require_type_symbol": false,
				"min_characters_per_type": 1, "min_length": 8, "min_changed_characters": 1, "history_count": 5, "expire_time_days": 0, "session_timeout_minutes": 30,
				"updated_at": "2026-01-01T00:00:00Z"},
		}
	}
	return f.extra3
}

func (f *fakePCE) serveRound3(w http.ResponseWriter, r *http.Request, rel, path string, body map[string]interface{}) bool {
	x := f.round3()
	switch {
	case rel == "roles" && r.Method == http.MethodGet:
		list := []interface{}{}
		for _, n := range []string{"read_only", "admin", "owner", "ruleset_manager"} {
			list = append(list, map[string]interface{}{"href": "/orgs/1/roles/" + n})
		}
		writeJSON(w, 200, list)
	case rel == "auth_security_principals" || strings.HasPrefix(rel, "auth_security_principals/"):
		if r.Method == http.MethodPost && body["type"] == nil {
			writeJSON(w, http.StatusNotAcceptable, map[string]string{"token": "invalid_request", "message": "type required"})
			return true
		}
		f.serveCRUD(w, r, path, body, x.principals, "/orgs/1/auth_security_principals", func(o map[string]interface{}) {
			if ar, ok := o["access_restriction"].(map[string]interface{}); ok && ar["href"] != nil {
				o["access_restriction"] = map[string]interface{}{"href": ar["href"]}
			} else {
				o["access_restriction"] = nil
			}
		}, []string{"type", "name", "display_name"})
	case rel == "permissions" || strings.HasPrefix(rel, "permissions/"):
		if r.Method == http.MethodGet && path == "/orgs/1/permissions" && r.URL.Query().Get("auth_security_principal") != "" {
			list := []interface{}{}
			for _, p := range x.permissions {
				if p["auth_security_principal"].(map[string]interface{})["href"] == r.URL.Query().Get("auth_security_principal") {
					list = append(list, p)
				}
			}
			writeJSON(w, 200, list)
			return true
		}
		f.serveCRUD(w, r, path, body, x.permissions, "/orgs/1/permissions", func(o map[string]interface{}) {}, []string{"role", "scope", "auth_security_principal"})
	case rel == "service_accounts" || strings.HasPrefix(rel, "service_accounts/"):
		f.serveServiceAccountsPCE(w, r, rel, path, body)
	case rel == "access_restrictions" || strings.HasPrefix(rel, "access_restrictions/"):
		f.serveCRUD(w, r, path, body, x.restrictions, "/orgs/1/access_restrictions", func(o map[string]interface{}) {
			if o["enforcement_exclusions"] == nil {
				o["enforcement_exclusions"] = []interface{}{}
			}
		}, []string{"name", "ips"})
	case rel == "security_principals" || strings.HasPrefix(rel, "security_principals/"):
		if r.Method == http.MethodPost {
			sid := fmt.Sprint(body["sid"])
			if _, dup := x.adPrincipals["/orgs/1/security_principals/"+sid]; dup {
				writeJSON(w, http.StatusNotAcceptable, map[string]string{"token": "sid_must_be_unique", "message": "duplicate"})
				return true
			}
			o := map[string]interface{}{"href": "/orgs/1/security_principals/" + sid, "sid": sid, "name": body["name"], "description": body["description"],
				"deleted": false, "used_by_ruleset": false, "created_at": "2026-12-04T10:00:00Z", "updated_at": "2026-12-04T10:00:00Z"}
			x.adPrincipals[o["href"].(string)] = o
			writeJSON(w, http.StatusCreated, o)
			return true
		}
		f.serveCRUD(w, r, path, body, x.adPrincipals, "/orgs/1/security_principals", func(o map[string]interface{}) {}, nil)
	case rel == "authentication_settings":
		f.serveMerge(w, r, x.authSettings, body)
	case rel == "authentication_settings/password_policy":
		f.serveMerge(w, r, x.password, body)
	case rel == "authentication_settings/saml_configs" && r.Method == http.MethodGet:
		writeJSON(w, 200, []interface{}{x.saml})
	case path == x.saml["href"]:
		if r.Method == http.MethodPut {
			if body["sign_authn_request"] == true {
				x.saml["pce_signing_cert"] = "-----BEGIN CERTIFICATE-----"
			}
		}
		f.serveMerge(w, r, x.saml, body)
	case rel == "authentication_settings/ldap_configs" || strings.HasPrefix(rel, "authentication_settings/ldap_configs/"):
		f.serveCRUD(w, r, path, body, x.ldap, "/orgs/1/authentication_settings/ldap_configs", func(o map[string]interface{}) {
			if _, ok := o["bind_password"]; ok {
				o["is_bind_password_set"] = o["bind_password"] != nil && o["bind_password"] != ""
				delete(o, "bind_password")
			}
			if o["pce_fqdn"] == nil {
				o["pce_fqdn"] = "pce.example.com"
			}
			if o["request_timeout_seconds"] == nil {
				o["request_timeout_seconds"] = 5
			}
		}, []string{"address", "port", "authentication_method", "user_base_distinguished_name", "username_attribute"})
	case path == "/users" && r.Method == http.MethodGet:
		writeJSON(w, 200, []interface{}{
			map[string]interface{}{"href": "/users/1", "username": "ada@example.com", "full_name": "Ada Lovelace", "time_zone": "UTC", "type": "local", "locked": false, "effective_groups": []interface{}{}},
			map[string]interface{}{"href": "/users/2", "username": "bob@example.com", "full_name": "Bob Byron", "time_zone": "UTC", "type": "external", "locked": true, "effective_groups": []interface{}{"ops"}},
		})
	case path == "/users/1" && r.Method == http.MethodGet:
		writeJSON(w, 200, map[string]interface{}{"href": "/users/1", "username": "ada@example.com", "full_name": "Ada Lovelace", "time_zone": "UTC", "type": "local", "locked": false})
	case strings.HasPrefix(path, "/users/") && strings.Contains(path, "/api_keys"):
		f.serveUserKeysPCE(w, r, path, body)
	default:
		return false
	}
	return true
}

func (f *fakePCE) serveServiceAccountsPCE(w http.ResponseWriter, r *http.Request, rel, path string, body map[string]interface{}) {
	x := f.round3()
	collection := "/orgs/1/service_accounts"
	switch {
	case path == collection && r.Method == http.MethodGet:
		list := []interface{}{}
		for _, a := range x.accounts {
			if n := r.URL.Query().Get("name"); n != "" && !strings.Contains(fmt.Sprint(a["name"]), n) {
				continue
			}
			list = append(list, a)
		}
		writeJSON(w, 200, list)
	case path == collection && r.Method == http.MethodPost:
		perms, _ := body["permissions"].([]interface{})
		if body["name"] == nil || len(perms) == 0 || body["api_key"] == nil {
			writeJSON(w, http.StatusNotAcceptable, map[string]string{"token": "invalid_request", "message": "name, permissions and api_key are required"})
			return
		}
		x.seq++
		href := fmt.Sprintf("%s/00000000-0000-4000-8000-%012d", collection, x.seq)
		keyID := fmt.Sprintf("k%d", x.seq)
		exp := body["api_key"].(map[string]interface{})["expires_in_seconds"]
		if exp == "default" {
			exp = float64(7776000)
		}
		key := map[string]interface{}{"key_id": keyID, "auth_username": "api_" + keyID, "name": nil, "state": "active", "expires_in_seconds": exp, "created_at": "2026-12-04T10:00:00Z"}
		a := map[string]interface{}{"href": href, "name": body["name"], "description": body["description"], "access_restriction": body["access_restriction"],
			"permissions": perms, "api_keys": []interface{}{key}}
		x.accounts[href] = a
		created := map[string]interface{}{"href": href, "name": a["name"], "description": a["description"], "permissions": perms,
			"api_key": map[string]interface{}{"key_id": keyID, "auth_username": "api_" + keyID, "secret": "s3cr3t-" + keyID}}
		writeJSON(w, http.StatusCreated, created)
	case strings.Contains(rel, "/api_keys"):
		account := path[:strings.Index(path, "/api_keys")]
		a, ok := x.accounts[account]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		keys := a["api_keys"].([]interface{})
		switch r.Method {
		case http.MethodPost:
			x.seq++
			keyID := fmt.Sprintf("k%d", x.seq)
			exp := body["expires_in_seconds"]
			if exp == "default" {
				exp = float64(7776000)
			}
			a["api_keys"] = append(keys, map[string]interface{}{"key_id": keyID, "auth_username": "api_" + keyID, "state": "active", "expires_in_seconds": exp, "created_at": "2026-12-04T11:00:00Z"})
			// The live PCE answers with the username and secret only.
			writeJSON(w, http.StatusCreated, map[string]interface{}{"auth_username": "api_" + keyID, "secret": "s3cr3t-" + keyID})
		case http.MethodDelete:
			keyID := path[strings.LastIndex(path, "/")+1:]
			kept := []interface{}{}
			for _, k := range keys {
				if k.(map[string]interface{})["key_id"] != keyID {
					kept = append(kept, k)
				}
			}
			if len(kept) == len(keys) {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			a["api_keys"] = kept
			w.WriteHeader(http.StatusNoContent)
		}
	default:
		a, ok := x.accounts[path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, 200, a)
		case http.MethodPut:
			for k, v := range body {
				a[k] = v
			}
			w.WriteHeader(http.StatusNoContent)
		case http.MethodDelete:
			delete(x.accounts, path)
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

func (f *fakePCE) serveUserKeysPCE(w http.ResponseWriter, r *http.Request, path string, body map[string]interface{}) {
	x := f.round3()
	collection := "/users/1/api_keys"
	if !strings.HasPrefix(path, collection) {
		writeJSON(w, http.StatusForbidden, map[string]string{"token": "forbidden", "message": "not your user"})
		return
	}
	switch {
	case path == collection && r.Method == http.MethodPost:
		x.seq++
		keyID := fmt.Sprintf("uk%d", x.seq)
		k := map[string]interface{}{"href": collection + "/" + keyID, "key_id": keyID, "name": body["name"], "description": body["description"], "auth_username": "api_" + keyID,
			"created_at": "2026-12-04T10:00:00Z", "last_login_on": "", "expires_in_seconds": -1}
		if k["description"] == nil {
			k["description"] = ""
		}
		x.userKeys[k["href"].(string)] = k
		created := map[string]interface{}{"secret": "s3cr3t-" + keyID}
		for kk, vv := range k {
			created[kk] = vv
		}
		writeJSON(w, http.StatusCreated, created)
	default:
		k, ok := x.userKeys[path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, 200, k)
		case http.MethodPut:
			for kk, vv := range body {
				k[kk] = vv
			}
			w.WriteHeader(http.StatusNoContent)
		case http.MethodDelete:
			delete(x.userKeys, path)
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

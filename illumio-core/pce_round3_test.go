// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestAuthSecurityPrincipalAndPermissionLifecycle(t *testing.T) {
	fake, meta := newFakePCE(t)
	ar := applyConfig(t, resourceIllumioPCEAccessRestriction(), nil, map[string]interface{}{"name": "office", "ips": []interface{}{"203.0.113.0/24"}}, meta)
	if !strings.HasPrefix(ar.ID, "/orgs/1/access_restrictions/") || ar.Attributes["enforcement_exclusions.#"] != "0" {
		t.Fatalf("access restriction: %v", ar.Attributes)
	}

	pr := resourceIllumioAuthSecurityPrincipal()
	principal := applyConfig(t, pr, nil, map[string]interface{}{"type": "group", "name": "ops-team"}, meta)
	post := fake.calls("POST", "/orgs/1/auth_security_principals")[0].Body
	if post["display_name"] != "ops-team" || post["type"] != "group" {
		t.Errorf("create body = %v", post)
	}
	if principal.Attributes["display_name"] != "ops-team" || principal.Attributes["access_restriction_href"] != "" {
		t.Errorf("principal state: %v", principal.Attributes)
	}
	principal = applyConfig(t, pr, principal, map[string]interface{}{"type": "group", "name": "ops-team", "display_name": "Operations", "access_restriction_href": ar.ID}, meta)
	put := fake.calls("PUT", principal.ID)[0].Body
	if put["type"] != nil || put["access_restriction"].(map[string]interface{})["href"] != ar.ID {
		t.Errorf("update body = %v", put)
	}
	if principal.Attributes["access_restriction_href"] != ar.ID {
		t.Errorf("state after update: %v", principal.Attributes)
	}

	perm := resourceIllumioPermission()
	grant := applyConfig(t, perm, nil, map[string]interface{}{
		"role_href": "/orgs/1/roles/ruleset_manager", "auth_security_principal_href": principal.ID,
		"scope": []interface{}{
			map[string]interface{}{"label": []interface{}{map[string]interface{}{"href": "/orgs/1/labels/1"}}},
			map[string]interface{}{"label_group": []interface{}{map[string]interface{}{"href": "/orgs/1/sec_policy/draft/label_groups/2"}}},
		},
	}, meta)
	body := fake.calls("POST", "/orgs/1/permissions")[0].Body
	scope := body["scope"].([]interface{})
	labels, groups := 0, 0
	for _, s := range scope {
		entry := s.(map[string]interface{})
		if entry["label"] != nil {
			labels++
		}
		if entry["label_group"] != nil {
			groups++
		}
	}
	if len(scope) != 2 || labels != 1 || groups != 1 {
		t.Errorf("scope body = %v", scope)
	}
	if grant.Attributes["scope.#"] != "2" {
		t.Errorf("grant state: %v", grant.Attributes)
	}
	// Unscoped grant sends an empty scope array.
	global := applyConfig(t, perm, nil, map[string]interface{}{"role_href": "/orgs/1/roles/owner", "auth_security_principal_href": principal.ID}, meta)
	posts := fake.calls("POST", "/orgs/1/permissions")
	if s, ok := posts[1].Body["scope"].([]interface{}); !ok || len(s) != 0 {
		t.Errorf("unscoped grant body = %v", posts[1].Body)
	}

	ds := readDataSource(t, datasourceIllumioPermissions(), map[string]interface{}{"auth_security_principal": principal.ID}, meta)
	if ds.Get("items.#") != 2 {
		t.Errorf("permissions listed: %v", ds.Get("items"))
	}
	roles := readDataSource(t, datasourceIllumioRoles(), map[string]interface{}{}, meta)
	if roles.Get("items.#") != 4 || roles.Get("hrefs.owner") != "/orgs/1/roles/owner" {
		t.Errorf("roles: %v", roles.Get("hrefs"))
	}
	one := readDataSource(t, authSecurityPrincipalKind.dataSourceOne(), map[string]interface{}{"name": "ops-team"}, meta)
	if one.Id() != principal.ID || one.Get("type") != "group" {
		t.Errorf("principal by name: %v", one.Id())
	}
	many := readDataSource(t, pceAccessRestrictionKind.dataSourceMany(), map[string]interface{}{}, meta)
	if many.Get("items.#") != 1 || many.Get("items.0.ips.0") != "203.0.113.0/24" {
		t.Errorf("restrictions listed: %v", many.Get("items"))
	}

	applyConfig(t, perm, global, nil, meta)
	applyConfig(t, perm, grant, nil, meta)
	applyConfig(t, pr, principal, nil, meta)
	if len(fake.round3().permissions) != 0 || len(fake.round3().principals) != 0 {
		t.Error("not deleted")
	}
}

func TestPCEServiceAccountLifecycle(t *testing.T) {
	fake, meta := newFakePCE(t)
	r := resourceIllumioPCEServiceAccount()
	config := map[string]interface{}{"name": "ci", "description": "pipeline",
		"permissions": []interface{}{map[string]interface{}{"role_href": "/orgs/1/roles/ruleset_manager",
			"scope": []interface{}{map[string]interface{}{"label": []interface{}{map[string]interface{}{"href": "/orgs/1/labels/1"}}}}}}}
	state := applyConfig(t, r, nil, config, meta)
	post := fake.calls("POST", "/orgs/1/service_accounts")[0].Body
	if post["api_key"].(map[string]interface{})["expires_in_seconds"] != "default" {
		t.Errorf("default lifetime must be the word default: %v", post["api_key"])
	}
	if state.Attributes["secret"] != "s3cr3t-k1" || state.Attributes["auth_username"] != "api_k1" || state.Attributes["permissions.#"] != "1" {
		t.Fatalf("state: %v", state.Attributes)
	}
	diff, _ := r.Diff(context.Background(), state, terraform.NewResourceConfigRaw(config), meta)
	if diff != nil && len(diff.Attributes) > 0 {
		t.Errorf("drift: %v", diff.Attributes)
	}

	explicit := applyConfig(t, r, nil, map[string]interface{}{"name": "ci2", "api_key_expires_in_seconds": -1,
		"permissions": []interface{}{map[string]interface{}{"role_href": "/orgs/1/roles/owner"}}}, meta)
	posts := fake.calls("POST", "/orgs/1/service_accounts")
	if posts[1].Body["api_key"].(map[string]interface{})["expires_in_seconds"] != float64(-1) {
		t.Errorf("explicit lifetime: %v", posts[1].Body["api_key"])
	}

	// Rotation key on the first account.
	kr := resourceIllumioPCEServiceAccountAPIKey()
	key := applyConfig(t, kr, nil, map[string]interface{}{"service_account_href": state.ID, "expires_in_seconds": 3600}, meta)
	if key.Attributes["secret"] == "" || key.Attributes["expires_in_seconds"] != "3600" || key.Attributes["state"] != "active" {
		t.Fatalf("key state: %v", key.Attributes)
	}
	imported, err := kr.Importer.StateContext(context.Background(), kr.Data(&terraform.InstanceState{ID: state.ID + "/k3"}), meta)
	if err != nil || imported[0].Get("service_account_href") != state.ID || imported[0].Id() != "k3" {
		t.Errorf("import: %v %v", err, imported)
	}
	one := readDataSource(t, pceServiceAccountKind.dataSourceOne(), map[string]interface{}{"name": "ci"}, meta)
	if one.Get("api_keys.#") != 2 || one.Get("permissions.0.role_href") != "/orgs/1/roles/ruleset_manager" {
		t.Errorf("account data source: %v", one.Get("api_keys"))
	}
	applyConfig(t, kr, key, nil, meta)
	if len(fake.round3().accounts[state.ID]["api_keys"].([]interface{})) != 1 {
		t.Error("key not deleted")
	}
	applyConfig(t, r, explicit, nil, meta)
	applyConfig(t, r, state, nil, meta)
	if len(fake.round3().accounts) != 0 {
		t.Error("accounts not deleted")
	}
}

func TestSecurityPrincipalLifecycle(t *testing.T) {
	fake, meta := newFakePCE(t)
	r := resourceIllumioSecurityPrincipal()
	config := map[string]interface{}{"sid": "S-1-5-21-3967917948-4012392808-1110388204-1107", "name": "Finance"}
	state := applyConfig(t, r, nil, config, meta)
	if state.ID != "/orgs/1/security_principals/S-1-5-21-3967917948-4012392808-1110388204-1107" || state.Attributes["used_by_ruleset"] != "false" {
		t.Fatalf("state: %v", state.Attributes)
	}
	d := schema.TestResourceDataRaw(t, r.Schema, config)
	if diags := r.CreateContext(context.Background(), d, meta); !diags.HasError() {
		t.Error("duplicate SID accepted")
	}
	config["description"] = "finance department"
	state = applyConfig(t, r, state, config, meta)
	if put := fake.calls("PUT", state.ID)[0].Body; put["sid"] != nil || put["description"] != "finance department" {
		t.Errorf("update body = %v", put)
	}
	one := readDataSource(t, securityPrincipalKind.dataSourceOne(), map[string]interface{}{"sid": "S-1-5-21-3967917948-4012392808-1110388204-1107"}, meta)
	if one.Get("name") != "Finance" {
		t.Errorf("by sid: %v", one.Get("name"))
	}
	applyConfig(t, r, state, nil, meta)
	if len(fake.round3().adPrincipals) != 0 {
		t.Error("not deleted")
	}
}

func TestIdentityProviderResources(t *testing.T) {
	fake, meta := newFakePCE(t)

	// Authentication settings and password policy on the settings framework.
	auth := applyConfig(t, pceAuthenticationSettings.resource(), nil, map[string]interface{}{"authentication_type": "SAML"}, meta)
	if auth.ID != "/orgs/1/authentication_settings" || fake.round3().authSettings["authentication_type"] != "SAML" {
		t.Errorf("auth settings: %v", auth.Attributes)
	}
	pw := applyConfig(t, pcePasswordPolicy.resource(), nil, map[string]interface{}{"min_length": 12, "require_type_symbol": true}, meta)
	put := fake.calls("PUT", "/orgs/1/authentication_settings/password_policy")[0].Body
	if len(put) != 2 || put["min_length"] != float64(12) {
		t.Errorf("password policy body = %v", put)
	}
	if pw.Attributes["session_timeout_minutes"] != "30" || pw.Attributes["history_count"] != "5" {
		t.Errorf("password policy state: %v", pw.Attributes)
	}

	// SAML: the single config is found without an href; only configured fields go out.
	sr := resourceIllumioSAMLConfig()
	saml := applyConfig(t, sr, nil, map[string]interface{}{"idp_sso_target_url": "https://idp.example.com/sso", "sign_authn_request": true}, meta)
	if saml.ID != fake.round3().saml["href"] || saml.Attributes["consumer_service_url"] == "" || saml.Attributes["pce_signing_cert"] == "" {
		t.Fatalf("saml state: %v", saml.Attributes)
	}
	sput := fake.calls("PUT", saml.ID)[0].Body
	if len(sput) != 2 || sput["idp_cert"] != nil {
		t.Errorf("saml body = %v", sput)
	}
	fake.requests = nil
	applyConfig(t, sr, saml, nil, meta)
	if len(fake.requests) != 0 {
		t.Error("destroying the SAML config must not touch the PCE")
	}
	sds := readDataSource(t, datasourceIllumioSAMLConfigs(), map[string]interface{}{}, meta)
	if sds.Get("items.#") != 1 || sds.Get("items.0.idp_sso_target_url") != "https://idp.example.com/sso" {
		t.Errorf("saml configs listed: %v", sds.Get("items"))
	}

	// LDAP: bind password sent, never read back.
	lr := resourceIllumioLDAPConfig()
	config := map[string]interface{}{"address": "ldap.example.com", "port": 636, "authentication_method": "LDAPS",
		"user_base_distinguished_name": "ou=people,dc=example,dc=com", "username_attribute": "uid",
		"bind_distinguished_name": "cn=svc,dc=example,dc=com", "bind_password": "hunter2"}
	ldap := applyConfig(t, lr, nil, config, meta)
	if ldap.Attributes["is_bind_password_set"] != "true" || ldap.Attributes["bind_password"] != "hunter2" || ldap.Attributes["pce_fqdn"] != "pce.example.com" {
		t.Fatalf("ldap state: %v", ldap.Attributes)
	}
	diff, _ := lr.Diff(context.Background(), ldap, terraform.NewResourceConfigRaw(config), meta)
	if diff != nil && len(diff.Attributes) > 0 {
		t.Errorf("ldap drift: %v", diff.Attributes)
	}
	config["port"] = 389
	config["authentication_method"] = "STARTTLS"
	ldap = applyConfig(t, lr, ldap, config, meta)
	lput := fake.calls("PUT", ldap.ID)[0].Body
	if lput["pce_fqdn"] != nil || lput["port"] != float64(389) {
		t.Errorf("ldap update body = %v", lput)
	}
	lds := readDataSource(t, datasourceIllumioLDAPConfigs(), map[string]interface{}{}, meta)
	if lds.Get("items.#") != 1 {
		t.Errorf("ldap listed: %v", lds.Get("items"))
	}
	if _, has := datasourceIllumioLDAPConfigs().Schema["items"].Elem.(*schema.Resource).Schema["bind_password"]; has {
		t.Error("data source exposes bind_password")
	}
	applyConfig(t, lr, ldap, nil, meta)
	if len(fake.round3().ldap) != 0 {
		t.Error("ldap not deleted")
	}
}

func TestPCEUsersAndUserAPIKeys(t *testing.T) {
	fake, meta := newFakePCE(t)
	u := readDataSource(t, datasourceIllumioUser(), map[string]interface{}{"username": "ADA@example.com"}, meta)
	if u.Id() != "/users/1" || u.Get("full_name") != "Ada Lovelace" {
		t.Errorf("user by username: %v", u.Id())
	}
	all := readDataSource(t, datasourceIllumioUsers(), map[string]interface{}{}, meta)
	if all.Get("items.#") != 2 || all.Get("items.1.locked") != true || all.Get("items.1.effective_groups.0") != "ops" {
		t.Errorf("users: %v", all.Get("items"))
	}
	msg := readDataSourceErr(t, datasourceIllumioUser(), map[string]interface{}{"username": "nobody@example.com"}, meta)
	if !strings.Contains(msg, "ada@example.com") {
		t.Errorf("miss should suggest usernames: %s", msg)
	}

	r := resourceIllumioPCEUserAPIKey()
	key := applyConfig(t, r, nil, map[string]interface{}{"user_href": "/users/1", "name": "automation"}, meta)
	if key.ID != "uk1" || key.Attributes["secret"] == "" || key.Attributes["href"] != "/users/1/api_keys/uk1" {
		t.Fatalf("key state: %v", key.Attributes)
	}
	key = applyConfig(t, r, key, map[string]interface{}{"user_href": "/users/1", "name": "automation", "description": "nightly"}, meta)
	if key.Attributes["description"] != "nightly" || key.Attributes["secret"] == "" {
		t.Errorf("after update: %v", key.Attributes)
	}
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"user_href": "/users/2", "name": "x"})
	if diags := r.CreateContext(context.Background(), d, meta); !diags.HasError() || !strings.Contains(diags[0].Summary, "forbidden") {
		t.Errorf("another user's key: %v", diags)
	}
	imported, err := r.Importer.StateContext(context.Background(), r.Data(&terraform.InstanceState{ID: "/users/1/uk1"}), meta)
	if err != nil || imported[0].Get("user_href") != "/users/1" || imported[0].Id() != "uk1" {
		t.Errorf("import: %v", err)
	}
	applyConfig(t, r, key, nil, meta)
	if len(fake.round3().userKeys) != 0 {
		t.Error("key not deleted")
	}
}

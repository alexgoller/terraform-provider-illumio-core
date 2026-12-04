// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func readDataSource(t *testing.T, ds *schema.Resource, raw map[string]interface{}, meta interface{}) *schema.ResourceData {
	t.Helper()
	d := schema.TestResourceDataRaw(t, ds.Schema, raw)
	if diags := ds.ReadContext(context.Background(), d, meta); diags.HasError() {
		t.Fatalf("read: %v", diags)
	}
	return d
}

func readDataSourceErr(t *testing.T, ds *schema.Resource, raw map[string]interface{}, meta interface{}) string {
	t.Helper()
	d := schema.TestResourceDataRaw(t, ds.Schema, raw)
	diags := ds.ReadContext(context.Background(), d, meta)
	if !diags.HasError() {
		t.Fatalf("expected an error")
	}
	return diags[0].Summary
}

func TestGabsIntReadsNumbersAndStrings(t *testing.T) {
	c, _ := gabs.ParseJSON([]byte(`{"n": 42, "s": "7776000", "neg": "-1", "bad": "x", "arr": ["a", 1, "b"]}`))
	for key, want := range map[string]int{"n": 42, "s": 7776000, "neg": -1, "bad": 0, "missing": 0} {
		if got := gabsInt(c, key); got != want {
			t.Errorf("gabsInt(%s) = %d, want %d", key, got, want)
		}
	}
	if got := gabsStrings(c, "arr"); len(got) != 2 || got[1] != "b" {
		t.Errorf("gabsStrings = %v", got)
	}
}

func TestConsoleAccessRestrictionLifecycle(t *testing.T) {
	fake, meta := newFakeConsole(t)
	r := resourceIllumioConsoleAccessRestriction()

	config := map[string]interface{}{
		"name": "office", "description": "HQ egress", "ips": []interface{}{"203.0.113.0/24", "198.51.100.7"},
		"enforcement_exclusions": []interface{}{"api_keys"},
	}
	state := applyConfig(t, r, nil, config, meta)
	if state.ID != "ar-1" || state.Attributes["ips.#"] != "2" || state.Attributes["created_at"] == "" {
		t.Fatalf("state after create: %v", state.Attributes)
	}

	// Update: drop the description and the exclusion; both must be sent
	// (cleared), not omitted and kept.
	fake.requests = nil
	delete(config, "description")
	delete(config, "enforcement_exclusions")
	config["ips"] = []interface{}{"203.0.113.0/24"}
	state = applyConfig(t, r, state, config, meta)
	puts := fake.calls("PUT", "/access_restrictions/ar-1")
	if len(puts) != 1 || puts[0].Body["description"] != "" || len(puts[0].Body["enforcement_exclusions"].([]interface{})) != 0 {
		t.Errorf("update body = %v", puts)
	}
	if state.Attributes["ips.#"] != "1" || state.Attributes["description"] != "" {
		t.Errorf("state after update: %v", state.Attributes)
	}

	// Adoption: the same name from a fresh resource takes over ar-1.
	adopted := applyConfig(t, r, nil, map[string]interface{}{
		"name": "OFFICE", "ips": []interface{}{"192.0.2.1"},
	}, meta)
	if adopted.ID != "ar-1" || len(fake.restrictions) != 1 {
		t.Errorf("adoption created a duplicate: id=%s count=%d", adopted.ID, len(fake.restrictions))
	}
	if ips := fake.restrictions["ar-1"]["ips"].([]interface{}); len(ips) != 1 || ips[0] != "192.0.2.1" {
		t.Errorf("adopted restriction not updated: %v", ips)
	}

	// Destroy, then destroying again is not an error.
	applyConfig(t, r, adopted, nil, meta)
	if len(fake.restrictions) != 0 {
		t.Error("not deleted")
	}
	d := r.Data(adopted)
	if diags := r.DeleteContext(context.Background(), d, meta); diags.HasError() {
		t.Errorf("deleting an already removed restriction: %v", diags)
	}
}

func TestConsoleServiceAccountAPIKeyLifecycle(t *testing.T) {
	fake, meta := newFakeConsole(t)
	account := applyConfig(t, resourceIllumioConsoleServiceAccount(), nil, map[string]interface{}{
		"name": "ci", "roles_and_scopes": []interface{}{grant("owner")},
	}, meta)

	r := resourceIllumioConsoleServiceAccountAPIKey()
	key := applyConfig(t, r, nil, map[string]interface{}{"service_account_id": account.ID, "expires_in_seconds": -1}, meta)
	if key.ID != "key-2" || key.Attributes["secret"] != "s3cr3t-key-2" || key.Attributes["auth_username"] != "api_key-2" {
		t.Fatalf("key state: %v", key.Attributes)
	}
	if key.Attributes["expires_in_seconds"] != "-1" || key.Attributes["state"] != "active" {
		t.Errorf("key attributes not read from the account listing: %v", key.Attributes)
	}
	post := fake.calls("POST", "/service_accounts/"+account.ID+"/api_keys")
	if len(post) != 1 || post[0].Body["service_account_id"] != account.ID || post[0].Body["expires_in_seconds"] != float64(-1) {
		t.Errorf("create body = %v", post)
	}

	// A third unexpired key is a conflict the Console reports.
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"service_account_id": account.ID})
	if diags := r.CreateContext(context.Background(), d, meta); !diags.HasError() || !strings.Contains(diags[0].Summary, "conflict") {
		t.Errorf("third key should conflict, got %v", diags)
	}

	// Default lifetime comes from the tenant when not configured.
	fake.accounts[account.ID]["api_keys"] = fake.accounts[account.ID]["api_keys"].([]interface{})[:1]
	defaulted := applyConfig(t, r, nil, map[string]interface{}{"service_account_id": account.ID}, meta)
	if defaulted.Attributes["expires_in_seconds"] != "7776000" {
		t.Errorf("default lifetime = %v", defaulted.Attributes["expires_in_seconds"])
	}

	// Removed in the Console: Read drops it from state.
	fake.accounts[account.ID]["api_keys"] = fake.accounts[account.ID]["api_keys"].([]interface{})[:1]
	rd := r.Data(defaulted)
	if diags := r.ReadContext(context.Background(), rd, meta); diags.HasError() || rd.Id() != "" {
		t.Errorf("removed key still in state: %v %q", diags, rd.Id())
	}

	// Delete uses the key_ids query parameter.
	fake.requests = nil
	applyConfig(t, r, key, nil, meta)
	if del := fake.calls("DELETE", "/service_accounts/"+account.ID+"/api_keys"); len(del) != 1 {
		t.Errorf("delete calls = %v", del)
	}
	if keys := fake.accounts[account.ID]["api_keys"].([]interface{}); len(keys) != 1 {
		t.Errorf("key not removed: %v", keys)
	}

	// Import takes service_account_id/key_id.
	imported, err := r.Importer.StateContext(context.Background(), r.Data(&terraform.InstanceState{ID: account.ID + "/key-1"}), meta)
	if err != nil || imported[0].Id() != "key-1" || imported[0].Get("service_account_id") != account.ID {
		t.Errorf("import: %v %v", err, imported)
	}
	if _, err := r.Importer.StateContext(context.Background(), r.Data(&terraform.InstanceState{ID: "key-1"}), meta); err == nil {
		t.Error("import without the account id was accepted")
	}
}

func TestConsoleUserAPIKeyLifecycle(t *testing.T) {
	fake, meta := newFakeConsole(t)
	caller := applyConfig(t, resourceIllumioConsoleUser(), nil, map[string]interface{}{
		"email": "ada@example.com", "first_name": "Ada", "last_name": "Lovelace",
	}, meta)
	other := applyConfig(t, resourceIllumioConsoleUser(), nil, map[string]interface{}{
		"email": "bob@example.com", "first_name": "Bob", "last_name": "Byron",
	}, meta)

	r := resourceIllumioConsoleUserAPIKey()
	config := map[string]interface{}{"user_id": caller.ID, "name": "pipeline"}
	key := applyConfig(t, r, nil, config, meta)
	if key.ID != "ukey-3" || key.Attributes["secret"] == "" || key.Attributes["auth_username"] != "api_ukey-3" {
		t.Fatalf("key state: %v", key.Attributes)
	}
	if key.Attributes["expires_in_seconds"] != "-1" {
		t.Errorf("expires_in_seconds = %v", key.Attributes["expires_in_seconds"])
	}

	fake.requests = nil
	config["description"] = "deploys policy"
	key = applyConfig(t, r, key, config, meta)
	if put := fake.calls("PUT", "/users/"+caller.ID+"/api_keys/ukey-3"); len(put) != 1 || put[0].Body["description"] != "deploys policy" {
		t.Errorf("update = %v", put)
	}
	if key.Attributes["description"] != "deploys policy" || key.Attributes["secret"] == "" {
		t.Errorf("state after update: %v", key.Attributes)
	}

	// Another user's key is refused by the Console; the error is passed on.
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"user_id": other.ID, "name": "x"})
	if diags := r.CreateContext(context.Background(), d, meta); !diags.HasError() || !strings.Contains(diags[0].Summary, "forbidden") {
		t.Errorf("expected the Console's forbidden error, got %v", diags)
	}

	applyConfig(t, r, key, nil, meta)
	if len(fake.userKeys) != 0 {
		t.Error("key not deleted")
	}
}

func TestConsoleExternalGroupAndServiceAccountAdoption(t *testing.T) {
	fake, meta := newFakeConsole(t)

	eg := resourceIllumioConsoleExternalGroup()
	first := applyConfig(t, eg, nil, map[string]interface{}{"name": "Ops", "claim": "ops-team",
		"roles_and_scopes": []interface{}{grant("owner")}}, meta)
	second := applyConfig(t, eg, nil, map[string]interface{}{"name": "Operations", "claim": "OPS-TEAM",
		"roles_and_scopes": []interface{}{grant("read_only")}}, meta)
	if first.ID != second.ID || len(fake.groups) != 1 || fake.groups[first.ID]["name"] != "Operations" {
		t.Errorf("external group not adopted: %v", fake.groups)
	}

	sa := resourceIllumioConsoleServiceAccount()
	created := applyConfig(t, sa, nil, map[string]interface{}{"name": "ci", "roles_and_scopes": []interface{}{grant("owner")}}, meta)
	adopted := applyConfig(t, sa, nil, map[string]interface{}{"name": "CI", "description": "adopted",
		"roles_and_scopes": []interface{}{grant("read_only")}}, meta)
	if created.ID != adopted.ID || len(fake.accounts) != 1 {
		t.Fatalf("service account not adopted: %v", fake.accounts)
	}
	if adopted.Attributes["secret"] != "" {
		t.Error("an adopted account must not claim to know a secret")
	}
	if adopted.Attributes["key_id"] != "key-"+created.ID || adopted.Attributes["description"] != "adopted" {
		t.Errorf("adopted account state: %v", adopted.Attributes)
	}
}

// Every settings endpoint: create writes only what is configured (for the
// keep-when-omitted endpoints), read fills in the rest, update changes it,
// delete leaves the Console alone.
func TestConsoleSettingsResources(t *testing.T) {
	cases := []struct {
		settings consoleSettings
		config   map[string]interface{}
		// wantBody is checked against the PUT body: present keys must match,
		// absentKeys must be missing.
		wantBody   map[string]interface{}
		absentKeys []string
		wantState  map[string]string
	}{
		{
			settings:   consoleAPIKeySettings,
			config:     map[string]interface{}{"max_expiration_in_seconds": -1},
			wantBody:   map[string]interface{}{"max_expiration_in_seconds": "-1"},
			absentKeys: []string{"expired_retention_in_seconds"},
			wantState:  map[string]string{"max_expiration_in_seconds": "-1", "expired_retention_in_seconds": "7776000"},
		},
		{
			settings:  consoleTrustedProxyIPs,
			config:    map[string]interface{}{"trusted_proxy_ips": []interface{}{"10.0.0.5", "10.1.0.0/24"}},
			wantState: map[string]string{"trusted_proxy_ips.#": "2", "max_trusted_proxy_ips_per_tenant": "100"},
		},
		{
			settings:   consoleTrustedProxyIPs,
			config:     map[string]interface{}{},
			wantBody:   map[string]interface{}{"trusted_proxy_ips": []interface{}{}},
			absentKeys: nil,
			wantState:  map[string]string{"trusted_proxy_ips.#": "0"},
		},
		{
			settings:   consolePasswordPolicy,
			config:     map[string]interface{}{"min_length": 14, "use_common_password_check": false, "max_age_days": 0},
			wantBody:   map[string]interface{}{"min_length": float64(14), "use_common_password_check": false, "max_age_days": float64(0)},
			absentKeys: []string{"min_lower_case", "mfa_required", "history_count", "limits"},
			wantState: map[string]string{"min_length": "14", "max_age_days": "0", "mfa_required": "true", "history_count": "6",
				"limits.0.min_length.0.max": "16", "limits.0.history_count.0.min": "5"},
		},
		{
			settings: consoleSAMLSettings,
			config: map[string]interface{}{"idp_sso_target_url": "https://idp.example.com/sso", "idp_cert": "MIIC...",
				"sign_request": true, "authn_context": "PasswordProtectedTransport"},
			wantBody:   map[string]interface{}{"idp_sso_target_url": "https://idp.example.com/sso", "sign_request": true},
			absentKeys: []string{"force_authn", "issuer_url", "enabled", "assertion_consumer_url"},
			wantState: map[string]string{"idp_sso_target_url": "https://idp.example.com/sso", "sign_request": "true",
				"assertion_consumer_url": "https://acme.illumio.ai/login/acs/1", "enabled": "false", "force_authn": "false"},
		},
		{
			settings:   consoleOIDCSettings,
			config:     map[string]interface{}{"issuer_url": "https://idp.example.com", "client_id": "abc", "client_secret": "hunter2", "flow": "oidc_server"},
			wantBody:   map[string]interface{}{"client_secret": "hunter2", "client_id": "abc"},
			absentKeys: []string{"logout_enabled", "client_secret_active", "enabled"},
			wantState:  map[string]string{"client_secret_active": "true", "client_secret": "hunter2", "scope": "openid email profile", "enabled": "false"},
		},
		{
			settings: consolePasskeySettings,
			config: map[string]interface{}{"require_user_verification": true, "resident_key_requirement": "required",
				"allowed_transports": []interface{}{"internal", "usb"}, "authenticator_attachment": "platform"},
			wantBody:  map[string]interface{}{"require_user_verification": true, "authenticator_attachment": "platform"},
			wantState: map[string]string{"allowed_transports.#": "2", "enabled": "true", "resident_key_requirement": "required"},
		},
		{
			settings:   consoleAuthenticationSettings,
			config:     map[string]interface{}{"saml": true},
			wantBody:   map[string]interface{}{"saml": true},
			absentKeys: []string{"oidc", "passkeys", "passwords"},
			wantState:  map[string]string{"saml": "true", "oidc": "false", "passkeys": "true", "passwords": "true"},
		},
		{
			settings:   consoleSessionSettings,
			config:     map[string]interface{}{"refresh_token_expiry": 3600, "inactivity_warning_after_seconds": 0},
			wantBody:   map[string]interface{}{"refresh_token_expiry": float64(3600), "inactivity_warning_after_seconds": float64(0)},
			absentKeys: []string{"extend_session_while_active_for_seconds", "access_token_expiry"},
			wantState: map[string]string{"refresh_token_expiry": "3600", "inactivity_warning_after_seconds": "0",
				"extend_session_while_active_for_seconds": "86400", "max_refresh_token_expiry": "86400"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.settings.name, func(t *testing.T) {
			fake, meta := newFakeConsole(t)
			r := tc.settings.resource()
			state := applyConfig(t, r, nil, tc.config, meta)

			if state.ID != tc.settings.id() {
				t.Errorf("id = %q, want %q", state.ID, tc.settings.id())
			}
			puts := fake.calls("PUT", tc.settings.path)
			if len(puts) != 1 {
				t.Fatalf("expected one PUT, got %v", puts)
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
				if got := state.Attributes[k]; got != want {
					t.Errorf("state %s = %q, want %q (all: %v)", k, got, want, state.Attributes)
				}
			}

			// A no-op plan must be empty: Optional+Computed fields read back
			// from the Console must not drift.
			diff, err := r.Diff(context.Background(), state, terraform.NewResourceConfigRaw(tc.config), meta)
			if err != nil {
				t.Fatal(err)
			}
			if diff != nil && len(diff.Attributes) > 0 {
				t.Errorf("unexpected drift after apply: %v", diff.Attributes)
			}

			// Destroy only forgets.
			fake.requests = nil
			applyConfig(t, r, state, nil, meta)
			if len(fake.requests) != 0 {
				t.Errorf("destroy touched the Console: %v", fake.requests)
			}

			// The data source reads the same thing, and never the write-only field.
			ds := tc.settings.dataSource()
			if _, has := ds.Schema["client_secret"]; has {
				t.Error("data source exposes the write-only client_secret")
			}
			d := readDataSource(t, ds, map[string]interface{}{}, meta)
			for k, want := range tc.wantState {
				if k == "client_secret" {
					continue
				}
				if got := d.Get(k); fmtAttr(got) != want {
					// Nested list attributes come back as structures; only compare scalars here.
					if !strings.Contains(k, ".") {
						t.Errorf("data source %s = %v, want %q", k, got, want)
					}
				}
			}
		})
	}
}

// Updating a settings resource sends the changed field and keeps the id.
func TestConsoleSettingsUpdate(t *testing.T) {
	fake, meta := newFakeConsole(t)
	r := consoleSessionSettings.resource()
	config := map[string]interface{}{"refresh_token_expiry": 3600}
	state := applyConfig(t, r, nil, config, meta)

	fake.requests = nil
	config["refresh_token_expiry"] = 7200
	config["extend_session_while_active_for_seconds"] = 600
	state = applyConfig(t, r, state, config, meta)
	puts := fake.calls("PUT", "/settings/session")
	if len(puts) != 1 || puts[0].Body["refresh_token_expiry"] != float64(7200) || puts[0].Body["extend_session_while_active_for_seconds"] != float64(600) {
		t.Errorf("update body = %v", puts)
	}
	if state.ID != "settings/session" || state.Attributes["refresh_token_expiry"] != "7200" {
		t.Errorf("state: %v", state.Attributes)
	}

	// Import with any id resolves to the fixed one.
	d := r.Data(&terraform.InstanceState{ID: "whatever"})
	if diags := r.ReadContext(context.Background(), d, meta); diags.HasError() || d.Id() != "settings/session" {
		t.Errorf("import read: %v id=%q", diags, d.Id())
	}
}

func TestConsoleObjectDataSources(t *testing.T) {
	_, meta := newFakeConsole(t)
	applyConfig(t, resourceIllumioConsoleExternalGroup(), nil, map[string]interface{}{"name": "Ops", "claim": "ops-team",
		"roles_and_scopes": []interface{}{grant("owner")}}, meta)
	applyConfig(t, resourceIllumioConsoleExternalGroup(), nil, map[string]interface{}{"name": "Dev", "claim": "dev-team"}, meta)
	sa := applyConfig(t, resourceIllumioConsoleServiceAccount(), nil, map[string]interface{}{"name": "ci",
		"roles_and_scopes": []interface{}{grant("owner")}}, meta)
	ar := applyConfig(t, resourceIllumioConsoleAccessRestriction(), nil, map[string]interface{}{"name": "office",
		"ips": []interface{}{"203.0.113.0/24"}}, meta)

	// External group by claim, by name, by id, and the misses.
	d := readDataSource(t, consoleExternalGroupKind.dataSourceOne(), map[string]interface{}{"claim": "OPS-TEAM"}, meta)
	if d.Get("name") != "Ops" || d.Get("roles_and_scopes.0.role_id") != "owner" || d.Get("created_by.#") != 0 {
		t.Errorf("group by claim: name=%v roles=%v", d.Get("name"), d.Get("roles_and_scopes"))
	}
	d = readDataSource(t, consoleExternalGroupKind.dataSourceOne(), map[string]interface{}{"name": "dev"}, meta)
	if d.Get("claim") != "dev-team" {
		t.Errorf("group by name: %v", d.Get("claim"))
	}
	d = readDataSource(t, consoleExternalGroupKind.dataSourceOne(), map[string]interface{}{"id": d.Id()}, meta)
	if d.Get("name") != "Dev" {
		t.Errorf("group by id: %v", d.Get("name"))
	}
	msg := readDataSourceErr(t, consoleExternalGroupKind.dataSourceOne(), map[string]interface{}{"claim": "qa-team"}, meta)
	if !strings.Contains(msg, "dev-team") || !strings.Contains(msg, "ops-team") {
		t.Errorf("miss should suggest existing claims: %s", msg)
	}
	msg = readDataSourceErr(t, consoleExternalGroupKind.dataSourceOne(), map[string]interface{}{"id": "eg-999"}, meta)
	if !strings.Contains(msg, "eg-999") {
		t.Errorf("miss by id: %s", msg)
	}
	many := readDataSource(t, consoleExternalGroupKind.dataSourceMany(), map[string]interface{}{}, meta)
	if many.Get("items.#") != 2 {
		t.Errorf("groups listed: %v", many.Get("items.#"))
	}

	// Service account by name carries its keys.
	d = readDataSource(t, consoleServiceAccountKind.dataSourceOne(), map[string]interface{}{"name": "CI"}, meta)
	if d.Id() != sa.ID || d.Get("api_keys.0.key_id") != "key-"+sa.ID || d.Get("api_keys.0.expires_in_seconds") != 7776000 {
		t.Errorf("service account: id=%v keys=%v", d.Id(), d.Get("api_keys"))
	}
	many = readDataSource(t, consoleServiceAccountKind.dataSourceMany(), map[string]interface{}{}, meta)
	if many.Get("items.0.name") != "ci" {
		t.Errorf("service accounts listed: %v", many.Get("items"))
	}

	// Access restriction by name.
	d = readDataSource(t, consoleAccessRestrictionKind.dataSourceOne(), map[string]interface{}{"name": "office"}, meta)
	if d.Id() != ar.ID || d.Get("ips.0") != "203.0.113.0/24" || d.Get("created_by.0.email") != "ada@example.com" {
		t.Errorf("access restriction: %v %v", d.Id(), d.Get("ips"))
	}
	many = readDataSource(t, consoleAccessRestrictionKind.dataSourceMany(), map[string]interface{}{}, meta)
	if many.Get("items.#") != 1 {
		t.Errorf("restrictions listed: %v", many.Get("items.#"))
	}
}

func TestConsoleAPIKeysDataSourcePaginates(t *testing.T) {
	_, meta := newFakeConsole(t)
	caller := applyConfig(t, resourceIllumioConsoleUser(), nil, map[string]interface{}{
		"email": "ada@example.com", "first_name": "Ada", "last_name": "Lovelace",
	}, meta)
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		applyConfig(t, resourceIllumioConsoleUserAPIKey(), nil, map[string]interface{}{"user_id": caller.ID, "name": name}, meta)
	}
	applyConfig(t, resourceIllumioConsoleServiceAccount(), nil, map[string]interface{}{"name": "ci",
		"roles_and_scopes": []interface{}{grant("owner")}}, meta)

	// Five user keys over pages of two.
	d := readDataSource(t, datasourceIllumioConsoleAPIKeys(), map[string]interface{}{"type": "user"}, meta)
	if d.Get("items.#") != 5 || d.Get("items.0.account_type") != "user" || d.Get("items.0.user_id") != caller.ID {
		t.Errorf("user keys: %v", d.Get("items"))
	}
	d = readDataSource(t, datasourceIllumioConsoleAPIKeys(), map[string]interface{}{"type": "user", "username": "ada@example.com"}, meta)
	if d.Get("items.#") != 5 {
		t.Errorf("filtered by username: %v", d.Get("items.#"))
	}
	d = readDataSource(t, datasourceIllumioConsoleAPIKeys(), map[string]interface{}{"type": "service_account"}, meta)
	if d.Get("items.#") != 1 || d.Get("items.0.service_account_id") == "" || d.Get("items.0.expires_in_seconds") != 7776000 {
		t.Errorf("service account keys: %v", d.Get("items"))
	}
	msg := readDataSourceErr(t, datasourceIllumioConsoleAPIKeys(), map[string]interface{}{"type": "user", "name": "ci"}, meta)
	if msg == "" {
		t.Error("name filter with type=user should be rejected by the Console")
	}

	// The per-user listing.
	d = readDataSource(t, datasourceIllumioConsoleUserAPIKeys(), map[string]interface{}{"user_id": caller.ID}, meta)
	if d.Get("items.#") != 5 || d.Get("items.0.auth_username") == "" || d.Get("items.0.user_id") != caller.ID {
		t.Errorf("user api keys: %v", d.Get("items"))
	}
}

func TestConsoleNewResourcesRequireConsoleHost(t *testing.T) {
	ctx := context.Background()
	resources := map[string]*schema.Resource{
		"access_restriction":      resourceIllumioConsoleAccessRestriction(),
		"service_account_api_key": resourceIllumioConsoleServiceAccountAPIKey(),
		"user_api_key":            resourceIllumioConsoleUserAPIKey(),
		"api_keys":                datasourceIllumioConsoleAPIKeys(),
		"user_api_keys":           datasourceIllumioConsoleUserAPIKeys(),
		"external_group":          consoleExternalGroupKind.dataSourceOne(),
		"service_accounts":        consoleServiceAccountKind.dataSourceMany(),
	}
	for _, s := range consoleSettingsAll {
		resources[s.name] = s.resource()
		resources[s.name+"_ds"] = s.dataSource()
	}
	for name, r := range resources {
		d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{})
		var diags interface{ HasError() bool }
		var summary string
		if r.CreateContext != nil {
			ds := r.CreateContext(ctx, d, Config{})
			diags, summary = ds, ds[0].Summary
		} else {
			ds := r.ReadContext(ctx, d, Config{})
			diags, summary = ds, ds[0].Summary
		}
		if !diags.HasError() || !strings.Contains(summary, "console_host") {
			t.Errorf("%s: expected a console_host error, got %v", name, summary)
		}
	}
}

// Every generated schema must pass the SDK's own validation.
func TestConsoleGeneratedSchemasAreValid(t *testing.T) {
	p := Provider()
	if err := p.InternalValidate(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"illumio-core_console_api_key_settings", "illumio-core_console_saml_settings",
		"illumio-core_console_access_restriction", "illumio-core_console_user_api_key"} {
		if p.ResourcesMap[name] == nil {
			t.Errorf("%s not registered", name)
		}
	}
	for _, name := range []string{"illumio-core_console_external_groups", "illumio-core_console_service_account",
		"illumio-core_console_access_restrictions", "illumio-core_console_api_keys", "illumio-core_console_password_policy"} {
		if p.DataSourcesMap[name] == nil {
			t.Errorf("data source %s not registered", name)
		}
	}
}

func jsonEqual(got, want interface{}) bool {
	g, _ := json.Marshal(got)
	w, _ := json.Marshal(want)
	return string(g) == string(w)
}

func fmtAttr(v interface{}) string {
	switch x := v.(type) {
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case int:
		return strconvItoa(x)
	case *schema.Set:
		return strconvItoa(x.Len())
	}
	return ""
}

func strconvItoa(i int) string {
	return strconv.Itoa(i)
}

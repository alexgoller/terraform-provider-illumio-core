// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/acctest"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"golang.org/x/time/rate"

	"github.com/illumio/terraform-provider-illumio-core/client"
)

// Acceptance tests for the rest of the Console API. Like the user tests they
// need ILLUMIO_CONSOLE_HOST. The tenant settings are only ever written back
// with their current values, so a run leaves the tenant as it found it; the
// SAML and OIDC resources are not written at all here, since an unconfigured
// tenant rejects its own empty URLs.

// testAccConsoleGet reads a Console path with the test credentials, for
// building configurations from the tenant's current state.
func testAccConsoleGet(t *testing.T, path string) *gabs.Container {
	t.Helper()
	c, err := client.NewConsole(os.Getenv("ILLUMIO_CONSOLE_HOST"), os.Getenv("ILLUMIO_API_KEY_USERNAME"),
		os.Getenv("ILLUMIO_API_KEY_SECRET"), 30, rate.NewLimiter(rate.Inf, 1), 0, 0, false, "", "", "")
	if err != nil {
		t.Fatalf("console client: %v", err)
	}
	_, data, err := c.Get(path, nil)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	return data
}

func TestAccIllumioConsoleAccessRestriction_CRUD(t *testing.T) {
	name := "tf-acc-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	rn := "illumio-core_console_access_restriction.test"

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheckConsole(t) },
		ProviderFactories: TestAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccConsoleAccessRestrictionConfig(name, "from Terraform", `["203.0.113.0/24", "198.51.100.7"]`, `["api_keys"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(rn, "name", name),
					resource.TestCheckResourceAttr(rn, "ips.#", "2"),
					resource.TestCheckResourceAttr(rn, "enforcement_exclusions.#", "1"),
					resource.TestCheckResourceAttrSet(rn, "created_at"),
					// The data sources see it too.
					resource.TestCheckResourceAttrPair("data.illumio-core_console_access_restriction.by_name", "id", rn, "id"),
					resource.TestCheckResourceAttr("data.illumio-core_console_access_restriction.by_name", "ips.#", "2"),
				),
			},
			{
				// Shrink the list, clear description and exclusions.
				Config: testAccConsoleAccessRestrictionConfig(name, "", `["203.0.113.0/24"]`, `[]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(rn, "ips.#", "1"),
					resource.TestCheckResourceAttr(rn, "description", ""),
					resource.TestCheckResourceAttr(rn, "enforcement_exclusions.#", "0"),
				),
			},
			{
				ResourceName:      rn,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccConsoleAccessRestrictionConfig(name, description, ips, exclusions string) string {
	return fmt.Sprintf(`
resource "illumio-core_console_access_restriction" "test" {
  name                   = %[1]q
  description            = %[2]q
  ips                    = %[3]s
  enforcement_exclusions = %[4]s
}

data "illumio-core_console_access_restriction" "by_name" {
  name       = illumio-core_console_access_restriction.test.name
  depends_on = [illumio-core_console_access_restriction.test]
}

data "illumio-core_console_access_restrictions" "all" {
  depends_on = [illumio-core_console_access_restriction.test]
}
`, name, description, ips, exclusions)
}

func TestAccIllumioConsoleServiceAccountAPIKey_CRUD(t *testing.T) {
	name := "tf-acc-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	rn := "illumio-core_console_service_account_api_key.rotation"

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheckConsole(t) },
		ProviderFactories: TestAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccConsoleServiceAccountAPIKeyConfig(name),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(rn, "key_id"),
					resource.TestCheckResourceAttrSet(rn, "secret"),
					resource.TestCheckResourceAttr(rn, "state", "active"),
					resource.TestCheckResourceAttr(rn, "expires_in_seconds", "3600"),
					resource.TestCheckResourceAttrPair(rn, "service_account_id", "illumio-core_console_service_account.test", "id"),
					// The account's data source lists both keys.
					resource.TestCheckResourceAttr("data.illumio-core_console_service_account.test", "api_keys.#", "2"),
					resource.TestCheckResourceAttrPair("data.illumio-core_console_service_account.test", "id", "illumio-core_console_service_account.test", "id"),
				),
			},
			{
				ResourceName:            rn,
				ImportState:             true,
				ImportStateIdFunc:       testAccConsoleTwoPartImportID(rn, "service_account_id"),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"secret"},
			},
		},
	})
}

// testAccConsoleTwoPartImportID builds the parent/child import id of a key.
func testAccConsoleTwoPartImportID(resourceName, parentAttr string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("%s not in state", resourceName)
		}
		return rs.Primary.Attributes[parentAttr] + "/" + rs.Primary.ID, nil
	}
}

func testAccConsoleServiceAccountAPIKeyConfig(name string) string {
	return fmt.Sprintf(`
data "illumio-core_console_roles" "all" {}

locals {
  unscoped_role = [for r in data.illumio-core_console_roles.all.items : r.id if r.scope != "required"][0]
}

resource "illumio-core_console_service_account" "test" {
  name               = %[1]q
  expires_in_seconds = 3600

  roles_and_scopes {
    role_id = local.unscoped_role
  }
}

resource "illumio-core_console_service_account_api_key" "rotation" {
  service_account_id = illumio-core_console_service_account.test.id
  expires_in_seconds = 3600
}

data "illumio-core_console_service_account" "test" {
  name       = illumio-core_console_service_account.test.name
  depends_on = [illumio-core_console_service_account_api_key.rotation]
}

data "illumio-core_console_service_accounts" "all" {
  depends_on = [illumio-core_console_service_account.test]
}
`, name)
}

// The provider authenticates with a user's key, so that user's id is found
// through the org-wide key listing and a key is managed for them.
func TestAccIllumioConsoleUserAPIKey_CRUD(t *testing.T) {
	name := "tf-acc-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)
	rn := "illumio-core_console_user_api_key.test"
	username := os.Getenv("ILLUMIO_API_KEY_USERNAME")

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheckConsole(t)
			keys := testAccConsoleGet(t, "/api_keys?type=user&max_results=1000")
			found := false
			for _, k := range keys.S("api_keys").Children() {
				if gabsString(k, "auth_username") == username {
					found = true
				}
			}
			if !found {
				t.Skip("skipping: the test credentials are not a user API key, so no user key can be managed")
			}
		},
		ProviderFactories: TestAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccConsoleUserAPIKeyConfig(username, name, "created by the acceptance test"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(rn, "name", name),
					resource.TestCheckResourceAttrSet(rn, "secret"),
					resource.TestCheckResourceAttrSet(rn, "auth_username"),
					resource.TestCheckResourceAttrSet(rn, "user_id"),
					resource.TestCheckResourceAttrPair(rn, "user_id", "data.illumio-core_console_user_api_keys.mine", "user_id"),
				),
			},
			{
				Config: testAccConsoleUserAPIKeyConfig(username, name+"-renamed", ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(rn, "name", name+"-renamed"),
					resource.TestCheckResourceAttr(rn, "description", ""),
				),
			},
			{
				ResourceName:            rn,
				ImportState:             true,
				ImportStateIdFunc:       testAccConsoleTwoPartImportID(rn, "user_id"),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"secret"},
			},
		},
	})
}

func testAccConsoleUserAPIKeyConfig(username, name, description string) string {
	return fmt.Sprintf(`
data "illumio-core_console_api_keys" "users" {
  type = "user"
}

locals {
  my_user_id = [for k in data.illumio-core_console_api_keys.users.items : k.user_id if k.auth_username == %[1]q][0]
}

resource "illumio-core_console_user_api_key" "test" {
  user_id     = local.my_user_id
  name        = %[2]q
  description = %[3]q
}

data "illumio-core_console_user_api_keys" "mine" {
  user_id    = local.my_user_id
  depends_on = [illumio-core_console_user_api_key.test]
}
`, username, name, description)
}

func TestAccIllumioConsoleExternalGroupDataSources(t *testing.T) {
	claim := "tf-acc-" + acctest.RandStringFromCharSet(8, acctest.CharSetAlphaNum)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheckConsole(t) },
		ProviderFactories: TestAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "illumio-core_console_external_group" "test" {
  name  = %[1]q
  claim = %[1]q
}

data "illumio-core_console_external_group" "by_claim" {
  claim      = %[1]q
  depends_on = [illumio-core_console_external_group.test]
}

data "illumio-core_console_external_groups" "all" {
  depends_on = [illumio-core_console_external_group.test]
}
`, claim),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair("data.illumio-core_console_external_group.by_claim", "id", "illumio-core_console_external_group.test", "id"),
					resource.TestCheckResourceAttr("data.illumio-core_console_external_group.by_claim", "name", claim),
					resource.TestCheckResourceAttrSet("data.illumio-core_console_external_groups.all", "items.#"),
				),
			},
		},
	})
}

// Every settings data source reads, and reports the fields the tenant has.
func TestAccIllumioConsoleSettingsDataSources(t *testing.T) {
	var config strings.Builder
	for _, s := range consoleSettingsAll {
		fmt.Fprintf(&config, "data %q \"test\" {}\n", s.resourceName())
	}
	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheckConsole(t) },
		ProviderFactories: TestAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config.String(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.illumio-core_console_api_key_settings.test", "max_expiration_in_seconds"),
					resource.TestCheckResourceAttrSet("data.illumio-core_console_trusted_proxy_ips.test", "max_trusted_proxy_ips_per_tenant"),
					resource.TestCheckResourceAttrSet("data.illumio-core_console_password_policy.test", "min_length"),
					resource.TestCheckResourceAttrSet("data.illumio-core_console_password_policy.test", "limits.0.min_length.0.max"),
					resource.TestCheckResourceAttrSet("data.illumio-core_console_saml_settings.test", "assertion_consumer_url"),
					resource.TestCheckResourceAttrSet("data.illumio-core_console_oidc_settings.test", "flow"),
					resource.TestCheckResourceAttrSet("data.illumio-core_console_passkey_settings.test", "allowed_transports.#"),
					resource.TestCheckResourceAttrSet("data.illumio-core_console_authentication_settings.test", "passwords"),
					resource.TestCheckResourceAttrSet("data.illumio-core_console_session_settings.test", "max_refresh_token_expiry"),
				),
			},
		},
	})
}

// The writable settings are applied with the values the tenant already has:
// this proves the PUT bodies are accepted and that a re-plan is empty, without
// changing anything on the tenant.
func TestAccIllumioConsoleSettingsResources_Idempotent(t *testing.T) {
	// The configuration is built from the tenant before resource.Test gets to
	// skip, so the acceptance guard is checked here first.
	if os.Getenv("TF_ACC") == "" {
		t.Skip("skipping: TF_ACC is not set")
	}
	testAccPreCheckConsole(t)

	apiKeys := testAccConsoleGet(t, "/settings/api_keys")
	session := testAccConsoleGet(t, "/settings/session")
	proxies := testAccConsoleGet(t, "/settings/trusted_proxy_ips")
	passkey := testAccConsoleGet(t, "/settings/authentication/passkey")
	methods := testAccConsoleGet(t, "/settings/authentication")

	quote := func(items []string) string {
		quoted := []string{}
		for _, s := range items {
			quoted = append(quoted, fmt.Sprintf("%q", s))
		}
		return "[" + strings.Join(quoted, ", ") + "]"
	}

	config := fmt.Sprintf(`
resource "illumio-core_console_api_key_settings" "test" {
  max_expiration_in_seconds    = %d
  expired_retention_in_seconds = %d
}

resource "illumio-core_console_session_settings" "test" {
  refresh_token_expiry                    = %d
  inactivity_warning_after_seconds        = %d
  extend_session_while_active_for_seconds = %d
}

resource "illumio-core_console_trusted_proxy_ips" "test" {
  trusted_proxy_ips = %s
}

resource "illumio-core_console_passkey_settings" "test" {
  require_user_verification = %t
  resident_key_requirement  = %q
  allowed_transports        = %s
  authenticator_attachment  = %q
}

resource "illumio-core_console_authentication_settings" "test" {
  passwords = %t
  passkeys  = %t
}
`,
		gabsInt(apiKeys, "max_expiration_in_seconds"), gabsInt(apiKeys, "expired_retention_in_seconds"),
		gabsInt(session, "refresh_token_expiry"), gabsInt(session, "inactivity_warning_after_seconds"),
		gabsInt(session, "extend_session_while_active_for_seconds"),
		quote(gabsStrings(proxies, "trusted_proxy_ips")),
		gabsBool(passkey, "require_user_verification"), gabsString(passkey, "resident_key_requirement"),
		quote(gabsStrings(passkey, "allowed_transports")), gabsString(passkey, "authenticator_attachment"),
		gabsBool(methods, "passwords"), gabsBool(methods, "passkeys"),
	)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheckConsole(t) },
		ProviderFactories: TestAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("illumio-core_console_api_key_settings.test", "id", "settings/api_keys"),
					resource.TestCheckResourceAttr("illumio-core_console_session_settings.test", "id", "settings/session"),
					resource.TestCheckResourceAttrSet("illumio-core_console_session_settings.test", "max_access_token_expiry"),
					resource.TestCheckResourceAttrSet("illumio-core_console_trusted_proxy_ips.test", "max_trusted_proxy_ips_per_tenant"),
					resource.TestCheckResourceAttrSet("illumio-core_console_passkey_settings.test", "enabled"),
					resource.TestCheckResourceAttrSet("illumio-core_console_authentication_settings.test", "saml"),
				),
			},
			{
				// Re-applying the same configuration must plan nothing.
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
			{
				ResourceName:      "illumio-core_console_session_settings.test",
				ImportState:       true,
				ImportStateId:     "anything",
				ImportStateVerify: true,
			},
		},
	})
}

// The password policy, written back field by field with the tenant's current
// values. Each field is its own step so that a field the tenant refuses is
// named by the failing step. On one tenant the Console answered
// "Invalid request: max_age_days" to its own current value, so this test is
// opt-in: set ILLUMIO_CONSOLE_WRITE_PASSWORD_POLICY=1 to run it.
func TestAccIllumioConsolePasswordPolicy_Idempotent(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("skipping: TF_ACC is not set")
	}
	testAccPreCheckConsole(t)
	if os.Getenv("ILLUMIO_CONSOLE_WRITE_PASSWORD_POLICY") == "" {
		t.Skip("skipping: ILLUMIO_CONSOLE_WRITE_PASSWORD_POLICY is not set")
	}
	current := testAccConsoleGet(t, "/settings/authentication/password")

	steps := []resource.TestStep{}
	for _, field := range []string{"min_length", "history_count", "mfa_required", "exclude_username", "max_age_days"} {
		var value string
		switch current.S(field).Data().(type) {
		case bool:
			value = fmt.Sprintf("%t", gabsBool(current, field))
		default:
			value = fmt.Sprintf("%d", gabsInt(current, field))
		}
		config := fmt.Sprintf(`
resource "illumio-core_console_password_policy" "test" {
  %s = %s
}
`, field, value)
		steps = append(steps, resource.TestStep{
			Config: config,
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("illumio-core_console_password_policy.test", field, value),
				resource.TestCheckResourceAttrSet("illumio-core_console_password_policy.test", "limits.0.min_length.0.max"),
			),
		})
	}

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheckConsole(t) },
		ProviderFactories: TestAccProviderFactories,
		Steps:             steps,
	})
}

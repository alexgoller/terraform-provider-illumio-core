// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/acctest"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

// PCE access management on a live PCE. A SaaS tenant manages identities in
// the Console, so these may be refused there; the identity provider settings
// answer 404 on SaaS and are opt-in.

func TestAccIllumioPCERBAC_CRUD(t *testing.T) {
	suffix := acctest.RandStringFromCharSet(6, acctest.CharSetAlpha)
	config := func(displayName string, ips string) string {
		return fmt.Sprintf(`
data "illumio-core_roles" "all" {}

resource "illumio-core_access_restriction" "test" {
  name = "tf-acc-%[1]s"
  ips  = %[3]s
}

resource "illumio-core_auth_security_principal" "test" {
  type                    = "group"
  name                    = "tf-acc-%[1]s"
  display_name            = %[2]q
  access_restriction_href = illumio-core_access_restriction.test.href
}

resource "illumio-core_permission" "test" {
  role_href                    = data.illumio-core_roles.all.hrefs["ruleset_viewer"]
  auth_security_principal_href = illumio-core_auth_security_principal.test.href
}

resource "illumio-core_service_account" "test" {
  name = "tf-acc-%[1]s"

  permissions {
    role_href = data.illumio-core_roles.all.hrefs["read_only"]
  }
}

resource "illumio-core_service_account_api_key" "rotation" {
  service_account_href = illumio-core_service_account.test.href
  expires_in_seconds   = 3600
}

resource "illumio-core_security_principal" "test" {
  sid  = "S-1-5-21-%[4]d-%[4]d-%[4]d-1001"
  name = "tf-acc-%[1]s"
}

data "illumio-core_permissions" "of_test" {
  auth_security_principal = illumio-core_auth_security_principal.test.href
  depends_on              = [illumio-core_permission.test]
}

data "illumio-core_users" "all" {}
data "illumio-core_auth_security_principals" "all" {}
data "illumio-core_service_accounts" "all" {}
data "illumio-core_access_restrictions" "all" {}
data "illumio-core_security_principals" "all" {}
`, suffix, displayName, ips, acctest.RandIntRange(100000000, 999999999))
	}
	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: TestAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config("TF acceptance", `["203.0.113.0/24"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("illumio-core_access_restriction.test", "href"),
					resource.TestCheckResourceAttr("illumio-core_auth_security_principal.test", "display_name", "TF acceptance"),
					resource.TestCheckResourceAttrPair("illumio-core_auth_security_principal.test", "access_restriction_href", "illumio-core_access_restriction.test", "href"),
					resource.TestCheckResourceAttrSet("illumio-core_permission.test", "href"),
					resource.TestCheckResourceAttr("data.illumio-core_permissions.of_test", "items.#", "1"),
					resource.TestCheckResourceAttrSet("illumio-core_service_account.test", "secret"),
					resource.TestCheckResourceAttrSet("illumio-core_service_account_api_key.rotation", "secret"),
					resource.TestCheckResourceAttrSet("illumio-core_security_principal.test", "href"),
					resource.TestCheckResourceAttrSet("data.illumio-core_users.all", "items.#"),
					resource.TestCheckResourceAttrSet("data.illumio-core_roles.all", "hrefs.owner"),
				),
			},
			{
				Config: config("TF acceptance renamed", `["203.0.113.0/24", "198.51.100.7"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("illumio-core_auth_security_principal.test", "display_name", "TF acceptance renamed"),
					resource.TestCheckResourceAttr("illumio-core_access_restriction.test", "ips.#", "2"),
				),
			},
			{ResourceName: "illumio-core_auth_security_principal.test", ImportState: true, ImportStateVerify: true},
			{ResourceName: "illumio-core_permission.test", ImportState: true, ImportStateVerify: true},
			{ResourceName: "illumio-core_access_restriction.test", ImportState: true, ImportStateVerify: true},
			{ResourceName: "illumio-core_security_principal.test", ImportState: true, ImportStateVerify: true},
			{ResourceName: "illumio-core_service_account.test", ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"secret", "api_key_expires_in_seconds"}},
		},
	})
}

// The PCE's own identity provider settings: 404 on SaaS tenants, so opt in
// with ILLUMIO_PCE_AUTH_SETTINGS=1 on an on-prem PCE. Values are written back
// as they are.
func TestAccIllumioPCEAuthSettings_Idempotent(t *testing.T) {
	if os.Getenv("TF_ACC") == "" || os.Getenv("ILLUMIO_PCE_AUTH_SETTINGS") == "" {
		t.Skip("skipping: TF_ACC or ILLUMIO_PCE_AUTH_SETTINGS is not set")
	}
	testAccPreCheck(t)
	auth := testAccPCEGet(t, "/orgs/%d/authentication_settings")
	pw := testAccPCEGet(t, "/orgs/%d/authentication_settings/password_policy")
	config := fmt.Sprintf(`
resource "illumio-core_authentication_settings" "test" {
  authentication_type = %q
}

resource "illumio-core_password_policy" "test" {
  min_length    = %d
  history_count = %d
}

data "illumio-core_saml_configs" "all" {}
data "illumio-core_ldap_configs" "all" {}
`, gabsString(auth, "authentication_type"), gabsInt(pw, "min_length"), gabsInt(pw, "history_count"))
	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: TestAccProviderFactories,
		Steps: []resource.TestStep{
			{Config: config, Check: resource.TestCheckResourceAttrSet("illumio-core_password_policy.test", "session_timeout_minutes")},
			{Config: config, PlanOnly: true},
		},
	})
}

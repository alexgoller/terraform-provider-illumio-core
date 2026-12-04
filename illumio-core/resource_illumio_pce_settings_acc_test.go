// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"golang.org/x/time/rate"

	"github.com/illumio/terraform-provider-illumio-core/client"
)

// Acceptance tests for the PCE settings singletons, report templates, optional
// features and the default VEN release. Every write sends the PCE's current
// value back, so a run leaves the PCE as it found it and only proves the
// request shapes and that a re-plan is empty.

func testAccPCEGet(t *testing.T, path string) *gabs.Container {
	t.Helper()
	c, err := client.NewV2(os.Getenv("ILLUMIO_PCE_HOST"), testAccOrgID(), os.Getenv("ILLUMIO_API_KEY_USERNAME"),
		os.Getenv("ILLUMIO_API_KEY_SECRET"), 30, rate.NewLimiter(rate.Inf, 1), 0, 0, false, "", "", "")
	if err != nil {
		t.Fatalf("pce client: %v", err)
	}
	_, data, err := c.Get(fmt.Sprintf(path, testAccOrgID()), nil)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	return data
}

func testAccOrgID() int {
	org := 1
	fmt.Sscanf(os.Getenv("ILLUMIO_PCE_ORG_ID"), "%d", &org)
	return org
}

func quoteList(items []string) string {
	quoted := []string{}
	for _, s := range items {
		quoted = append(quoted, fmt.Sprintf("%q", s))
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

func TestAccIllumioPCESettings_Idempotent(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("skipping: TF_ACC is not set")
	}
	testAccPreCheck(t)

	proxies := testAccPCEGet(t, "/orgs/%d/settings/trusted_proxy_ips")
	features := testAccPCEGet(t, "/orgs/%d/optional_features")
	releases := testAccPCEGet(t, "/orgs/%d/software/ven/releases")

	proxyBlocks := ""
	for _, p := range proxies.S("trusted_proxy_ips").Children() {
		proxyBlocks += fmt.Sprintf("\n  trusted_proxy_ips {\n    ip = %q\n", gabsString(p, "ip"))
		if fqdn := gabsString(p, "pce_fqdn"); fqdn != "" {
			proxyBlocks += fmt.Sprintf("    pce_fqdn = %q\n", fqdn)
		}
		proxyBlocks += "  }\n"
	}

	// A switchable feature and the current default release are written back
	// as they are.
	var feature *gabs.Container
	for _, f := range features.Children() {
		if gabsString(f, "name") == "ransomware_readiness_dashboard" {
			feature = f
		}
	}
	if feature == nil {
		feature = features.Children()[0]
	}
	var defaultRelease *gabs.Container
	for _, r := range releases.Children() {
		if gabsBool(r, "default") {
			defaultRelease = r
		}
	}
	if defaultRelease == nil {
		t.Skip("skipping: the PCE has no default VEN release to write back")
	}

	config := fmt.Sprintf(`
resource "illumio-core_trusted_proxy_ips" "test" {%s}

resource "illumio-core_optional_feature" "test" {
  name    = %q
  enabled = %t
}

resource "illumio-core_default_ven_release" "test" {
  release   = %q
  ven_types = %s
}

data "illumio-core_report_templates" "all" {}
data "illumio-core_optional_features" "all" {}
data "illumio-core_ven_releases" "all" {}
data "illumio-core_essential_service_rules" "draft" {}
data "illumio-core_pce_settings" "current" {}
data "illumio-core_report_settings" "current" {}
data "illumio-core_trusted_proxy_ips" "current" {}
data "illumio-core_virtual_servers" "draft" {}
`,
		proxyBlocks,
		gabsString(feature, "name"), gabsBool(feature, "enabled"),
		gabsString(defaultRelease, "release"), quoteList(gabsStrings(defaultRelease, "default_release_ven_types")),
	)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: TestAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("illumio-core_trusted_proxy_ips.test", "max_trusted_proxy_ips_per_region"),
					resource.TestCheckResourceAttr("illumio-core_optional_feature.test", "name", gabsString(feature, "name")),
					resource.TestCheckResourceAttrSet("illumio-core_default_ven_release.test", "href"),
					resource.TestCheckResourceAttrSet("data.illumio-core_report_templates.all", "items.#"),
					resource.TestCheckResourceAttrSet("data.illumio-core_optional_features.all", "items.#"),
					resource.TestCheckResourceAttrSet("data.illumio-core_ven_releases.all", "items.#"),
					resource.TestCheckResourceAttrSet("data.illumio-core_essential_service_rules.draft", "rules.#"),
					resource.TestCheckResourceAttrSet("data.illumio-core_pce_settings.current", "max_api_key_expiration_in_seconds"),
					resource.TestCheckResourceAttrSet("data.illumio-core_virtual_servers.draft", "items.#"),
				),
			},
			{
				Config:   config,
				PlanOnly: true,
			},
			{
				ResourceName:      "illumio-core_optional_feature.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// Virtual servers need a discovered virtual server, which only a Network
// Enforcement Node produces, so this test is skipped unless
// ILLUMIO_DISCOVERED_VIRTUAL_SERVER_HREF names one.
func TestAccIllumioVirtualServer_CRUD(t *testing.T) {
	dvs := os.Getenv("ILLUMIO_DISCOVERED_VIRTUAL_SERVER_HREF")
	if dvs == "" {
		t.Skip("skipping: ILLUMIO_DISCOVERED_VIRTUAL_SERVER_HREF is not set")
	}
	rn := "illumio-core_virtual_server.test"
	config := func(mode, description string) string {
		return fmt.Sprintf(`
data "illumio-core_service" "all" {
  name = "All Services"
}

resource "illumio-core_virtual_server" "test" {
  name                           = "tf-acc-virtual-server"
  description                    = %q
  mode                           = %q
  discovered_virtual_server_href = %q
  service_href                   = data.illumio-core_service.all.href
}

data "illumio-core_virtual_server" "by_name" {
  name       = illumio-core_virtual_server.test.name
  depends_on = [illumio-core_virtual_server.test]
}
`, description, mode, dvs)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: TestAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config("unmanaged", "created by the acceptance test"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(rn, "mode", "unmanaged"),
					resource.TestCheckResourceAttrSet(rn, "href"),
					resource.TestCheckResourceAttrPair("data.illumio-core_virtual_server.by_name", "href", rn, "href"),
				),
			},
			{
				Config: config("enforced", ""),
				Check:  resource.TestCheckResourceAttr(rn, "mode", "enforced"),
			},
			{
				ResourceName:            rn,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"pending_deletion"},
			},
		},
	})
}

// The organization settings written back one field at a time, one test per
// field, so that every field is tried. Opt in with
// ILLUMIO_PCE_SETTINGS_PER_FIELD=1. On the SaaS demo PCE (26.40) every one of
// them answered 500, the current value included.
func TestAccIllumioPCESettings_PerField(t *testing.T) {
	if os.Getenv("TF_ACC") == "" || os.Getenv("ILLUMIO_PCE_SETTINGS_PER_FIELD") == "" {
		t.Skip("skipping: TF_ACC or ILLUMIO_PCE_SETTINGS_PER_FIELD is not set")
	}
	testAccPreCheck(t)
	current := testAccPCEGet(t, "/orgs/%d/settings")

	for _, field := range []string{"max_api_key_expiration_in_seconds", "expired_api_keys_retention_in_seconds",
		"advanced_ruleset_display", "ven_maintenance_token_required", "automatic_label_application_on_ven_activation",
		"rule_based_label_maker_schedule_enabled", "num_assets_requiring_ransomware_protection"} {
		var value string
		switch current.S(field).Data().(type) {
		case bool:
			value = fmt.Sprintf("%t", gabsBool(current, field))
		default:
			value = fmt.Sprintf("%d", gabsInt(current, field))
		}
		// One test per field, so every field is tried even when one fails.
		t.Run(field, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:          func() { testAccPreCheck(t) },
				ProviderFactories: TestAccProviderFactories,
				Steps: []resource.TestStep{{
					Config: fmt.Sprintf("resource \"illumio-core_pce_settings\" \"test\" {\n  %s = %s\n}\n", field, value),
					Check:  resource.TestCheckResourceAttr("illumio-core_pce_settings.test", field, value),
				}},
			})
		})
	}
}

// Organization settings, report settings and report templates written back
// with their current values. On the SaaS demo PCE (26.40) every PUT to
// /orgs/{org}/settings answered 500 and the report endpoints 403, whatever
// the body, so this test is opt-in: set ILLUMIO_PCE_SETTINGS_WRITE=1 on a PCE
// where an org owner may change them.
func TestAccIllumioPCEOrgAndReportSettings_Idempotent(t *testing.T) {
	if os.Getenv("TF_ACC") == "" || os.Getenv("ILLUMIO_PCE_SETTINGS_WRITE") == "" {
		t.Skip("skipping: TF_ACC or ILLUMIO_PCE_SETTINGS_WRITE is not set")
	}
	testAccPreCheck(t)
	settings := testAccPCEGet(t, "/orgs/%d/settings")
	reports := testAccPCEGet(t, "/orgs/%d/settings/reports")
	templates := testAccPCEGet(t, "/orgs/%d/report_templates")
	tpl := templates.Children()[0]
	tplType := gabsString(tpl, "href")[strings.LastIndex(gabsString(tpl, "href"), "/")+1:]

	config := fmt.Sprintf(`
resource "illumio-core_pce_settings" "test" {
  max_api_key_expiration_in_seconds     = %d
  expired_api_keys_retention_in_seconds = %d
  advanced_ruleset_display              = %t
  ven_maintenance_token_required        = %t
}

resource "illumio-core_report_settings" "test" {
  report_retention_days = %d
  max_queued_reports    = %d
}

resource "illumio-core_report_template" "test" {
  template_type = %q
  enabled       = %t
}
`,
		gabsInt(settings, "max_api_key_expiration_in_seconds"), gabsInt(settings, "expired_api_keys_retention_in_seconds"),
		gabsBool(settings, "advanced_ruleset_display"), gabsBool(settings, "ven_maintenance_token_required"),
		gabsInt(reports, "report_retention_days"), gabsInt(reports, "max_queued_reports"),
		tplType, gabsBool(tpl, "enabled"))

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: TestAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("illumio-core_pce_settings.test", "max_explorer_query_timespan_days"),
					resource.TestCheckResourceAttrSet("illumio-core_report_settings.test", "href"),
					resource.TestCheckResourceAttrSet("illumio-core_report_template.test", "name"),
				),
			},
			{Config: config, PlanOnly: true},
			{
				ResourceName:      "illumio-core_report_template.test",
				ImportState:       true,
				ImportStateId:     tplType,
				ImportStateVerify: true,
			},
		},
	})
}

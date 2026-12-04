// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/acctest"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

// Label mapping rules, the two schedules and the read-only data sources on a
// live PCE. Everything created here is removed again; the rules are never run.

func TestAccIllumioLabelMappingRule_CRUD(t *testing.T) {
	suffix := acctest.RandStringFromCharSet(6, acctest.CharSetAlpha)
	rn := "illumio-core_label_mapping_rule.test"
	config := func(enabled bool, overwrite bool, position string) string {
		return fmt.Sprintf(`
resource "illumio-core_label_mapping_rule" "test" {
  expression = jsonencode({
    logical_operator = "and"
    child_expressions = [
      { property = "hostname", operator = "starts_with", values = ["tfacc-%[1]s"] },
      { property = "os", operator = "contains", values = ["Linux"] },
    ]
  })

  label_assignments {
    key   = "role"
    value = "tf-acc-%[1]s"
  }

  enabled   = %[2]t
  overwrite = %[3]t
  %[4]s
}

data "illumio-core_label_mapping_rules" "all" {
  depends_on = [illumio-core_label_mapping_rule.test]
}
`, suffix, enabled, overwrite, position)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: TestAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config(true, false, ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(rn, "href"),
					resource.TestCheckResourceAttr(rn, "enabled", "true"),
					resource.TestCheckResourceAttr(rn, "label_assignments.#", "1"),
					resource.TestCheckResourceAttrSet(rn, "position"),
					resource.TestCheckResourceAttrSet("data.illumio-core_label_mapping_rules.all", "items.#"),
				),
			},
			{
				Config: config(false, true, "position = 0"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(rn, "enabled", "false"),
					resource.TestCheckResourceAttr(rn, "overwrite", "true"),
					resource.TestCheckResourceAttr(rn, "position", "0"),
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

func TestAccIllumioSchedules_CRUD(t *testing.T) {
	suffix := acctest.RandStringFromCharSet(6, acctest.CharSetAlpha)
	config := func(frequency string, hours int) string {
		return fmt.Sprintf(`
data "illumio-core_report_templates" "all" {}

locals {
  summary_template = one([for t in data.illumio-core_report_templates.all.items : t.href if t.template_type == "executive_summary_report"])
}

resource "illumio-core_report_schedule" "test" {
  name                        = "tf-acc-%[1]s"
  report_template_href        = local.summary_template
  report_generation_frequency = %[2]q
  report_parameters           = jsonencode({ report_time_range = { last_num_days = 7 } })
  send_by_email               = false
}

resource "illumio-core_label" "test" {
  key   = "env"
  value = "tf-acc-%[1]s"
}

resource "illumio-core_inactive_ven_cleanup_schedule" "test" {
  name                          = "tf-acc-%[1]s"
  inactivity_threshold_in_hours = %[3]d
  labels {
    href = illumio-core_label.test.href
  }
}

data "illumio-core_report_schedules" "all" {
  depends_on = [illumio-core_report_schedule.test]
}

data "illumio-core_inactive_ven_cleanup_schedules" "all" {
  depends_on = [illumio-core_inactive_ven_cleanup_schedule.test]
}
`, suffix, frequency, hours)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: TestAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config("weekly", 72),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("illumio-core_report_schedule.test", "href"),
					resource.TestCheckResourceAttr("illumio-core_report_schedule.test", "report_template_name", "Executive Summary Report"),
					resource.TestCheckResourceAttrSet("illumio-core_inactive_ven_cleanup_schedule.test", "uuid"),
					resource.TestCheckResourceAttr("illumio-core_inactive_ven_cleanup_schedule.test", "enabled", "true"),
					resource.TestCheckResourceAttrSet("data.illumio-core_report_schedules.all", "items.#"),
					resource.TestCheckResourceAttrSet("data.illumio-core_inactive_ven_cleanup_schedules.all", "items.#"),
				),
			},
			{
				Config: config("monthly", 48),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("illumio-core_report_schedule.test", "report_generation_frequency", "monthly"),
					resource.TestCheckResourceAttr("illumio-core_inactive_ven_cleanup_schedule.test", "inactivity_threshold_in_hours", "48"),
				),
			},
			{
				ResourceName:      "illumio-core_report_schedule.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "illumio-core_inactive_ven_cleanup_schedule.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// The read-only data sources: version, Kubernetes workloads, a rule search
// and a policy check between the first two workloads of the org.
func TestAccIllumioReadOnlyDataSources(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: TestAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
data "illumio-core_product_version" "pce" {}

data "illumio-core_kubernetes_workloads" "all" {}

data "illumio-core_rule_search" "enabled" {
  enabled    = true
  rule_types = ["sec_rules"]
}

data "illumio-core_workloads" "two" {
  max_results = 2
}

data "illumio-core_policy_check" "between" {
  src_workload = data.illumio-core_workloads.two.items[0].href
  dst_workload = data.illumio-core_workloads.two.items[1].href
  port         = 443
  protocol     = 6
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.illumio-core_product_version.pce", "version"),
					resource.TestCheckResourceAttrSet("data.illumio-core_product_version.pce", "build"),
					resource.TestCheckResourceAttrSet("data.illumio-core_kubernetes_workloads.all", "items.#"),
					resource.TestCheckResourceAttrSet("data.illumio-core_rule_search.enabled", "sec_rules.#"),
					resource.TestCheckResourceAttrSet("data.illumio-core_policy_check.between", "sec_rules.#"),
				),
			},
		},
	})
}

// Core service types need the core_services feature, which the demo PCE
// reports as disabled, so the test is opt-in.
func TestAccIllumioCoreServiceType(t *testing.T) {
	if os.Getenv("ILLUMIO_CORE_SERVICES_ENABLED") == "" {
		t.Skip("skipping: ILLUMIO_CORE_SERVICES_ENABLED is not set")
	}
	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: TestAccProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
data "illumio-core_core_service_types" "all" {}

resource "illumio-core_core_service_type" "first" {
  name     = data.illumio-core_core_service_types.all.items[0].name
  priority = data.illumio-core_core_service_types.all.items[0].priority
}
`,
				Check: resource.TestCheckResourceAttrSet("illumio-core_core_service_type.first", "href"),
			},
		},
	})
}

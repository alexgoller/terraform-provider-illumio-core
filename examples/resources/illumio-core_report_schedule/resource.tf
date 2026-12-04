data "illumio-core_report_templates" "all" {}

locals {
  templates = { for t in data.illumio-core_report_templates.all.items : t.template_type => t.href }
}

# A weekly executive summary over the last seven days, mailed out.
resource "illumio-core_report_schedule" "weekly_summary" {
  name                        = "Weekly executive summary"
  report_template_href        = local.templates["executive_summary_report"]
  report_generation_frequency = "weekly"
  send_by_email               = true

  report_parameters = jsonencode({
    report_time_range = { last_num_days = 7 }
  })
}

# A monthly rule hit count for two rule sets, as JSON.
resource "illumio-core_report_schedule" "rule_hits" {
  name                        = "Monthly rule hits"
  report_template_href        = local.templates["rule_hit_count_report"]
  report_generation_frequency = "monthly"
  report_format               = "json"

  report_parameters = jsonencode({
    report_time_range = { last_num_days = 30 }
    rule_sets         = [{ href = "/orgs/1/sec_policy/active/rule_sets/5" }]
  })
}

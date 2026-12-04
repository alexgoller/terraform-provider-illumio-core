# Turn the rule hit count report on and keep the executive summary off.
resource "illumio-core_report_template" "rule_hits" {
  template_type = "rule_hit_count_report"
  enabled       = true
}

resource "illumio-core_report_template" "executive_summary" {
  template_type = "executive_summary_report"
  enabled       = false
}

# The template types the PCE knows.
data "illumio-core_report_templates" "all" {}

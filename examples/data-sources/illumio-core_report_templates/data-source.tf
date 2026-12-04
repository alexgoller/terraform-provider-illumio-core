data "illumio-core_report_templates" "all" {}

output "enabled_report_types" {
  value = [for t in data.illumio-core_report_templates.all.items : t.template_type if t.enabled]
}

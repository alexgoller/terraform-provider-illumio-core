data "illumio-core_report_settings" "current" {}

output "report_retention_days" {
  value = data.illumio-core_report_settings.current.report_retention_days
}

data "illumio-core_report_schedules" "all" {}

output "mailed_reports" {
  value = [for s in data.illumio-core_report_schedules.all.items : s.name if s.send_by_email]
}

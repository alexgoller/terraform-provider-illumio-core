resource "illumio-core_report_settings" "org" {
  report_retention_days = 7
  max_queued_reports    = 10
}

data "illumio-core_inactive_ven_cleanup_schedules" "all" {}

output "cleanup_thresholds" {
  value = { for s in data.illumio-core_inactive_ven_cleanup_schedules.all.items : s.name => s.inactivity_threshold_in_hours }
}

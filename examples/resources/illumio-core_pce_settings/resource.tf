# Only the fields written here change; everything else keeps its value.
resource "illumio-core_pce_settings" "org" {
  max_api_key_expiration_in_seconds     = 90 * 24 * 3600
  expired_api_keys_retention_in_seconds = 30 * 24 * 3600
  ven_maintenance_token_required        = true

  rule_based_label_maker_schedule_enabled = true
  rule_based_label_maker_schedule {
    schedule_time = "02:00"
    frequency     = "weekly"
    day_of_week   = ["monday", "thursday"]
  }
}

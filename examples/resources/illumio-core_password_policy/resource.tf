# Only the fields written here change.
resource "illumio-core_password_policy" "pce" {
  min_length              = 14
  require_type_symbol     = true
  history_count           = 10
  expire_time_days        = 90
  session_timeout_minutes = 30
}

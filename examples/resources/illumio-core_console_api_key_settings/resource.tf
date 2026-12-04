# Service account keys live at most a year; expired keys are kept for 30 days.
resource "illumio-core_console_api_key_settings" "tenant" {
  max_expiration_in_seconds    = 365 * 24 * 3600
  expired_retention_in_seconds = 30 * 24 * 3600
}

resource "illumio-core_console_session_settings" "tenant" {
  # Required; between access_token_expiry and max_refresh_token_expiry.
  refresh_token_expiry                    = 8 * 3600
  inactivity_warning_after_seconds        = 15 * 60
  extend_session_while_active_for_seconds = 8 * 3600
}

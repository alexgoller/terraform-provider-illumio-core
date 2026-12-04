data "illumio-core_console_session_settings" "tenant" {}

output "max_refresh_token_expiry" {
  value = data.illumio-core_console_session_settings.tenant.max_refresh_token_expiry
}

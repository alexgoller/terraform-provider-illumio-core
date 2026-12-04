data "illumio-core_console_api_key_settings" "tenant" {}

output "max_expiration_in_seconds" {
  value = data.illumio-core_console_api_key_settings.tenant.max_expiration_in_seconds
}

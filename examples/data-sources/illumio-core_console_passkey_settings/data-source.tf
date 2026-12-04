data "illumio-core_console_passkey_settings" "tenant" {}

output "allowed_transports" {
  value = data.illumio-core_console_passkey_settings.tenant.allowed_transports
}

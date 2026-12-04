data "illumio-core_console_oidc_settings" "tenant" {}

output "client_secret_active" {
  value = data.illumio-core_console_oidc_settings.tenant.client_secret_active
}

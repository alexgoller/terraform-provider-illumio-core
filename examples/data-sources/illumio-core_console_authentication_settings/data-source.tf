data "illumio-core_console_authentication_settings" "tenant" {}

output "saml" {
  value = data.illumio-core_console_authentication_settings.tenant.saml
}

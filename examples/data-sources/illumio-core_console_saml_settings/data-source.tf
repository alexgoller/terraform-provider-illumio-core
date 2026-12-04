data "illumio-core_console_saml_settings" "tenant" {}

output "assertion_consumer_url" {
  value = data.illumio-core_console_saml_settings.tenant.assertion_consumer_url
}

data "illumio-core_authentication_settings" "pce" {}

output "authentication_type" {
  value = data.illumio-core_authentication_settings.pce.authentication_type
}

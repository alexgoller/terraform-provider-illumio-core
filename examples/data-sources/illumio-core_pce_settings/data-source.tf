data "illumio-core_pce_settings" "current" {}

output "max_api_key_expiration_in_seconds" {
  value = data.illumio-core_pce_settings.current.max_api_key_expiration_in_seconds
}

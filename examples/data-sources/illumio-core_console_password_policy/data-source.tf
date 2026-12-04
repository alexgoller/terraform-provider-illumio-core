data "illumio-core_console_password_policy" "tenant" {}

output "min_length" {
  value = data.illumio-core_console_password_policy.tenant.min_length
}

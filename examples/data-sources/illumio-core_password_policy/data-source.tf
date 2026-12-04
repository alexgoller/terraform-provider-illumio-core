data "illumio-core_password_policy" "pce" {}

output "min_length" {
  value = data.illumio-core_password_policy.pce.min_length
}

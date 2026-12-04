data "illumio-core_console_service_account" "ci" {
  name = "terraform-ci"
}

# Keys the account holds, without secrets: handy for rotation checks.
output "ci_active_keys" {
  value = [for k in data.illumio-core_console_service_account.ci.api_keys : k.key_id if k.state == "active"]
}

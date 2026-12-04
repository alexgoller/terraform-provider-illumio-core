data "illumio-core_service_account" "ci" {
  name = "terraform-ci"
}

output "ci_active_keys" {
  value = [for k in data.illumio-core_service_account.ci.api_keys : k.key_id if k.state == "active"]
}

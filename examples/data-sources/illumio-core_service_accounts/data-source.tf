data "illumio-core_service_accounts" "all" {}

output "service_account_names" {
  value = data.illumio-core_service_accounts.all.items[*].name
}

data "illumio-core_console_access_restrictions" "all" {}

output "restriction_networks" {
  value = { for r in data.illumio-core_console_access_restrictions.all.items : r.name => r.ips }
}

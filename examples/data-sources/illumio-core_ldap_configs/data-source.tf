data "illumio-core_ldap_configs" "all" {}

output "ldap_servers" {
  value = [for c in data.illumio-core_ldap_configs.all.items : "${c.address}:${c.port}"]
}

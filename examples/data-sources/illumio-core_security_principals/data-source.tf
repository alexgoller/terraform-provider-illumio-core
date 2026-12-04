data "illumio-core_security_principals" "all" {}

output "principals_in_rules" {
  value = [for p in data.illumio-core_security_principals.all.items : p.name if p.used_by_ruleset]
}

data "illumio-core_auth_security_principal" "ops" {
  name = "ops-team"
}

data "illumio-core_permissions" "ops" {
  auth_security_principal = data.illumio-core_auth_security_principal.ops.href
}

output "ops_roles" {
  value = data.illumio-core_permissions.ops.items[*].role_href
}

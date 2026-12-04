data "illumio-core_auth_security_principal" "ops" {
  name = "ops-team"
}

output "ops_principal_type" {
  value = data.illumio-core_auth_security_principal.ops.type
}

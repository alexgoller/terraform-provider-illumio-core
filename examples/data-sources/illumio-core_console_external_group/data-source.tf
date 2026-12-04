# Look a group up by the claim the identity provider sends...
data "illumio-core_console_external_group" "ops" {
  claim = "ops-team"
}

# ...or by its name in the Console.
data "illumio-core_console_external_group" "sec" {
  name = "Security"
}

output "ops_roles" {
  value = data.illumio-core_console_external_group.ops.roles_and_scopes[*].role_id
}

data "illumio-core_console_external_groups" "all" {}

# Groups that hold the owner role.
output "owner_groups" {
  value = [
    for g in data.illumio-core_console_external_groups.all.items : g.claim
    if contains(g.roles_and_scopes[*].role_id, "owner")
  ]
}

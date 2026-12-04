data "illumio-core_auth_security_principals" "groups" {
  type = "group"
}

output "group_names" {
  value = data.illumio-core_auth_security_principals.groups.items[*].name
}

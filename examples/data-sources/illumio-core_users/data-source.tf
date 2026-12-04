data "illumio-core_users" "local" {
  type = "local"
}

output "locked_users" {
  value = [for u in data.illumio-core_users.local.items : u.username if u.locked]
}

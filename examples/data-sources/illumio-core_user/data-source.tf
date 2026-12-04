data "illumio-core_user" "ada" {
  username = "ada@my-company.com"
}

output "ada_locked" {
  value = data.illumio-core_user.ada.locked
}

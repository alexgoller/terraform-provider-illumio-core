data "illumio-core_console_user" "ada" {
  email = "ada@my-company.com"
}

data "illumio-core_console_user_api_keys" "ada" {
  user_id = data.illumio-core_console_user.ada.id
}

output "ada_key_names" {
  value = data.illumio-core_console_user_api_keys.ada.items[*].name
}

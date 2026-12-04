# The Console only lets a user manage their own keys, so find the user the
# provider's key belongs to.
data "illumio-core_console_api_keys" "users" {
  type = "user"
}

locals {
  my_user_id = [
    for k in data.illumio-core_console_api_keys.users.items : k.user_id
    if k.auth_username == var.pce_api_key
  ][0]
}

resource "illumio-core_console_user_api_key" "automation" {
  user_id     = local.my_user_id
  name        = "automation"
  description = "Used by the nightly compliance report"
}

output "automation_api_secret" {
  value     = illumio-core_console_user_api_key.automation.secret
  sensitive = true
}

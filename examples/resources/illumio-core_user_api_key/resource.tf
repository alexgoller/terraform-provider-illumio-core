# The PCE only lets a user manage their own keys: find the user the provider
# authenticates as by username.
data "illumio-core_user" "me" {
  username = "ada@my-company.com"
}

resource "illumio-core_user_api_key" "automation" {
  user_href   = data.illumio-core_user.me.href
  name        = "automation"
  description = "Nightly compliance report"
}

output "automation_api_secret" {
  value     = illumio-core_user_api_key.automation.secret
  sensitive = true
}

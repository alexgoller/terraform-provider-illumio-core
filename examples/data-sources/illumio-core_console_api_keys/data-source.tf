# Every active service account key, with who created it.
data "illumio-core_console_api_keys" "service_accounts" {
  type  = "service_account"
  state = "active"
}

# One user's keys, by email.
data "illumio-core_console_api_keys" "ada" {
  type     = "user"
  username = "ada@my-company.com"
}

output "keys_that_never_expire" {
  value = [
    for k in data.illumio-core_console_api_keys.service_accounts.items : k.auth_username
    if k.expires_in_seconds == -1
  ]
}

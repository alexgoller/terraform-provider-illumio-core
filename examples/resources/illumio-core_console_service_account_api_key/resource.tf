resource "illumio-core_console_service_account" "ci" {
  name = "terraform-ci"

  roles_and_scopes {
    role_id = "owner"
  }
}

# Key rotation: a service account may hold two unexpired keys, so the new key
# is created first, the pipeline switched over, then the old one removed.
resource "illumio-core_console_service_account_api_key" "next" {
  service_account_id = illumio-core_console_service_account.ci.id
  expires_in_seconds = 90 * 24 * 3600
}

output "next_api_username" {
  value = illumio-core_console_service_account_api_key.next.auth_username
}

output "next_api_secret" {
  value     = illumio-core_console_service_account_api_key.next.secret
  sensitive = true
}

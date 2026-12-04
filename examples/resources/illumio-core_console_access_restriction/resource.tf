# Where the CI pipeline and the on-call team may reach the Console from.
resource "illumio-core_console_access_restriction" "office_and_ci" {
  name        = "office-and-ci"
  description = "HQ egress and the CI runners"
  ips         = ["203.0.113.0/24", "198.51.100.7", "2001:db8:1::/48"]

  # Still enforced on API keys; interactive sessions are exempt.
  enforcement_exclusions = ["user_sessions"]
}

# Apply it to a service account.
resource "illumio-core_console_service_account" "ci" {
  name                  = "terraform-ci"
  access_restriction_id = illumio-core_console_access_restriction.office_and_ci.id

  roles_and_scopes {
    role_id = "owner"
  }
}

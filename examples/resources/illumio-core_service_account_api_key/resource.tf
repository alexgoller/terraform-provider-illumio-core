data "illumio-core_service_account" "ci" {
  name = "terraform-ci"
}

# A second key for rotation: switch the pipeline over, then remove the old one.
resource "illumio-core_service_account_api_key" "next" {
  service_account_href = data.illumio-core_service_account.ci.href
  expires_in_seconds   = 90 * 24 * 3600
}

output "next_api_secret" {
  value     = illumio-core_service_account_api_key.next.secret
  sensitive = true
}

data "illumio-core_roles" "all" {}

data "illumio-core_label" "env_prod" {
  key   = "env"
  value = "prod"
}

# A service account for the CI pipeline with a key that never expires.
resource "illumio-core_service_account" "ci" {
  name                       = "terraform-ci"
  description                = "Applies segmentation policy from the pipeline"
  api_key_expires_in_seconds = -1

  permissions {
    role_href = data.illumio-core_roles.all.hrefs["ruleset_manager"]

    scope {
      label {
        href = data.illumio-core_label.env_prod.href
      }
    }
  }
}

output "ci_api_username" {
  value = illumio-core_service_account.ci.auth_username
}

output "ci_api_secret" {
  value     = illumio-core_service_account.ci.secret
  sensitive = true
}

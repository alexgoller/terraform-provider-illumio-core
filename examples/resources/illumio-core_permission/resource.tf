data "illumio-core_roles" "all" {}

data "illumio-core_auth_security_principal" "ops" {
  name = "ops-team"
}

data "illumio-core_label" "env_prod" {
  key   = "env"
  value = "prod"
}

# Ruleset manager, limited to production.
resource "illumio-core_permission" "ops_prod" {
  role_href                    = data.illumio-core_roles.all.hrefs["ruleset_manager"]
  auth_security_principal_href = data.illumio-core_auth_security_principal.ops.href

  scope {
    label {
      href = data.illumio-core_label.env_prod.href
    }
  }
}

# Read-only everywhere: no scope block.
resource "illumio-core_permission" "ops_read" {
  role_href                    = data.illumio-core_roles.all.hrefs["read_only"]
  auth_security_principal_href = data.illumio-core_auth_security_principal.ops.href
}

# The identity provider sends the group name "ops-team"; grant it a role.
resource "illumio-core_auth_security_principal" "ops" {
  type         = "group"
  name         = "ops-team"
  display_name = "Operations"
}

data "illumio-core_roles" "all" {}

resource "illumio-core_permission" "ops_rulesets" {
  role_href                    = data.illumio-core_roles.all.hrefs["ruleset_manager"]
  auth_security_principal_href = illumio-core_auth_security_principal.ops.href
}

# A user principal, by the username the PCE knows.
resource "illumio-core_auth_security_principal" "ada" {
  type = "user"
  name = "ada@my-company.com"
}

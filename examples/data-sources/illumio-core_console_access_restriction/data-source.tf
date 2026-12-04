data "illumio-core_console_access_restriction" "office" {
  name = "office-and-ci"
}

# Reference an access restriction made in the Console from a managed user.
resource "illumio-core_console_user" "ada" {
  email                 = "ada@my-company.com"
  first_name            = "Ada"
  last_name             = "Lovelace"
  access_restriction_id = data.illumio-core_console_access_restriction.office.id
}

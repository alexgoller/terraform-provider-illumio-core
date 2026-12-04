data "illumio-core_roles" "all" {}

output "role_hrefs" {
  value = data.illumio-core_roles.all.hrefs
}

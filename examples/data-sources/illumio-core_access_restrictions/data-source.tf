data "illumio-core_access_restrictions" "all" {}

output "restriction_names" {
  value = data.illumio-core_access_restrictions.all.items[*].name
}

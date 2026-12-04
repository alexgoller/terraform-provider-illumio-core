data "illumio-core_access_restriction" "office" {
  name = "office-and-ci"
}

output "office_networks" {
  value = data.illumio-core_access_restriction.office.ips
}

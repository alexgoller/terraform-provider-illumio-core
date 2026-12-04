data "illumio-core_core_service_types" "all" {}

output "core_service_ports" {
  value = { for t in data.illumio-core_core_service_types.all.items : t.name => t.required_ports[*].port }
}

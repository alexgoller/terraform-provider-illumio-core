# Every virtual server in the active policy.
data "illumio-core_virtual_servers" "active" {
  pversion = "active"
}

output "enforced_vips" {
  value = [for v in data.illumio-core_virtual_servers.active.items : v.name if v.mode == "enforced"]
}

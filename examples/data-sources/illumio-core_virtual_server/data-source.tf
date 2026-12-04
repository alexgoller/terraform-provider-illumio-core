data "illumio-core_virtual_server" "web" {
  name = "web-vip"
}

output "web_vip" {
  value = data.illumio-core_virtual_server.web.discovered_virtual_server[0].vip
}

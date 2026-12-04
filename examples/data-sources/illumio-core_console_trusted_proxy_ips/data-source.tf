data "illumio-core_console_trusted_proxy_ips" "tenant" {}

output "trusted_proxy_ips" {
  value = data.illumio-core_console_trusted_proxy_ips.tenant.trusted_proxy_ips
}

data "illumio-core_trusted_proxy_ips" "current" {}

output "trusted_proxy_ips" {
  value = data.illumio-core_trusted_proxy_ips.current.trusted_proxy_ips
}

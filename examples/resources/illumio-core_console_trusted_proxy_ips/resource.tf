# Client addresses forwarded by these proxies are trusted for access
# restrictions and audit events.
resource "illumio-core_console_trusted_proxy_ips" "tenant" {
  trusted_proxy_ips = ["198.51.100.10", "198.51.100.11", "203.0.113.0/28"]
}

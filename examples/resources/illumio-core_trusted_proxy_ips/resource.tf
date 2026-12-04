# Proxies whose X-Forwarded-For header the PCE believes. The list is replaced
# as a whole.
resource "illumio-core_trusted_proxy_ips" "org" {
  trusted_proxy_ips {
    ip = "198.51.100.10"
  }

  trusted_proxy_ips {
    ip = "203.0.113.0/28"
  }

  # In a supercluster an entry can be bound to one region.
  trusted_proxy_ips {
    ip       = "192.0.2.5"
    pce_fqdn = "pce-eu.my-company.com"
  }
}

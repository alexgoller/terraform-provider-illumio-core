data "illumio-core_label" "role_dns" {
  key   = "role"
  value = "DNS"
}

# Recognise DNS servers on the standard port and on 5353 too, and suggest the
# DNS role label for them. Only what is written here is changed.
resource "illumio-core_core_service_type" "dns" {
  name = "DNS"

  required_ports {
    port = 53
  }

  optional_ports {
    port = 5353
  }

  labels {
    href = data.illumio-core_label.role_dns.href
  }
}

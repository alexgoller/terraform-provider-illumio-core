# The VIP a Network Enforcement Node discovered on the load balancer.
data "illumio-core_label" "app_web" {
  key   = "app"
  value = "web"
}

data "illumio-core_label" "env_prod" {
  key   = "env"
  value = "prod"
}

data "illumio-core_service" "https" {
  name = "HTTPS"
}

resource "illumio-core_virtual_server" "web" {
  name                           = "web-vip"
  description                    = "Public HTTPS front door"
  mode                           = "enforced"
  discovered_virtual_server_href = "/orgs/1/discovered_virtual_servers/3f2e8d0c-1b2a-4c5d-9e8f-0a1b2c3d4e5f"
  service_href                   = data.illumio-core_service.https.href

  labels {
    href = data.illumio-core_label.app_web.href
  }

  labels {
    href = data.illumio-core_label.env_prod.href
  }

  # The pool members behind the VIP.
  providers {
    label {
      href = data.illumio-core_label.app_web.href
    }
  }
}

# A virtual server is a draft policy object until it is provisioned.
resource "illumio-core_provisioning" "web_vip" {
  hrefs = [illumio-core_virtual_server.web.href]
}

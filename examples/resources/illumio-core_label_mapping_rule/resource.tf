# Hosts named web-* running Linux get role=web and env=prod; the rule is
# evaluated first.
data "illumio-core_label" "role_web" {
  key   = "role"
  value = "web"
}

resource "illumio-core_label_mapping_rule" "web" {
  expression = jsonencode({
    logical_operator = "and"
    child_expressions = [
      { property = "hostname", operator = "starts_with", values = ["web-"] },
      { property = "os", operator = "contains", values = ["Linux"] },
    ]
  })

  # An existing label by href...
  label_assignments {
    href = data.illumio-core_label.role_web.href
  }

  # ...or one the run creates if it does not exist yet.
  label_assignments {
    key   = "env"
    value = "prod"
  }

  overwrite = false
  position  = 0
}

# RDP listeners anywhere become role=rdp-host, only where the role is unset.
resource "illumio-core_label_mapping_rule" "rdp" {
  expression = jsonencode({
    property = "port"
    operator = "is_in"
    values   = [{ port = 3389, proto = 6 }]
  })

  label_assignments {
    key   = "role"
    value = "rdp-host"
  }
}

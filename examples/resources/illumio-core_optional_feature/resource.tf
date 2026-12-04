resource "illumio-core_optional_feature" "ransomware_dashboard" {
  name    = "ransomware_readiness_dashboard"
  enabled = true
}

# Features that need an unlock key from Illumio Support.
resource "illumio-core_optional_feature" "editable_dns_rule" {
  name    = "editable_dns_client_rule"
  enabled = true
  key     = var.dns_rule_unlock_key
}

variable "dns_rule_unlock_key" {
  type      = string
  sensitive = true
}

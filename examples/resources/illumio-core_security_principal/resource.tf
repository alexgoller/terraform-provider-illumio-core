# An Active Directory group that user-based rules can name as a consumer.
resource "illumio-core_security_principal" "finance" {
  sid         = "S-1-5-21-3967917948-4012392808-1110388204-1107"
  name        = "Finance"
  description = "Finance department"
}

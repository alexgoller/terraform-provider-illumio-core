# Only the methods written here are changed. SAML and OIDC are mutually
# exclusive: enabling one disables the other.
resource "illumio-core_console_authentication_settings" "tenant" {
  passwords = true
  passkeys  = true
  saml      = false
}

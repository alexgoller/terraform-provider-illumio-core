resource "illumio-core_console_saml_settings" "okta" {
  idp_sso_target_url = "https://my-company.okta.com/app/illumio/abc123/sso/saml"
  idp_slo_target_url = "https://my-company.okta.com/app/illumio/abc123/slo/saml"
  idp_cert           = var.idp_signing_certificate
  authn_context      = "PasswordProtectedTransport"
  sign_request       = true
  force_authn        = false
  logout_enabled     = true
}

# Enter these in the identity provider.
output "saml_acs_url" {
  value = illumio-core_console_saml_settings.okta.assertion_consumer_url
}

# Turn SAML on once the identity provider is configured. OIDC is turned off
# by the Console when SAML is turned on.
resource "illumio-core_console_authentication_settings" "tenant" {
  saml       = true
  depends_on = [illumio-core_console_saml_settings.okta]
}

# The identity provider's signing certificate, PEM or base64.
variable "idp_signing_certificate" {
  type = string
}

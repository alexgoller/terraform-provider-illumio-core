# On-prem PCE: point its SAML login at the identity provider.
resource "illumio-core_saml_config" "okta" {
  idp_sso_target_url = "https://my-company.okta.com/app/illumio/abc123/sso/saml"
  idp_slo_target_url = "https://my-company.okta.com/app/illumio/abc123/slo/saml"
  idp_cert           = var.idp_signing_certificate
  sign_authn_request = true
}

variable "idp_signing_certificate" {
  type = string
}

# Enter these in the identity provider.
output "saml_acs_url" {
  value = illumio-core_saml_config.okta.consumer_service_url
}

# Then switch the PCE to SAML.
resource "illumio-core_authentication_settings" "pce" {
  authentication_type = "SAML"
  depends_on          = [illumio-core_saml_config.okta]
}

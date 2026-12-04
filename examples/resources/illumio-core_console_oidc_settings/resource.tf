resource "illumio-core_console_oidc_settings" "entra" {
  issuer_url    = "https://login.microsoftonline.com/00000000-0000-0000-0000-000000000000/v2.0"
  client_id     = var.oidc_client_id
  client_secret = var.oidc_client_secret
  scope         = "openid email profile"
  flow          = "oidc_server"
}

variable "oidc_client_id" {
  type = string
}

variable "oidc_client_secret" {
  type      = string
  sensitive = true
}

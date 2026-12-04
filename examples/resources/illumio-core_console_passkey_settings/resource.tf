# Passkey settings are replaced as a whole, so every argument is required.
resource "illumio-core_console_passkey_settings" "tenant" {
  require_user_verification = true
  resident_key_requirement  = "preferred"
  allowed_transports        = ["internal", "hybrid", "usb"]
  authenticator_attachment  = "none"
}

# Only the fields written here are changed; everything else keeps the
# tenant's current value.
resource "illumio-core_console_password_policy" "tenant" {
  min_length                = 14
  min_symbol                = 1
  max_age_days              = 90
  history_count             = 10
  use_common_password_check = true
  mfa_required              = true
}

output "allowed_min_length" {
  value = illumio-core_console_password_policy.tenant.limits[0].min_length[0]
}

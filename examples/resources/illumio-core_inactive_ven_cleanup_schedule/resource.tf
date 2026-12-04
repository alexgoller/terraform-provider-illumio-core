data "illumio-core_label" "env_dev" {
  key   = "env"
  value = "dev"
}

# Dev VENs that have been silent for three days are unpaired automatically.
resource "illumio-core_inactive_ven_cleanup_schedule" "dev" {
  name                          = "stale dev VENs"
  inactivity_threshold_in_hours = 72

  labels {
    href = data.illumio-core_label.env_dev.href
  }
}

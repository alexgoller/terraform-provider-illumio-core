data "illumio-core_product_version" "pce" {}

output "pce_version" {
  value = data.illumio-core_product_version.pce.long_display
}

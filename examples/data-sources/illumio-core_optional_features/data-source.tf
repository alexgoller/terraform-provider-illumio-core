data "illumio-core_optional_features" "all" {}

output "preview_features_on" {
  value = [for f in data.illumio-core_optional_features.all.items : f.name if f.preview && f.enabled]
}

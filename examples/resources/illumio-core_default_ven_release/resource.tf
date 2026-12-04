# New workloads pair with this release, whatever their VEN type.
resource "illumio-core_default_ven_release" "all" {
  release = "25.2.40-4047"
}

# Or pin a different default for endpoints only.
# resource "illumio-core_default_ven_release" "endpoints" {
#   release   = "26.2.21-2110"
#   ven_types = ["endpoint"]
# }

data "illumio-core_ven_releases" "library" {}

output "releases_in_library" {
  value = data.illumio-core_ven_releases.library.items[*].release
}

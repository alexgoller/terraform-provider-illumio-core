# Releases that support both server and endpoint VENs.
data "illumio-core_ven_releases" "both" {
  ven_type = "all"
}

output "default_release" {
  value = one([for r in data.illumio-core_ven_releases.both.items : r.release if r.default])
}

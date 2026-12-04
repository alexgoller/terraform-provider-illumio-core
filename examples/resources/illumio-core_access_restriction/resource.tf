resource "illumio-core_access_restriction" "office" {
  name        = "office-and-ci"
  description = "HQ egress and the CI runners"
  ips         = ["203.0.113.0/24", "198.51.100.7"]

  enforcement_exclusions = ["user_sessions"]
}

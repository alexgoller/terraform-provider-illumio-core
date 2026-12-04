data "illumio-core_essential_service_rules" "draft" {}

# Essential rules that have been switched off.
output "disabled_essential_rules" {
  value = [for r in data.illumio-core_essential_service_rules.draft.rules : r.name if !r.enabled]
}

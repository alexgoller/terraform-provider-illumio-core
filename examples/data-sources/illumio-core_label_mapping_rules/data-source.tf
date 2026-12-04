data "illumio-core_label_mapping_rules" "all" {}

# Rules in evaluation order with the labels each assigns.
output "rule_order" {
  value = [
    for r in data.illumio-core_label_mapping_rules.all.items :
    "${r.position}: ${join(", ", [for a in r.label_assignments : coalesce(a.href, "${a.key}=${a.value}")])}"
  ]
}

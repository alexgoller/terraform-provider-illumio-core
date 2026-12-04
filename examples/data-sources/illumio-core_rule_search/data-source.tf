data "illumio-core_label" "env_prod" {
  key   = "env"
  value = "prod"
}

# Enabled allow rules whose providers include env=prod, in the active policy.
data "illumio-core_rule_search" "prod_providers" {
  pversion   = "active"
  enabled    = true
  rule_types = ["sec_rules"]
  providers  = jsonencode([{ label = { href = data.illumio-core_label.env_prod.href } }])
}

output "prod_rule_sets" {
  value = distinct(data.illumio-core_rule_search.prod_providers.sec_rules[*].rule_set_name)
}

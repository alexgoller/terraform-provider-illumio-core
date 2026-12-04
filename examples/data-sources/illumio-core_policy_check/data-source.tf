data "illumio-core_workload" "web" {
  name = "web-01"
}

data "illumio-core_workload" "db" {
  name = "db-01"
}

# Which draft rules let web-01 reach db-01 on PostgreSQL?
data "illumio-core_policy_check" "web_to_db" {
  src_workload = data.illumio-core_workload.web.href
  dst_workload = data.illumio-core_workload.db.href
  port         = 5432
  protocol     = 6
}

output "allowing_rules" {
  value = data.illumio-core_policy_check.web_to_db.sec_rules[*].href
}

# Fail the plan if nothing allows the flow.
check "web_reaches_db" {
  assert {
    condition     = length(data.illumio-core_policy_check.web_to_db.sec_rules) > 0
    error_message = "No rule allows web-01 to reach db-01 on 5432/tcp"
  }
}

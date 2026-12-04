# PCE coverage, round 2 (tiers 3, 4, 6 of the coverage map)

- [x] `illumio-core_label_mapping_rule` + ds: JSON `expression`, assignments by
  href or key/value, `enabled`, `overwrite`, `position` via /reorder
- [x] `illumio-core_report_schedule` + ds (JSON `report_parameters`)
- [x] `illumio-core_inactive_ven_cleanup_schedule` + ds
- [x] `illumio-core_core_service_type` + ds (`provider` is a reserved name →
  `is_provider`)
- [x] ds `kubernetes_workloads`, `product_version`, `policy_check`, `rule_search`
- [x] fake PCE round 2, unit tests
- [x] live: label mapping rule CRUD + reorder + import, both schedules CRUD +
  import, read-only data sources — PASS on the SaaS demo PCE
- [x] docs, examples (12 dirs validate), CHANGELOG, README
- [ ] PR, CI, merge

## Review

- Recursive `expression` and per-template `report_parameters` are JSON string
  attributes with semantic diff suppression; the SDK v2 cannot express them
  as blocks. Documented with the leaf/node shapes.
- Live findings: the cleanup schedule object carries no `uuid` (derived from
  the href); `policy_check` between two workloads needs `network_type`, which
  the PCE accepts as `brn` or `non_brn` only and refuses for external IPs, so
  the data source fills `brn` in when neither end is external.
- Core service types: the demo PCE reports core services disabled, so only
  unit tested; acceptance test opt-in via ILLUMIO_CORE_SERVICES_ENABLED.
- Still open from the map: tier 5 (on-prem PCE RBAC), tier 7 (NEN, network
  devices, SLBs), SecureConnect gateways (no documented body).

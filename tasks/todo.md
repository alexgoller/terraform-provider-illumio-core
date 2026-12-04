# PCE coverage, tiers 1 and 2

From the API coverage map (artifact "Illumio API Coverage Map", 2026-12-04).
Source of truth: Core 26.1 OpenAPI schema + JSON schema bundle
(product-docs-repo.illumio.com/Tech-Docs/Core/26.1/REST-APIs/), live PCE 26.40.2.

## Tier 1: PCE settings singletons

- [x] `illumio-core_pce_settings` (GET/PUT /orgs/{id}/settings) + ds
- [x] `illumio-core_report_settings` (/settings/reports) + ds
- [x] `illumio-core_report_template` (per template_type) + ds `report_templates`
- [x] `illumio-core_pce_trusted_proxy_ips` (/settings/trusted_proxy_ips) + ds
- [x] `illumio-core_optional_feature` (per feature) + ds `optional_features`
- [x] `illumio-core_default_ven_release` (/software/ven/releases/default(s)) + ds `ven_releases`

## Tier 2: policy objects

- [x] `illumio-core_virtual_server` + ds (one, many)
- [x] ~~`illumio-core_secure_connect_gateway`~~ no request schema in any reference (26.1, 25.4, 22.5); left out
- [x] `illumio-core_essential_service_rules` data source (GET only is documented)

## Design

- Reuse the Console settings framework: generalise it over a client getter and
  a path builder so PCE singletons (org-scoped paths) use the same table-driven
  resource + data source.
- Policy objects follow enforcement_boundary / virtual_service conventions:
  href as id, draft pversion, update_type exposed, provisioning via
  `illumio-core_provisioning`.
- Unit tests: a small fake PCE (httptest) in the same style as the fake Console.
- Live: the SaaS demo PCE for settings (write back current values), secure connect
  gateway CRUD, essential service rules toggle on a non-readonly rule;
  virtual servers need a discovered virtual server (none on the demo PCE) so
  acceptance test is gated.

## Steps

- [x] schemas from the bundle, field tables
- [x] framework generalisation
- [x] resources + data sources
- [x] provider registration, fake PCE, unit tests
- [x] acceptance tests (live)
- [x] docs, examples, CHANGELOG
- [ ] PR

## Review

- Live (SaaS demo PCE 26.40): trusted_proxy_ips, optional_feature,
  default_ven_release resources and all nine new data sources pass, re-plan
  empty, imports verified.
- Live refusals: PUT /orgs/{org}/settings → 500 for every field alone, even the
  current value; PUT /settings/reports and /report_templates/{type} → 403.
  Resources kept (schema-faithful, unit tested), descriptions carry the caveat,
  live tests opt-in via ILLUMIO_PCE_SETTINGS_WRITE / ILLUMIO_PCE_SETTINGS_PER_FIELD.
- Virtual servers: no NEN on the demo PCE, so no discovered virtual server;
  acceptance test gated on ILLUMIO_DISCOVERED_VIRTUAL_SERVER_HREF.

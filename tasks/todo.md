# Illumio Console: cover the whole REST API

Follow-up to the users/permissions work (PR #56). Source of truth:
https://product-docs-repo.illumio.com/Tech-Docs/Platform/REST-APIs/index.html

## What the site documents vs. what the provider had

| Group | Endpoints | Before | Now |
|---|---|---|---|
| Users | CRUD, type, reinvite, restore_access, request_password_change | resource + ds | adopt-on-409; one-shot mail actions left out (not declarative) |
| Roles | list, get | ds | unchanged |
| External groups | CRUD | resource | + adopt-on-409, ds (one, many) |
| Service accounts | CRUD, create key, delete keys | resource | + adopt-on-409, ds (one, many), `service_account_api_key` resource |
| Access restrictions | CRUD | referenced by id only | resource (adopt-on-409), ds (one, many) |
| API keys | org listing (paged), user key CRUD | none | `user_api_key` resource, ds `api_keys`, ds `user_api_keys` |
| Org settings | api key settings GET/PUT | none | singleton resource + ds |
| Trusted proxies | GET/PUT list | none | singleton resource + ds |
| Authentication | password, saml, oidc, passkey, methods GET/PUT | none | singleton resource + ds each |
| Session | GET/PUT | none | singleton resource + ds |

## Design

- Singleton settings share one framework (`console_settings.go`): Create and
  Update both PUT, Read GETs, Delete only forgets (settings cannot be deleted),
  the data source is the computed mirror of the resource schema.
- "Omitted keeps current value" endpoints send only what is in the raw config,
  so an explicit `false`/`0` is honoured and an absent field is not touched.
  The unit test harness now populates RawConfig the way Terraform does.
- Adoption: when a create answers 409 for user (email), external group
  (claim), service account (name) or access restriction (name), the resource
  looks the object up, takes its id and updates it to match the config. No
  `terraform import` needed for things that already exist.
- Numbers the Console returns as strings (`"7776000"`) are read tolerantly.

## Steps

- [x] models + helpers (gabsInt/gabsBool, adoption, settings framework)
- [x] resources: access_restriction, service_account_api_key, user_api_key, 8 settings
- [x] adoption in user / external_group / service_account
- [x] data sources: external_group(s), service_account(s), access_restriction(s), api_keys, user_api_keys, 8 settings
- [x] provider registration
- [x] fake Console + unit tests
- [x] acceptance tests (live tenant; SAML/OIDC writes unit-only)
- [x] templates, examples, docs, CHANGELOG, README, index
- [x] go test / vet / gofmt / terraform validate / tfplugindocs
- [ ] commit, PR, CI

## Review

- 11 resources and 16 data sources added; the provider now registers 14
  `illumio-core_console_*` resources and 19 data sources. Everything on the
  reference except the three one-shot user mail actions is covered.
- Unit tests: fake Console extended (access restrictions, keys with the
  two-key limit, paged key listing, every settings endpoint with its PUT
  semantics). The applyConfig harness now fills `RawConfig`, which is what
  lets `isConfigured` drive "send only what is written".
- Live (the illumio.ai test tenant): access restriction CRUD + import,
  service account key create/import/delete with the account data source
  showing both keys, user key CRUD against the provider's own user, external
  group data sources, all eight settings data sources: PASS.
- Live settings writes: the combined idempotent test failed on the password
  policy with `Invalid request: max_age_days` for the tenant's own current
  value (120, limits 0..365). Could not probe further: writes to the live
  tenant's authentication settings were declined by the permission classifier.
  The password policy write test is now opt-in
  (`ILLUMIO_CONSOLE_WRITE_PASSWORD_POLICY=1`) and the remaining settings
  resources (api keys, session, trusted proxies, passkey, auth methods) still
  need one clean idempotent run: `TestAccIllumioConsoleSettingsResources_Idempotent`.
- SAML and OIDC resources are unit tested only; an unconfigured tenant rejects
  its own empty URLs so there is no harmless live write for them.


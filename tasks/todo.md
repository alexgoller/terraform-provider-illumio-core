# PCE access management (tier 5 of the coverage map)

- [x] `illumio-core_auth_security_principal` + ds (one, many)
- [x] `illumio-core_permission` + ds `permissions`, ds `roles` (hrefs by name)
- [x] `illumio-core_service_account` (first key) + `illumio-core_service_account_api_key` + ds (one, many)
- [x] `illumio-core_access_restriction` + ds (one, many)
- [x] `illumio-core_security_principal` (AD SID) + ds (one, many)
- [x] `illumio-core_authentication_settings`, `illumio-core_password_policy` (settings framework) + ds
- [x] `illumio-core_saml_config` (update in place, single config found automatically) + ds `saml_configs`
- [x] `illumio-core_ldap_config` + ds `ldap_configs`
- [x] `illumio-core_user_api_key`, ds `user` / `users` (accounts are invited, never deleted: read only)
- [x] fake PCE round 3, unit tests
- [x] live on the SaaS demo PCE: access restriction, principal, permission, service
  account + rotation key, security principal, all data sources, imports — PASS
- [x] docs, examples (27 dirs validate), CHANGELOG, README
- [ ] PR, CI, merge

## Review

- Live finding: `POST /service_accounts/{id}/api_keys` on the PCE answers
  `{auth_username, secret}` only; the key id is the username without `api_`.
  Both PCE key resources derive it that way (href or key_id first when present).
- Identity provider settings answer 404 on SaaS; their live test is opt-in
  (`ILLUMIO_PCE_AUTH_SETTINGS=1`) and they are unit tested against the fake.
- Generic `pceObjectKind` now builds singular/plural data sources for PCE
  collections the way `consoleObjectKind` does for the Console.

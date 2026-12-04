// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// The field tables for each Console settings endpoint. Field semantics follow
// the REST API reference: which fields a PUT replaces, which it keeps when
// omitted, and which the Console computes.

var consoleSettingsAll = []consoleSettings{
	consoleAPIKeySettings,
	consoleTrustedProxyIPs,
	consolePasswordPolicy,
	consoleSAMLSettings,
	consoleOIDCSettings,
	consolePasskeySettings,
	consoleAuthenticationSettings,
	consoleSessionSettings,
}

// consoleSettingsResources and consoleSettingsDataSources are what the
// provider registers.
func consoleSettingsResources() map[string]*schema.Resource {
	out := map[string]*schema.Resource{}
	for _, s := range consoleSettingsAll {
		out[s.resourceName()] = s.resource()
	}
	return out
}

func consoleSettingsDataSources() map[string]*schema.Resource {
	out := map[string]*schema.Resource{}
	for _, s := range consoleSettingsAll {
		out[s.resourceName()] = s.dataSource()
	}
	return out
}

var keyLifetime = validation.ToDiagFunc(validation.Any(validation.IntInSlice([]int{-1}), validation.IntAtLeast(1)))

var consoleAPIKeySettings = consoleSettings{
	name: "api_key_settings",
	path: "/settings/api_keys",
	noun: "API key settings",
	description: "Manages the tenant's API key settings in the Illumio Console: how long service account " +
		"API keys may live and how long expired keys are kept. A field left out keeps its current value.",
	fields: []consoleField{
		{key: "max_expiration_in_seconds", mode: consoleFieldConfigured, asString: true,
			schema: &schema.Schema{Type: schema.TypeInt, Optional: true, Computed: true, ValidateDiagFunc: keyLifetime,
				Description: "Maximum lifetime of a service account API key, and the lifetime of a key created " +
					"without `expires_in_seconds`: `-1` for never, or 1 to 2147483647 seconds"}},
		{key: "expired_retention_in_seconds", mode: consoleFieldConfigured, asString: true,
			schema: &schema.Schema{Type: schema.TypeInt, Optional: true, Computed: true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.IntAtLeast(0)),
				Description:      "How long expired API keys are kept, in seconds. Zero or more"}},
	},
}

var consoleTrustedProxyIPs = consoleSettings{
	name: "trusted_proxy_ips",
	path: "/settings/trusted_proxy_ips",
	noun: "trusted proxy IPs",
	description: "Manages the tenant's list of trusted proxy IP addresses in the Illumio Console. The list " +
		"is replaced as a whole: an empty or absent `trusted_proxy_ips` clears it.",
	fields: []consoleField{
		optionalNotComputed(consoleStringSetField("trusted_proxy_ips",
			"IPv4 or IPv6 addresses or CIDR blocks of the proxies whose forwarded client address is trusted. "+
				"No duplicates, and at most `max_trusted_proxy_ips_per_tenant` entries", consoleFieldAlways)),
		consoleIntField("max_trusted_proxy_ips_per_tenant", "Most entries the tenant allows", consoleFieldReadOnly),
	},
}

var consolePasswordPolicy = consoleSettings{
	name: "password_policy",
	path: "/settings/authentication/password",
	noun: "password policy",
	description: "Manages the tenant's password policy in the Illumio Console. Every field is optional and " +
		"one left out keeps its current value; `limits` reports the range the tenant allows for each bound.",
	fields: []consoleField{
		withValidation(consoleIntField("min_length", "Minimum password length, within `limits.min_length`", consoleFieldConfigured),
			validation.ToDiagFunc(validation.IntBetween(4, 30))),
		withValidation(consoleIntField("min_lower_case", "Minimum number of lower-case letters", consoleFieldConfigured),
			validation.ToDiagFunc(validation.IntAtLeast(0))),
		withValidation(consoleIntField("min_upper_case", "Minimum number of upper-case letters", consoleFieldConfigured),
			validation.ToDiagFunc(validation.IntAtLeast(0))),
		withValidation(consoleIntField("min_number", "Minimum number of digits", consoleFieldConfigured),
			validation.ToDiagFunc(validation.IntAtLeast(0))),
		withValidation(consoleIntField("min_symbol", "Minimum number of symbols", consoleFieldConfigured),
			validation.ToDiagFunc(validation.IntAtLeast(0))),
		consoleBoolField("exclude_username", "Whether the password may not contain the username", consoleFieldConfigured),
		consoleBoolField("use_common_password_check", "Whether commonly used passwords are rejected", consoleFieldConfigured),
		withValidation(consoleIntField("max_age_days", "Days before a password expires; 0 means never", consoleFieldConfigured),
			validation.ToDiagFunc(validation.IntBetween(0, 999))),
		withValidation(consoleIntField("history_count", "Number of previous passwords that cannot be reused", consoleFieldConfigured),
			validation.ToDiagFunc(validation.IntBetween(0, 30))),
		consoleBoolField("mfa_required", "Whether multi-factor authentication is required for password sign-in", consoleFieldConfigured),
		{key: "limits", mode: consoleFieldReadOnly, flatten: flattenPasswordPolicyLimits,
			schema: &schema.Schema{Type: schema.TypeList, Computed: true,
				Description: "Range the tenant allows for `min_length`, `max_age_days` and `history_count`",
				Elem: &schema.Resource{Schema: map[string]*schema.Schema{
					"min_length":    passwordPolicyRangeSchema("Allowed range of `min_length`"),
					"max_age_days":  passwordPolicyRangeSchema("Allowed range of `max_age_days`"),
					"history_count": passwordPolicyRangeSchema("Allowed range of `history_count`"),
				}}}},
	},
}

func passwordPolicyRangeSchema(description string) *schema.Schema {
	return &schema.Schema{
		Type: schema.TypeList, Computed: true, Description: description,
		Elem: &schema.Resource{Schema: map[string]*schema.Schema{
			"min": {Type: schema.TypeInt, Computed: true, Description: "Lowest allowed value"},
			"max": {Type: schema.TypeInt, Computed: true, Description: "Highest allowed value"},
		}},
	}
}

func flattenPasswordPolicyLimits(data *gabs.Container) interface{} {
	limits := data.S("limits")
	if limits == nil || limits.Data() == nil {
		return []interface{}{}
	}
	block := map[string]interface{}{}
	for _, key := range []string{"min_length", "max_age_days", "history_count"} {
		block[key] = []interface{}{map[string]interface{}{
			"min": gabsInt(limits, key, "min"),
			"max": gabsInt(limits, key, "max"),
		}}
	}
	return []interface{}{block}
}

var consoleSAMLSettings = consoleSettings{
	name: "saml_settings",
	path: "/settings/authentication/saml",
	noun: "SAML configuration",
	description: "Manages the tenant's SAML single sign-on configuration in the Illumio Console. A field " +
		"left out keeps its current value. Turning SAML on or off is done with " +
		"`illumio-core_console_authentication_settings`; `assertion_consumer_url` and `consumer_logout_url` " +
		"are what to enter in the identity provider.",
	fields: []consoleField{
		consoleStringField("idp_cert", "Identity provider signing certificate, X.509 in PEM or base64 form. "+
			"An empty value keeps the current certificate", consoleFieldConfigured),
		consoleStringField("idp_sso_target_url", "Identity provider single sign-on URL (https)", consoleFieldConfigured),
		consoleStringField("idp_slo_target_url", "Identity provider single logout URL (https)", consoleFieldConfigured),
		withValidation(consoleStringField("authn_context", "Requested authentication context: `Unspecified` or "+
			"`PasswordProtectedTransport`", consoleFieldConfigured),
			validation.ToDiagFunc(validation.StringInSlice([]string{"Unspecified", "PasswordProtectedTransport"}, false))),
		consoleBoolField("force_authn", "Whether the identity provider must re-authenticate the user", consoleFieldConfigured),
		consoleBoolField("sign_request", "Whether requests are signed. Turning it on generates a signing certificate, "+
			"turning it off removes it", consoleFieldConfigured),
		consoleStringField("issuer_url", "Service provider entity ID, also the SAML audience: empty or an https URL", consoleFieldConfigured),
		consoleStringField("identifier_format", "NameID format requested from the identity provider", consoleFieldConfigured),
		consoleBoolField("logout_enabled", "Whether single logout is enabled", consoleFieldConfigured),
		consoleStringField("assertion_consumer_url", "Assertion consumer service URL of this tenant", consoleFieldReadOnly),
		consoleStringField("consumer_logout_url", "Single logout URL of this tenant", consoleFieldReadOnly),
		consoleBoolField("enabled", "Whether SAML sign-in is turned on", consoleFieldReadOnly),
		consoleBoolField("legacy", "Whether the configuration predates the current SAML implementation", consoleFieldReadOnly),
		consoleStringField("signing_cert", "The tenant's signing certificate, when `sign_request` is on", consoleFieldReadOnly),
		consoleStringField("signing_cert_exp", "Expiry of the signing certificate", consoleFieldReadOnly),
	},
}

var consoleOIDCSettings = consoleSettings{
	name: "oidc_settings",
	path: "/settings/authentication/oidc",
	noun: "OIDC configuration",
	description: "Manages the tenant's OpenID Connect configuration in the Illumio Console. A field left " +
		"out keeps its current value. The client secret is write-only: the Console never returns it, " +
		"`client_secret_active` tells whether one is stored. Turning OIDC on or off is done with " +
		"`illumio-core_console_authentication_settings`.",
	fields: []consoleField{
		consoleStringField("issuer_url", "Identity provider issuer URL (https)", consoleFieldConfigured),
		consoleStringField("client_id", "OIDC client ID", consoleFieldConfigured),
		consoleStringField("scope", "Scopes requested, e.g. `openid email profile`", consoleFieldConfigured),
		consoleBoolField("logout_enabled", "Whether logout is propagated to the identity provider", consoleFieldConfigured),
		withValidation(consoleStringField("flow", "`oidc_client` or `oidc_server`. Setting `oidc_client` removes the "+
			"stored client secret", consoleFieldConfigured),
			validation.ToDiagFunc(validation.StringInSlice([]string{"oidc_client", "oidc_server"}, false))),
		consoleStringField("client_secret", "Client secret to store. Never read back, so changing it in the "+
			"configuration is the only way to rotate it", consoleFieldWriteOnly),
		consoleBoolField("client_secret_active", "Whether a client secret is stored. Set to false to remove it", consoleFieldConfigured),
		consoleBoolField("enabled", "Whether OIDC sign-in is turned on", consoleFieldReadOnly),
	},
}

var consolePasskeySettings = consoleSettings{
	name: "passkey_settings",
	path: "/settings/authentication/passkey",
	noun: "passkey settings",
	description: "Manages the tenant's passkey (WebAuthn) settings in the Illumio Console. The settings are " +
		"replaced as a whole, so every argument is required. Turning passkey sign-in on or off is done with " +
		"`illumio-core_console_authentication_settings`.",
	fields: []consoleField{
		consoleBoolField("require_user_verification", "Whether the authenticator must verify the user (PIN, biometrics)", consoleFieldAlways),
		withValidation(consoleStringField("resident_key_requirement", "`required`, `preferred` or `discouraged`", consoleFieldAlways),
			validation.ToDiagFunc(validation.StringInSlice([]string{"required", "preferred", "discouraged"}, false))),
		{key: "allowed_transports", mode: consoleFieldAlways,
			schema: &schema.Schema{Type: schema.TypeSet, Required: true, MinItems: 1,
				Elem: &schema.Schema{Type: schema.TypeString,
					ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice(
						[]string{"usb", "nfc", "ble", "internal", "hybrid", "cable", "smart-card"}, false))},
				Description: "Authenticator transports allowed: `usb`, `nfc`, `ble`, `internal`, `hybrid`, `cable`, `smart-card`"}},
		withValidation(consoleStringField("authenticator_attachment", "`platform`, `cross-platform` or `none`", consoleFieldAlways),
			validation.ToDiagFunc(validation.StringInSlice([]string{"platform", "cross-platform", "none"}, false))),
		consoleBoolField("enabled", "Whether passkey sign-in is turned on", consoleFieldReadOnly),
	},
}

var consoleAuthenticationSettings = consoleSettings{
	name: "authentication_settings",
	path: "/settings/authentication",
	noun: "authentication methods",
	description: "Manages which sign-in methods are enabled for the tenant in the Illumio Console. Only the " +
		"methods written in the configuration are changed. SAML and OIDC cannot both be on: turning one on " +
		"turns the other off, and a configuration that enables both ends with SAML on.",
	fields: []consoleField{
		consoleBoolField("oidc", "Whether OpenID Connect sign-in is enabled", consoleFieldConfigured),
		consoleBoolField("saml", "Whether SAML sign-in is enabled", consoleFieldConfigured),
		consoleBoolField("passkeys", "Whether passkey sign-in is enabled", consoleFieldConfigured),
		consoleBoolField("passwords", "Whether password sign-in is enabled", consoleFieldConfigured),
	},
}

var consoleSessionSettings = consoleSettings{
	name: "session_settings",
	path: "/settings/session",
	noun: "session settings",
	description: "Manages the tenant's session settings in the Illumio Console: token lifetimes and the " +
		"inactivity warning, all in seconds.",
	fields: []consoleField{
		withValidation(consoleIntField("refresh_token_expiry", "Refresh token lifetime: at least `access_token_expiry` "+
			"and at most `max_refresh_token_expiry`", consoleFieldAlways),
			validation.ToDiagFunc(validation.IntAtLeast(1))),
		withValidation(consoleIntField("inactivity_warning_after_seconds", "Seconds of inactivity before the user is "+
			"warned: 0, or at least 60 and no more than `refresh_token_expiry`", consoleFieldConfigured),
			validation.ToDiagFunc(validation.Any(validation.IntInSlice([]int{0}), validation.IntAtLeast(60)))),
		withValidation(consoleIntField("extend_session_while_active_for_seconds", "How long an active session keeps "+
			"being extended: 0, or at least 60", consoleFieldConfigured),
			validation.ToDiagFunc(validation.Any(validation.IntInSlice([]int{0}), validation.IntAtLeast(60)))),
		consoleIntField("access_token_expiry", "Access token lifetime", consoleFieldReadOnly),
		consoleIntField("max_access_token_expiry", "Longest access token lifetime the tenant allows", consoleFieldReadOnly),
		consoleIntField("max_refresh_token_expiry", "Longest refresh token lifetime the tenant allows", consoleFieldReadOnly),
	},
}

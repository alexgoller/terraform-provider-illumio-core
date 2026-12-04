// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"fmt"
	"log"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/illumio/terraform-provider-illumio-core/models"
)

// The PCE's own identity provider configuration for on-prem PCEs: the SAML
// config each PCE cluster carries (updated in place, never created) and LDAP
// servers (a plain collection). illumio.ai tenants configure these in the
// Console; the PCE endpoints answer 404 there.

// ---- SAML ----

const samlConfigResourceName = "illumio-core_saml_config"

var samlWritable = []string{"idp_sso_target_url", "idp_slo_target_url", "idp_cert", "authn_context", "force_authn", "sign_authn_request"}

func resourceIllumioSAMLConfig() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIllumioSAMLConfigCreate,
		ReadContext:   resourceIllumioSAMLConfigRead,
		UpdateContext: resourceIllumioSAMLConfigCreate,
		DeleteContext: resourceIllumioSAMLConfigDelete,

		SchemaVersion: 1,
		Description: "Manages the SAML configuration of a PCE cluster (`/orgs/{org}/authentication_settings/saml_configs/{id}`). " +
			"The PCE creates one configuration per cluster; this resource updates it and only sends the fields written " +
			"in the configuration. Without `href` the organization's single configuration is used. Destroying the " +
			"resource only forgets it. `consumer_service_url`, `consumer_logout_url` and `issuer` are what to enter in " +
			"the identity provider.",

		Schema: map[string]*schema.Schema{
			"href": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: "URI of the SAML configuration; needed only when the organization spans several PCE clusters",
			},
			"idp_sso_target_url":          {Type: schema.TypeString, Optional: true, Computed: true, Description: "Identity provider single sign-on URL"},
			"idp_slo_target_url":          {Type: schema.TypeString, Optional: true, Computed: true, Description: "Identity provider single logout URL"},
			"idp_cert":                    {Type: schema.TypeString, Optional: true, Computed: true, Description: "Identity provider certificate, PEM"},
			"authn_context":               {Type: schema.TypeString, Optional: true, Computed: true, Description: "Authentication context class URI requested from the identity provider"},
			"force_authn":                 {Type: schema.TypeBool, Optional: true, Computed: true, Description: "Whether the identity provider must re-authenticate the user"},
			"sign_authn_request":          {Type: schema.TypeBool, Optional: true, Computed: true, Description: "Whether the PCE signs its requests; generates `pce_signing_cert`"},
			"cluster_fqdn":                {Type: schema.TypeString, Computed: true, Description: "FQDN of the PCE cluster"},
			"issuer":                      {Type: schema.TypeString, Computed: true, Description: "Issuer the identity provider should expect"},
			"consumer_service_url":        {Type: schema.TypeString, Computed: true, Description: "Assertion consumer service URL"},
			"consumer_logout_url":         {Type: schema.TypeString, Computed: true, Description: "Logout URL"},
			"name_identifier_format":      {Type: schema.TypeString, Computed: true, Description: "NameID format the PCE needs"},
			"pce_signing_cert":            {Type: schema.TypeString, Computed: true, Description: "The PCE's signing certificate, when requests are signed"},
			"pce_signing_cert_expires_at": {Type: schema.TypeString, Computed: true, Description: "Expiry of the signing certificate"},
			"updated_at":                  {Type: schema.TypeString, Computed: true, Description: "When the configuration was last changed"},
		},
		Importer: &schema.ResourceImporter{StateContext: schema.ImportStatePassthroughContext},
	}
}

// samlConfigHref returns the configuration to manage: the href argument, or
// the organization's only one.
func samlConfigHref(d *schema.ResourceData, m interface{}) (string, error) {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient
	if href := d.Get("href").(string); href != "" {
		return href, nil
	}
	if d.Id() != "" {
		return d.Id(), nil
	}
	_, list, err := c.Get(fmt.Sprintf("/orgs/%d/authentication_settings/saml_configs", c.OrgID), nil)
	if err != nil {
		return "", fmt.Errorf("listing SAML configurations: %w", err)
	}
	configs := list.Children()
	switch len(configs) {
	case 1:
		return gabsString(configs[0], "href"), nil
	case 0:
		return "", fmt.Errorf("the PCE has no SAML configuration")
	default:
		hrefs := []string{}
		for _, cfg := range configs {
			hrefs = append(hrefs, gabsString(cfg, "href")+" ("+gabsString(cfg, "cluster_fqdn")+")")
		}
		return "", fmt.Errorf("the PCE has %d SAML configurations; set href to one of %v", len(configs), hrefs)
	}
}

func resourceIllumioSAMLConfigCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	href, err := samlConfigHref(d, m)
	if err != nil {
		return diag.FromErr(err)
	}
	body := models.ConsoleFields{}
	for _, key := range samlWritable {
		if isConfigured(d, key) {
			body[key] = d.Get(key)
		}
	}
	if len(body) > 0 {
		if _, err := c.Update(href, body); err != nil {
			return diag.FromErr(fmt.Errorf("updating SAML configuration %s: %w", href, err))
		}
	}
	d.SetId(href)
	return resourceIllumioSAMLConfigRead(ctx, d, m)
}

func flattenSAMLConfig(data *gabs.Container) map[string]interface{} {
	out := map[string]interface{}{}
	for _, key := range []string{"href", "idp_sso_target_url", "idp_slo_target_url", "idp_cert", "authn_context", "cluster_fqdn", "issuer",
		"consumer_service_url", "consumer_logout_url", "name_identifier_format", "pce_signing_cert", "pce_signing_cert_expires_at", "updated_at"} {
		out[key] = gabsString(data, key)
	}
	out["force_authn"] = gabsBool(data, "force_authn")
	out["sign_authn_request"] = gabsBool(data, "sign_authn_request")
	return out
}

func resourceIllumioSAMLConfigRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	_, data, err := c.Get(d.Id(), nil)
	if err != nil {
		return handleReadError(err, d, samlConfigResourceName)
	}
	for key, value := range flattenSAMLConfig(data) {
		d.Set(key, value)
	}
	return nil
}

func resourceIllumioSAMLConfigDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[WARN] %s: the PCE's SAML configuration cannot be deleted; %s is only removed from state", samlConfigResourceName, d.Id())
	d.SetId("")
	return nil
}

func datasourceIllumioSAMLConfigs() *schema.Resource {
	item := map[string]*schema.Schema{}
	for k, v := range resourceIllumioSAMLConfig().Schema {
		item[k] = computedCopy(v)
	}
	return &schema.Resource{
		ReadContext:   datasourceIllumioSAMLConfigsRead,
		SchemaVersion: 1,
		Description:   "Represents the SAML configurations of the PCE, one per cluster.",
		Schema: map[string]*schema.Schema{
			"items": {Type: schema.TypeList, Computed: true, Description: "List of SAML configurations", Elem: &schema.Resource{Schema: item}},
		},
	}
}

func datasourceIllumioSAMLConfigsRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	endpoint := fmt.Sprintf("/orgs/%d/authentication_settings/saml_configs", c.OrgID)
	_, data, err := c.Get(endpoint, nil)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing SAML configurations: %w", err))
	}
	items := []interface{}{}
	for _, cfg := range data.Children() {
		items = append(items, flattenSAMLConfig(cfg))
	}
	d.SetId(endpoint)
	d.Set("items", items)
	return nil
}

// ---- LDAP ----

const ldapConfigResourceName = "illumio-core_ldap_config"

var ldapAuthMethods = []string{"LDAP", "LDAPS", "STARTTLS"}

func resourceIllumioLDAPConfig() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIllumioLDAPConfigCreate,
		ReadContext:   resourceIllumioLDAPConfigRead,
		UpdateContext: resourceIllumioLDAPConfigUpdate,
		DeleteContext: resourceIllumioLDAPConfigDelete,

		SchemaVersion: 1,
		Description: "Manages an LDAP server the PCE authenticates users against " +
			"(`/orgs/{org}/authentication_settings/ldap_configs`). The bind password is write-only: the PCE reports " +
			"only whether one is set.",

		Schema: map[string]*schema.Schema{
			"href":     {Type: schema.TypeString, Computed: true, Description: "URI of the LDAP configuration"},
			"name":     {Type: schema.TypeString, Optional: true, Description: "Friendly name of the server"},
			"pce_fqdn": {Type: schema.TypeString, Optional: true, Computed: true, Description: "FQDN of the PCE cluster the configuration applies to"},
			"address":  {Type: schema.TypeString, Required: true, Description: "IP address or host name of the LDAP server"},
			"port":     {Type: schema.TypeInt, Required: true, ValidateDiagFunc: validation.ToDiagFunc(validation.IntBetween(0, 65535)), Description: "Port of the LDAP server"},
			"authentication_method": {Type: schema.TypeString, Required: true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice(ldapAuthMethods, false)), Description: "`LDAP`, `LDAPS` or `STARTTLS`"},
			"request_timeout_seconds":                       {Type: schema.TypeInt, Optional: true, Computed: true, ValidateDiagFunc: validation.ToDiagFunc(validation.IntBetween(1, 60)), Description: "Seconds to wait for a response"},
			"bind_distinguished_name":                       {Type: schema.TypeString, Optional: true, Description: "DN the PCE binds as"},
			"bind_password":                                 {Type: schema.TypeString, Optional: true, Sensitive: true, Description: "Password of the bind DN; never read back"},
			"user_base_distinguished_name":                  {Type: schema.TypeString, Required: true, Description: "Base DN users are searched under"},
			"user_distinguished_name_pattern":               {Type: schema.TypeString, Optional: true, Description: "Pattern building a user's DN, with `*` for the username"},
			"user_base_filter":                              {Type: schema.TypeString, Optional: true, Description: "LDAP filter selecting user objects"},
			"username_attribute":                            {Type: schema.TypeString, Required: true, Description: "Attribute holding the username, e.g. `sAMAccountName`"},
			"full_name_attribute":                           {Type: schema.TypeString, Optional: true, Description: "Attribute holding the full name"},
			"user_memberof_attribute":                       {Type: schema.TypeString, Optional: true, Description: "Attribute holding group membership, e.g. `memberOf`"},
			"tls_ca_bundle":                                 {Type: schema.TypeString, Optional: true, Description: "CA bundle, PEM, to verify the server with"},
			"insecure_disable_tls_certificate_verification": {Type: schema.TypeBool, Optional: true, Default: false, Description: "Skip server certificate verification. Insecure"},
			"is_bind_password_set":                          {Type: schema.TypeBool, Computed: true, Description: "Whether a bind password is stored"},
			"created_at":                                    {Type: schema.TypeString, Computed: true, Description: "When it was created"},
			"updated_at":                                    {Type: schema.TypeString, Computed: true, Description: "When it was last changed"},
		},
		Importer: &schema.ResourceImporter{StateContext: schema.ImportStatePassthroughContext},
	}
}

var ldapStringFields = []string{"name", "pce_fqdn", "address", "authentication_method", "bind_distinguished_name", "user_base_distinguished_name",
	"user_distinguished_name_pattern", "user_base_filter", "username_attribute", "full_name_attribute", "user_memberof_attribute", "tls_ca_bundle"}

func expandLDAPConfig(d *schema.ResourceData) models.ConsoleFields {
	body := models.ConsoleFields{
		"address": d.Get("address").(string), "port": d.Get("port").(int), "authentication_method": d.Get("authentication_method").(string),
		"user_base_distinguished_name": d.Get("user_base_distinguished_name").(string), "username_attribute": d.Get("username_attribute").(string),
		"insecure_disable_tls_certificate_verification": d.Get("insecure_disable_tls_certificate_verification").(bool),
	}
	for _, key := range []string{"name", "pce_fqdn", "bind_distinguished_name", "user_distinguished_name_pattern", "user_base_filter", "full_name_attribute", "user_memberof_attribute", "tls_ca_bundle"} {
		if v := d.Get(key).(string); v != "" {
			body[key] = v
		}
	}
	if v := d.Get("request_timeout_seconds").(int); v > 0 {
		body["request_timeout_seconds"] = v
	}
	if v := d.Get("bind_password").(string); v != "" {
		body["bind_password"] = v
	}
	return body
}

func flattenLDAPConfig(data *gabs.Container) map[string]interface{} {
	out := map[string]interface{}{"href": gabsString(data, "href"), "created_at": gabsString(data, "created_at"), "updated_at": gabsString(data, "updated_at")}
	for _, key := range ldapStringFields {
		out[key] = gabsString(data, key)
	}
	out["port"] = gabsInt(data, "port")
	out["request_timeout_seconds"] = gabsInt(data, "request_timeout_seconds")
	out["insecure_disable_tls_certificate_verification"] = gabsBool(data, "insecure_disable_tls_certificate_verification")
	out["is_bind_password_set"] = gabsBool(data, "is_bind_password_set")
	return out
}

func resourceIllumioLDAPConfigCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	_, data, err := c.Create(fmt.Sprintf("/orgs/%d/authentication_settings/ldap_configs", c.OrgID), expandLDAPConfig(d))
	if err != nil {
		return diag.FromErr(fmt.Errorf("creating LDAP configuration for %s: %w", d.Get("address"), err))
	}
	href := gabsString(data, "href")
	if href == "" {
		return diag.Errorf("[%s] the PCE returned no href", ldapConfigResourceName)
	}
	d.SetId(href)
	return resourceIllumioLDAPConfigRead(ctx, d, m)
}

func resourceIllumioLDAPConfigRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	_, data, err := c.Get(d.Id(), nil)
	if err != nil {
		return handleReadError(err, d, ldapConfigResourceName)
	}
	for key, value := range flattenLDAPConfig(data) {
		d.Set(key, value)
	}
	return nil
}

func resourceIllumioLDAPConfigUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	body := expandLDAPConfig(d)
	delete(body, "pce_fqdn") // not updatable
	if _, err := c.Update(d.Id(), body); err != nil {
		return diag.FromErr(fmt.Errorf("updating LDAP configuration %s: %w", d.Id(), err))
	}
	return resourceIllumioLDAPConfigRead(ctx, d, m)
}

func resourceIllumioLDAPConfigDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	if _, err := c.Delete(d.Id()); err != nil {
		return diag.FromErr(fmt.Errorf("deleting LDAP configuration %s: %w", d.Id(), err))
	}
	d.SetId("")
	return nil
}

func datasourceIllumioLDAPConfigs() *schema.Resource {
	item := map[string]*schema.Schema{}
	for k, v := range resourceIllumioLDAPConfig().Schema {
		if k == "bind_password" {
			continue
		}
		item[k] = computedCopy(v)
	}
	return &schema.Resource{
		ReadContext:   datasourceIllumioLDAPConfigsRead,
		SchemaVersion: 1,
		Description:   "Represents the LDAP servers the PCE authenticates users against.",
		Schema: map[string]*schema.Schema{
			"items": {Type: schema.TypeList, Computed: true, Description: "List of LDAP configurations", Elem: &schema.Resource{Schema: item}},
		},
	}
}

func datasourceIllumioLDAPConfigsRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	endpoint := fmt.Sprintf("/orgs/%d/authentication_settings/ldap_configs", c.OrgID)
	_, data, err := c.Get(endpoint, nil)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing LDAP configurations: %w", err))
	}
	items := []interface{}{}
	for _, cfg := range data.Children() {
		items = append(items, flattenLDAPConfig(cfg))
	}
	d.SetId(endpoint)
	d.Set("items", items)
	return nil
}

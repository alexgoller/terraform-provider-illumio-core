// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"fmt"
	"strings"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/illumio/terraform-provider-illumio-core/models"
)

const (
	pceServiceAccountResourceName       = "illumio-core_service_account"
	pceServiceAccountAPIKeyResourceName = "illumio-core_service_account_api_key"
)

var isServiceAccountHref = generateHrefValidationFunction("service_accounts/"+UUID_V4_REGEX, "Service Account")

func resourceIllumioPCEServiceAccount() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIllumioPCEServiceAccountCreate,
		ReadContext:   resourceIllumioPCEServiceAccountRead,
		UpdateContext: resourceIllumioPCEServiceAccountUpdate,
		DeleteContext: resourceIllumioPCEServiceAccountDelete,

		SchemaVersion: 1,
		Description: "Manages a service account of the PCE (`/orgs/{org}/service_accounts`) together with its first API " +
			"key. The key's `secret` is returned once and kept in state as a sensitive value. On illumio.ai tenants " +
			"service accounts are managed in the Console (`illumio-core_console_service_account`).",

		Schema: map[string]*schema.Schema{
			"href": {Type: schema.TypeString, Computed: true, Description: "URI of the service account"},
			"name": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: nameValidation,
				Description:      "Name of the service account",
			},
			"description": {Type: schema.TypeString, Optional: true, Description: "Description"},
			"access_restriction_href": {
				Type:             schema.TypeString,
				Optional:         true,
				ValidateDiagFunc: isAccessRestrictionHref,
				Description:      "URI of an access restriction applied to the account's keys",
			},
			"permissions": serviceAccountPermissionsSchema(true),
			"api_key_expires_in_seconds": {
				Type:             schema.TypeInt,
				Optional:         true,
				ForceNew:         true,
				ValidateDiagFunc: keyLifetime,
				Description: "Lifetime of the first key: `-1` for never, or seconds. Omit for the organization's default. " +
					"Applies to the first key only, so changing it recreates the account",
			},
			"key_id":        {Type: schema.TypeString, Computed: true, Description: "ID of the first key"},
			"auth_username": {Type: schema.TypeString, Computed: true, Description: "Username of the first key: the `api_username` to authenticate with"},
			"secret":        {Type: schema.TypeString, Computed: true, Sensitive: true, Description: "Secret of the first key; returned only at creation, empty after import"},
		},
		Importer: &schema.ResourceImporter{StateContext: schema.ImportStatePassthroughContext},
	}
}

func expandPCEServiceAccount(d *schema.ResourceData) *models.PCEServiceAccount {
	return &models.PCEServiceAccount{
		Name:              d.Get("name").(string),
		Description:       d.Get("description").(string),
		AccessRestriction: hrefOrNil(d.Get("access_restriction_href").(string)),
		Permissions:       expandServiceAccountPermissions(d.Get("permissions")),
	}
}

func flattenPCEServiceAccount(data *gabs.Container) map[string]interface{} {
	return map[string]interface{}{
		"href":                    gabsString(data, "href"),
		"name":                    gabsString(data, "name"),
		"description":             gabsString(data, "description"),
		"access_restriction_href": gabsString(data, "access_restriction", "href"),
		"permissions":             flattenServiceAccountPermissions(data.S("permissions")),
	}
}

func resourceIllumioPCEServiceAccountCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	account := expandPCEServiceAccount(d)
	// The API takes an integer or the word "default".
	account.APIKey = &models.ServiceAccountAPIKeySpec{ExpiresInSeconds: "default"}
	if v, ok := d.GetOk("api_key_expires_in_seconds"); ok {
		account.APIKey.ExpiresInSeconds = v.(int)
	}
	_, data, err := c.Create(fmt.Sprintf("/orgs/%d/service_accounts", c.OrgID), account)
	if err != nil {
		return diag.FromErr(fmt.Errorf("creating service account %s: %w", account.Name, err))
	}
	href := gabsString(data, "href")
	if href == "" {
		return diag.Errorf("[%s] the PCE returned no href", pceServiceAccountResourceName)
	}
	d.SetId(href)
	// The secret is only ever shown here.
	key := data.S("api_key")
	d.Set("key_id", gabsString(key, "key_id"))
	d.Set("auth_username", gabsString(key, "auth_username"))
	d.Set("secret", gabsString(key, "secret"))
	return resourceIllumioPCEServiceAccountRead(ctx, d, m)
}

func resourceIllumioPCEServiceAccountRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	_, data, err := c.Get(d.Id(), nil)
	if err != nil {
		return handleReadError(err, d, pceServiceAccountResourceName)
	}
	for key, value := range flattenPCEServiceAccount(data) {
		d.Set(key, value)
	}
	// After an import the first key is the first the account lists.
	if d.Get("key_id").(string) == "" {
		if keys := data.S("api_keys").Children(); len(keys) > 0 {
			d.Set("key_id", gabsString(keys[0], "key_id"))
			d.Set("auth_username", gabsString(keys[0], "auth_username"))
		}
	}
	return nil
}

func resourceIllumioPCEServiceAccountUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	if _, err := c.Update(d.Id(), expandPCEServiceAccount(d)); err != nil {
		return diag.FromErr(fmt.Errorf("updating service account %s: %w", d.Id(), err))
	}
	return resourceIllumioPCEServiceAccountRead(ctx, d, m)
}

func resourceIllumioPCEServiceAccountDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	if _, err := c.Delete(d.Id()); err != nil {
		return diag.FromErr(fmt.Errorf("deleting service account %s: %w", d.Id(), err))
	}
	d.SetId("")
	return nil
}

var pceServiceAccountKind = pceObjectKind{
	singular: "service_account", plural: "service_accounts",
	collection:    "/orgs/%d/service_accounts",
	noun:          "service account",
	selectors:     []string{"name"},
	filters:       []string{"role", "max_results"},
	hrefValidator: isServiceAccountHref,
	schema: func() map[string]*schema.Schema {
		return map[string]*schema.Schema{
			"description":             {Type: schema.TypeString, Computed: true, Description: "Description"},
			"access_restriction_href": {Type: schema.TypeString, Computed: true, Description: "URI of the access restriction applied, if any"},
			"permissions":             serviceAccountPermissionsComputedSchema(),
			"api_keys": {Type: schema.TypeList, Computed: true, Description: "Keys of the account, without secrets",
				Elem: &schema.Resource{Schema: map[string]*schema.Schema{
					"key_id":             {Type: schema.TypeString, Computed: true, Description: "ID of the key"},
					"auth_username":      {Type: schema.TypeString, Computed: true, Description: "Username of the key"},
					"name":               {Type: schema.TypeString, Computed: true, Description: "Name of the key"},
					"state":              {Type: schema.TypeString, Computed: true, Description: "`active` or `expired`"},
					"expires_in_seconds": {Type: schema.TypeInt, Computed: true, Description: "Lifetime of the key"},
					"created_at":         {Type: schema.TypeString, Computed: true, Description: "When the key was created"},
				}}},
		}
	},
	flatten: func(a *gabs.Container) map[string]interface{} {
		out := flattenPCEServiceAccount(a)
		keys := []interface{}{}
		for _, k := range a.S("api_keys").Children() {
			keys = append(keys, map[string]interface{}{
				"key_id": gabsString(k, "key_id"), "auth_username": gabsString(k, "auth_username"), "name": gabsString(k, "name"),
				"state": gabsString(k, "state"), "expires_in_seconds": gabsInt(k, "expires_in_seconds"), "created_at": gabsString(k, "created_at"),
			})
		}
		out["api_keys"] = keys
		return out
	},
}

// ---- additional API keys of a service account ----

func resourceIllumioPCEServiceAccountAPIKey() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIllumioPCEServiceAccountAPIKeyCreate,
		ReadContext:   resourceIllumioPCEServiceAccountAPIKeyRead,
		DeleteContext: resourceIllumioPCEServiceAccountAPIKeyDelete,

		SchemaVersion: 1,
		Description: "Manages an additional API key of a PCE service account (`/orgs/{org}/service_accounts/{id}/api_keys`), " +
			"for rotation. The `secret` is returned once and kept in state as a sensitive value; a key has no mutable " +
			"fields. Import as `service_account_href/key_id`.",

		Schema: map[string]*schema.Schema{
			"service_account_href": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				ValidateDiagFunc: isServiceAccountHref,
				Description:      "URI of the service account",
			},
			"expires_in_seconds": {
				Type:             schema.TypeInt,
				Optional:         true,
				Computed:         true,
				ForceNew:         true,
				ValidateDiagFunc: keyLifetime,
				Description:      "Lifetime of the key: `-1` for never, or seconds. Omit for the organization's default",
			},
			"href":          {Type: schema.TypeString, Computed: true, Description: "URI of the key"},
			"key_id":        {Type: schema.TypeString, Computed: true, Description: "ID of the key"},
			"auth_username": {Type: schema.TypeString, Computed: true, Description: "Username of the key"},
			"secret":        {Type: schema.TypeString, Computed: true, Sensitive: true, Description: "Secret of the key; returned only at creation"},
			"state":         {Type: schema.TypeString, Computed: true, Description: "`active` or `expired`"},
			"created_at":    {Type: schema.TypeString, Computed: true, Description: "When the key was created"},
		},
		Importer: &schema.ResourceImporter{
			StateContext: func(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
				// "/orgs/1/service_accounts/<uuid>/<key_id>": the key id is the last segment.
				id := d.Id()
				cut := -1
				for i := len(id) - 1; i >= 0; i-- {
					if id[i] == '/' {
						cut = i
						break
					}
				}
				if cut <= 0 || cut == len(id)-1 {
					return nil, fmt.Errorf("import id must be service_account_href/key_id, got %q", id)
				}
				d.Set("service_account_href", id[:cut])
				d.SetId(id[cut+1:])
				return []*schema.ResourceData{d}, nil
			},
		},
	}
}

func resourceIllumioPCEServiceAccountAPIKeyCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	account := d.Get("service_account_href").(string)
	spec := &models.ServiceAccountAPIKeySpec{ExpiresInSeconds: "default"}
	if v, ok := d.GetOk("expires_in_seconds"); ok {
		spec.ExpiresInSeconds = v.(int)
	}
	_, data, err := c.Create(account+"/api_keys", spec)
	if err != nil {
		return diag.FromErr(fmt.Errorf("creating an API key for %s: %w", account, err))
	}
	// The PCE answers with the key's href; key_id is the last segment when
	// it is not a field of its own.
	keyID := gabsString(data, "key_id")
	if keyID == "" {
		if href := gabsString(data, "href"); strings.Contains(href, "/api_keys/") {
			keyID = href[strings.LastIndex(href, "/")+1:]
		}
	}
	// A live PCE answers {auth_username, secret} only; the username is the
	// key id with an api_ prefix.
	if keyID == "" {
		keyID = strings.TrimPrefix(gabsString(data, "auth_username"), "api_")
	}
	if keyID == "" {
		return diag.Errorf("[%s] the PCE returned no key_id: %s", pceServiceAccountAPIKeyResourceName, data.String())
	}
	d.SetId(keyID)
	d.Set("secret", gabsString(data, "secret"))
	d.Set("href", gabsString(data, "href"))
	return resourceIllumioPCEServiceAccountAPIKeyRead(ctx, d, m)
}

func resourceIllumioPCEServiceAccountAPIKeyRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	account := d.Get("service_account_href").(string)
	_, data, err := c.Get(account, nil)
	if err != nil {
		return handleReadError(err, d, pceServiceAccountAPIKeyResourceName)
	}
	key := findConsoleServiceAccountKey(data, d.Id())
	if key == nil {
		d.SetId("")
		return nil
	}
	d.Set("key_id", d.Id())
	d.Set("auth_username", gabsString(key, "auth_username"))
	d.Set("state", gabsString(key, "state"))
	d.Set("created_at", gabsString(key, "created_at"))
	d.Set("expires_in_seconds", gabsInt(key, "expires_in_seconds"))
	if d.Get("href").(string) == "" {
		d.Set("href", account+"/api_keys/"+d.Id())
	}
	return nil
}

func resourceIllumioPCEServiceAccountAPIKeyDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	_, err := c.Delete(d.Get("service_account_href").(string) + "/api_keys/" + d.Id())
	if err := consoleDeleted(err); err != nil {
		return diag.FromErr(fmt.Errorf("deleting API key %s: %w", d.Id(), err))
	}
	d.SetId("")
	return nil
}

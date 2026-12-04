// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"fmt"
	"strings"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/illumio/terraform-provider-illumio-core/models"
)

// PCE user accounts. The API creates them by invitation and never deletes
// them, so the provider reads them (to build principals from) and manages
// their API keys; the account itself is not a resource.

func pceUserSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"href":          {Type: schema.TypeString, Computed: true, Description: "URI of the user"},
		"username":      {Type: schema.TypeString, Computed: true, Description: "Username, an email address"},
		"full_name":     {Type: schema.TypeString, Computed: true, Description: "Full name"},
		"display_name":  {Type: schema.TypeString, Computed: true, Description: "Display name"},
		"time_zone":     {Type: schema.TypeString, Computed: true, Description: "IANA time zone"},
		"type":          {Type: schema.TypeString, Computed: true, Description: "`local` or `external`"},
		"locked":        {Type: schema.TypeBool, Computed: true, Description: "Whether the account is locked"},
		"last_login_on": {Type: schema.TypeString, Computed: true, Description: "When the user last signed in"},
		"created_at":    {Type: schema.TypeString, Computed: true, Description: "When the account was created"},
		"effective_groups": {Type: schema.TypeList, Computed: true, Elem: &schema.Schema{Type: schema.TypeString},
			Description: "Groups the user is a member of"},
	}
}

func flattenPCEUser(u *gabs.Container) map[string]interface{} {
	out := map[string]interface{}{}
	for _, key := range []string{"href", "username", "full_name", "display_name", "time_zone", "type", "last_login_on", "created_at"} {
		out[key] = gabsString(u, key)
	}
	out["locked"] = gabsBool(u, "locked")
	out["effective_groups"] = gabsStrings(u, "effective_groups")
	return out
}

func datasourceIllumioUser() *schema.Resource {
	s := pceUserSchema()
	s["href"] = &schema.Schema{Type: schema.TypeString, Optional: true, Computed: true, ExactlyOneOf: []string{"href", "username"}, Description: "URI of the user"}
	s["username"] = &schema.Schema{Type: schema.TypeString, Optional: true, Computed: true, ExactlyOneOf: []string{"href", "username"}, Description: "Username (email), matched ignoring case"}
	return &schema.Resource{
		ReadContext:   datasourceIllumioUserRead,
		SchemaVersion: 1,
		Description:   "Represents one PCE user account, found by `href` or `username`.",
		Schema:        s,
	}
}

func datasourceIllumioUserRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	var user *gabs.Container
	if href := d.Get("href").(string); href != "" {
		_, data, err := c.Get(href, nil)
		if err != nil {
			return diag.FromErr(fmt.Errorf("reading user %s: %w", href, err))
		}
		user = data
	} else {
		_, data, err := c.Get("/users", nil)
		if err != nil {
			return diag.FromErr(fmt.Errorf("listing users: %w", err))
		}
		found, err := exactlyOneConsoleObject(data, "username", d.Get("username").(string), "user")
		if err != nil {
			return diag.FromErr(err)
		}
		user = found
	}
	d.SetId(gabsString(user, "href"))
	for key, value := range flattenPCEUser(user) {
		d.Set(key, value)
	}
	return nil
}

func datasourceIllumioUsers() *schema.Resource {
	return &schema.Resource{
		ReadContext:   datasourceIllumioUsersRead,
		SchemaVersion: 1,
		Description:   "Represents the PCE's user accounts.",
		Schema: map[string]*schema.Schema{
			"type": {Type: schema.TypeString, Optional: true, Description: "Only users of this type, `local` or `external`",
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice(consoleUserTypeValidValues, false))},
			"items": {Type: schema.TypeList, Computed: true, Description: "List of users", Elem: &schema.Resource{Schema: pceUserSchema()}},
		},
	}
}

func datasourceIllumioUsersRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	params := resourceDataToMap(d, []string{"type"})
	_, data, err := c.Get("/users", &params)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing users: %w", err))
	}
	items := []interface{}{}
	for _, u := range data.Children() {
		items = append(items, flattenPCEUser(u))
	}
	d.SetId(fmt.Sprintf("%v", hashcode("/users"+paramsString(params))))
	d.Set("items", items)
	return nil
}

// ---- a user's API keys ----

const pceUserAPIKeyResourceName = "illumio-core_user_api_key"

func resourceIllumioPCEUserAPIKey() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIllumioPCEUserAPIKeyCreate,
		ReadContext:   resourceIllumioPCEUserAPIKeyRead,
		UpdateContext: resourceIllumioPCEUserAPIKeyUpdate,
		DeleteContext: resourceIllumioPCEUserAPIKeyDelete,

		SchemaVersion: 1,
		Description: "Manages an API key of a PCE user (`/users/{id}/api_keys`). The PCE only lets a user manage their " +
			"own keys, so `user_href` must be the user the provider authenticates as. The `secret` is returned once " +
			"and kept in state as a sensitive value. Import as `user_href/key_id`. On illumio.ai tenants use " +
			"`illumio-core_console_user_api_key`.",

		Schema: map[string]*schema.Schema{
			"user_href":          {Type: schema.TypeString, Required: true, ForceNew: true, ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty), Description: "URI of the user, e.g. `/users/123`"},
			"name":               {Type: schema.TypeString, Required: true, ValidateDiagFunc: nameValidation, Description: "Name of the key"},
			"description":        {Type: schema.TypeString, Optional: true, Description: "Description"},
			"href":               {Type: schema.TypeString, Computed: true, Description: "URI of the key"},
			"key_id":             {Type: schema.TypeString, Computed: true, Description: "ID of the key"},
			"auth_username":      {Type: schema.TypeString, Computed: true, Description: "Username of the key: the `api_username` to authenticate with"},
			"secret":             {Type: schema.TypeString, Computed: true, Sensitive: true, Description: "Secret of the key; returned only at creation"},
			"created_at":         {Type: schema.TypeString, Computed: true, Description: "When the key was created"},
			"last_login_on":      {Type: schema.TypeString, Computed: true, Description: "When the key was last used"},
			"expires_in_seconds": {Type: schema.TypeInt, Computed: true, Description: "Lifetime of the key"},
		},
		Importer: &schema.ResourceImporter{
			StateContext: func(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
				id := d.Id()
				cut := strings.LastIndex(id, "/")
				if !strings.HasPrefix(id, "/users/") || cut <= len("/users/") || cut == len(id)-1 {
					return nil, fmt.Errorf("import id must be /users/{id}/{key_id}, got %q", id)
				}
				d.Set("user_href", id[:cut])
				d.SetId(id[cut+1:])
				return []*schema.ResourceData{d}, nil
			},
		},
	}
}

func pceUserAPIKeyHref(d *schema.ResourceData) string {
	return d.Get("user_href").(string) + "/api_keys/" + d.Id()
}

func setPCEUserAPIKeyState(data *gabs.Container, d *schema.ResourceData) {
	for _, key := range []string{"href", "key_id", "name", "description", "auth_username", "created_at", "last_login_on"} {
		d.Set(key, gabsString(data, key))
	}
	d.Set("expires_in_seconds", gabsInt(data, "expires_in_seconds"))
}

func resourceIllumioPCEUserAPIKeyCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	key := &models.ConsoleUserAPIKey{Name: PtrTo(d.Get("name").(string))}
	if v := d.Get("description").(string); v != "" {
		key.Description = PtrTo(v)
	}
	_, data, err := c.Create(d.Get("user_href").(string)+"/api_keys", key)
	if err != nil {
		return diag.FromErr(fmt.Errorf("creating API key %s: %w", *key.Name, err))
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
		return diag.Errorf("[%s] the PCE returned no key_id: %s", pceUserAPIKeyResourceName, data.String())
	}
	d.SetId(keyID)
	d.Set("secret", gabsString(data, "secret"))
	return resourceIllumioPCEUserAPIKeyRead(ctx, d, m)
}

func resourceIllumioPCEUserAPIKeyRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	_, data, err := c.Get(pceUserAPIKeyHref(d), nil)
	if err != nil {
		return handleReadError(err, d, pceUserAPIKeyResourceName)
	}
	setPCEUserAPIKeyState(data, d)
	return nil
}

func resourceIllumioPCEUserAPIKeyUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	key := &models.ConsoleUserAPIKey{Name: PtrTo(d.Get("name").(string)), Description: PtrTo(d.Get("description").(string))}
	if _, err := c.Update(pceUserAPIKeyHref(d), key); err != nil {
		return diag.FromErr(fmt.Errorf("updating API key %s: %w", d.Id(), err))
	}
	return resourceIllumioPCEUserAPIKeyRead(ctx, d, m)
}

func resourceIllumioPCEUserAPIKeyDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	_, err := c.Delete(pceUserAPIKeyHref(d))
	if err := consoleDeleted(err); err != nil {
		return diag.FromErr(fmt.Errorf("deleting API key %s: %w", d.Id(), err))
	}
	d.SetId("")
	return nil
}

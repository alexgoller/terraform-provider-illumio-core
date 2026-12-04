// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"fmt"
	"strconv"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// consoleAPIKeyPageSize is the most keys the Console returns per page, and
// its default. The data source follows next_page_token to the end.
const consoleAPIKeyPageSize = 1000

func consoleAPIKeyItemSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"key_id":             {Type: schema.TypeString, Computed: true, Description: "ID of the key"},
		"auth_username":      {Type: schema.TypeString, Computed: true, Description: "Username of the key: what `api_username` is set to"},
		"account_type":       {Type: schema.TypeString, Computed: true, Description: "`user` or `service_account`"},
		"user_id":            {Type: schema.TypeString, Computed: true, Description: "ID of the owning user, for a user key"},
		"service_account_id": {Type: schema.TypeString, Computed: true, Description: "ID of the owning service account, for a service account key"},
		"name":               {Type: schema.TypeString, Computed: true, Description: "Name of the key"},
		"description":        {Type: schema.TypeString, Computed: true, Description: "Description"},
		"created_at":         {Type: schema.TypeString, Computed: true, Description: "When the key was created"},
		"last_login_time":    {Type: schema.TypeString, Computed: true, Description: "When the key was last used to sign in"},
		"expires_in_seconds": {Type: schema.TypeInt, Computed: true, Description: "Lifetime of the key; `-1` for never"},
		"expired":            {Type: schema.TypeBool, Computed: true, Description: "Whether the key has expired"},
		"created_by":         consoleActorSchema("Who created the key"),
	}
}

func flattenConsoleAPIKey(key *gabs.Container) map[string]interface{} {
	out := map[string]interface{}{}
	for _, k := range []string{"key_id", "auth_username", "account_type", "user_id", "service_account_id",
		"name", "description", "created_at", "last_login_time"} {
		out[k] = gabsString(key, k)
	}
	out["expires_in_seconds"] = gabsInt(key, "expires_in_seconds")
	out["expired"] = gabsBool(key, "expired")
	out["created_by"] = flattenConsoleActor(key, "created_by")
	return out
}

func datasourceIllumioConsoleAPIKeys() *schema.Resource {
	return &schema.Resource{
		ReadContext:   datasourceIllumioConsoleAPIKeysRead,
		SchemaVersion: 1,
		Description: "Represents the API keys of the Illumio Console tenant, for one account type at a time, " +
			"without their secrets. Use it to find the user the provider's own key belongs to (its `user_id`) " +
			"before managing `illumio-core_console_user_api_key`, or to audit who holds keys. " +
			"Requires `console_host` on the provider.",
		Schema: map[string]*schema.Schema{
			"type": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{"user", "service_account"}, false)),
				Description:      "Which keys to list: `user` or `service_account`",
			},
			"state": {
				Type:             schema.TypeString,
				Optional:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{"any", "active", "expired"}, false)),
				Description:      "Only keys in this state: `active` or `expired`. Unset lists both",
			},
			"name": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Only keys of the service account with exactly this name. Only with `type = \"service_account\"`",
			},
			"username": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Only keys of the user with this email address. Only with `type = \"user\"`",
			},
			"role_id": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Only keys whose owner holds this role",
			},
			"items": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "List of API keys",
				Elem:        &schema.Resource{Schema: consoleAPIKeyItemSchema()},
			},
		},
	}
}

func datasourceIllumioConsoleAPIKeysRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, "illumio-core_console_api_keys")
	if diags.HasError() {
		return diags
	}

	params := map[string]string{"type": d.Get("type").(string), "max_results": strconv.Itoa(consoleAPIKeyPageSize)}
	for _, key := range []string{"state", "name", "username", "role_id"} {
		if v := d.Get(key).(string); v != "" {
			params[key] = v
		}
	}

	// Results are paged; the token must travel with the same filters.
	items := []interface{}{}
	for {
		_, data, err := console.Get("/api_keys", &params)
		if err != nil {
			return diag.FromErr(fmt.Errorf("listing Console API keys: %w", err))
		}
		page := data.S("api_keys").Children()
		for _, key := range page {
			items = append(items, flattenConsoleAPIKey(key))
		}
		next := gabsString(data, "next_page_token")
		if next == "" || len(page) == 0 {
			break
		}
		params["page_token"] = next
	}

	delete(params, "page_token")
	d.SetId(fmt.Sprintf("%v", hashcode(fmt.Sprintf("console/api_keys?%v", params))))
	d.Set("items", items)
	return nil
}

func datasourceIllumioConsoleUserAPIKeys() *schema.Resource {
	return &schema.Resource{
		ReadContext:   datasourceIllumioConsoleUserAPIKeysRead,
		SchemaVersion: 1,
		Description: "Represents the API keys of one Illumio Console user, without their secrets. " +
			"Requires `console_host` on the provider.",
		Schema: map[string]*schema.Schema{
			"user_id": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty),
				Description:      "ID of the user",
			},
			"items": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "List of the user's API keys",
				Elem:        &schema.Resource{Schema: consoleAPIKeyItemSchema()},
			},
		},
	}
}

func datasourceIllumioConsoleUserAPIKeysRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, "illumio-core_console_user_api_keys")
	if diags.HasError() {
		return diags
	}

	userID := d.Get("user_id").(string)
	_, data, err := console.Get(fmt.Sprintf("/users/%s/api_keys", userID), nil)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing API keys of Console user %s: %w", userID, err))
	}
	items := []interface{}{}
	for _, key := range data.S("api_keys").Children() {
		item := flattenConsoleAPIKey(key)
		item["account_type"] = "user"
		item["user_id"] = userID
		items = append(items, item)
	}
	d.SetId(userID)
	d.Set("items", items)
	return nil
}

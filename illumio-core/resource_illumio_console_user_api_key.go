// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"fmt"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/illumio/terraform-provider-illumio-core/models"
)

const consoleUserAPIKeyResourceName = "illumio-core_console_user_api_key"

func resourceIllumioConsoleUserAPIKey() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIllumioConsoleUserAPIKeyCreate,
		ReadContext:   resourceIllumioConsoleUserAPIKeyRead,
		UpdateContext: resourceIllumioConsoleUserAPIKeyUpdate,
		DeleteContext: resourceIllumioConsoleUserAPIKeyDelete,

		SchemaVersion: 1,
		Description: "Manages an API key of an Illumio Console user. The Console only lets a user create " +
			"and edit their own keys, so `user_id` must be the user the provider authenticates as, " +
			"found with the `illumio-core_console_api_keys` data source. The `secret` is returned once, " +
			"at creation, and kept in state as a sensitive value. Requires `console_host` on the provider.",

		Schema: map[string]*schema.Schema{
			"user_id": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty),
				Description:      "ID of the user the key belongs to: the user the provider's own key belongs to",
			},
			"name": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: nameValidation,
				Description:      "Name of the key",
			},
			"description": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Description",
			},
			"key_id": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "ID of the key; also the resource id",
			},
			"auth_username": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Username of the key: the `api_username` to authenticate with",
			},
			"secret": {
				Type:        schema.TypeString,
				Computed:    true,
				Sensitive:   true,
				Description: "Secret of the key. Returned only at creation; empty after import",
			},
			"created_at": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "When the key was created",
			},
			"last_login_time": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "When the key was last used to sign in",
			},
			"expires_in_seconds": {
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "Lifetime of the key; `-1` for a key that never expires",
			},
		},
		Importer: &schema.ResourceImporter{
			StateContext: func(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
				userID, keyID, err := consoleImportTwoPart(d.Id(), "user_id", "key_id")
				if err != nil {
					return nil, err
				}
				d.Set("user_id", userID)
				d.SetId(keyID)
				return []*schema.ResourceData{d}, nil
			},
		},
	}
}

func consoleUserAPIKeyPath(d *schema.ResourceData) string {
	return fmt.Sprintf("/users/%s/api_keys/%s", d.Get("user_id").(string), d.Id())
}

func resourceIllumioConsoleUserAPIKeyCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, consoleUserAPIKeyResourceName)
	if diags.HasError() {
		return diags
	}

	userID := d.Get("user_id").(string)
	key := &models.ConsoleUserAPIKey{Name: PtrTo(d.Get("name").(string))}
	if v := d.Get("description").(string); v != "" {
		key.Description = PtrTo(v)
	}

	_, data, err := console.Create(fmt.Sprintf("/users/%s/api_keys", userID), key)
	if err != nil {
		return diag.FromErr(fmt.Errorf("creating API key %s for Console user %s: %w", *key.Name, userID, err))
	}
	keyID := gabsString(data, "key_id")
	if keyID == "" {
		return diag.Errorf("[%s] the Console returned no key_id: %s", consoleUserAPIKeyResourceName, data.String())
	}
	d.SetId(keyID)
	d.Set("secret", gabsString(data, "secret"))

	return resourceIllumioConsoleUserAPIKeyRead(ctx, d, m)
}

func setConsoleUserAPIKeyState(data *gabs.Container, d *schema.ResourceData) {
	for _, key := range []string{"key_id", "name", "description", "auth_username", "created_at", "last_login_time"} {
		d.Set(key, gabsString(data, key))
	}
	d.Set("expires_in_seconds", gabsInt(data, "expires_in_seconds"))
}

func resourceIllumioConsoleUserAPIKeyRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, consoleUserAPIKeyResourceName)
	if diags.HasError() {
		return diags
	}

	_, data, err := console.Get(consoleUserAPIKeyPath(d), nil)
	if err != nil {
		return handleReadError(err, d, consoleUserAPIKeyResourceName)
	}
	setConsoleUserAPIKeyState(data, d)
	return nil
}

func resourceIllumioConsoleUserAPIKeyUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, consoleUserAPIKeyResourceName)
	if diags.HasError() {
		return diags
	}

	// Only name and description can change, and a field left out is kept.
	// Both are sent so that a description cleared in the configuration is
	// cleared in the Console too.
	key := &models.ConsoleUserAPIKey{
		Name:        PtrTo(d.Get("name").(string)),
		Description: PtrTo(d.Get("description").(string)),
	}
	if _, err := console.Update(consoleUserAPIKeyPath(d), key); err != nil {
		return diag.FromErr(fmt.Errorf("updating Console user API key %s: %w", d.Id(), err))
	}
	return resourceIllumioConsoleUserAPIKeyRead(ctx, d, m)
}

func resourceIllumioConsoleUserAPIKeyDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, consoleUserAPIKeyResourceName)
	if diags.HasError() {
		return diags
	}

	_, err := console.Delete(consoleUserAPIKeyPath(d))
	if err := consoleDeleted(err); err != nil {
		return diag.FromErr(fmt.Errorf("removing Console user API key %s: %w", d.Id(), err))
	}
	d.SetId("")
	return nil
}

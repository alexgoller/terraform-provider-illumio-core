// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"fmt"
	"net/url"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/illumio/terraform-provider-illumio-core/models"
)

const consoleServiceAccountAPIKeyResourceName = "illumio-core_console_service_account_api_key"

func resourceIllumioConsoleServiceAccountAPIKey() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIllumioConsoleServiceAccountAPIKeyCreate,
		ReadContext:   resourceIllumioConsoleServiceAccountAPIKeyRead,
		DeleteContext: resourceIllumioConsoleServiceAccountAPIKeyDelete,

		SchemaVersion: 1,
		Description: "Manages an additional API key of an Illumio Console service account, for key rotation: " +
			"a service account may hold two unexpired keys at a time, so a new one can be issued before the " +
			"old one is removed. The `secret` is returned once, at creation, and kept in state as a sensitive " +
			"value. A key has no mutable fields; any change recreates it. Requires `console_host` on the provider.",

		Schema: map[string]*schema.Schema{
			"service_account_id": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty),
				Description:      "ID of the service account the key belongs to",
			},
			"expires_in_seconds": {
				Type:             schema.TypeInt,
				Optional:         true,
				Computed:         true,
				ForceNew:         true,
				ValidateDiagFunc: keyLifetime,
				Description: "Lifetime of the key: `-1` for a key that never expires, or 1 to 2147483647 seconds. " +
					"Bounded by the tenant's `max_expiration_in_seconds` setting, which is the default",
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
			"state": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "`active` or `expired`",
			},
		},
		Importer: &schema.ResourceImporter{
			StateContext: func(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
				accountID, keyID, err := consoleImportTwoPart(d.Id(), "service_account_id", "key_id")
				if err != nil {
					return nil, err
				}
				d.Set("service_account_id", accountID)
				d.SetId(keyID)
				return []*schema.ResourceData{d}, nil
			},
		},
	}
}

func resourceIllumioConsoleServiceAccountAPIKeyCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, consoleServiceAccountAPIKeyResourceName)
	if diags.HasError() {
		return diags
	}

	accountID := d.Get("service_account_id").(string)
	key := &models.ConsoleServiceAccountAPIKey{ServiceAccountID: accountID}
	// Zero is not a valid lifetime, so GetOk's zero check means "configured".
	if v, ok := d.GetOk("expires_in_seconds"); ok {
		key.ExpiresInSeconds = PtrTo(v.(int))
	}

	_, data, err := console.Create(fmt.Sprintf("/service_accounts/%s/api_keys", accountID), key)
	if err != nil {
		return diag.FromErr(fmt.Errorf("creating an API key for Console service account %s: %w", accountID, err))
	}
	keyID := gabsString(data, "key_id")
	if keyID == "" {
		return diag.Errorf("[%s] the Console returned no key_id: %s", consoleServiceAccountAPIKeyResourceName, data.String())
	}
	d.SetId(keyID)
	d.Set("key_id", keyID)
	d.Set("auth_username", gabsString(data, "auth_username"))
	d.Set("secret", gabsString(data, "secret"))

	return resourceIllumioConsoleServiceAccountAPIKeyRead(ctx, d, m)
}

// findConsoleServiceAccountKey returns the key with keyID from a service
// account's api_keys, or nil when the account no longer lists it.
func findConsoleServiceAccountKey(account *gabs.Container, keyID string) *gabs.Container {
	for _, key := range account.S("api_keys").Children() {
		if gabsString(key, "key_id") == keyID {
			return key
		}
	}
	return nil
}

func resourceIllumioConsoleServiceAccountAPIKeyRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, consoleServiceAccountAPIKeyResourceName)
	if diags.HasError() {
		return diags
	}

	accountID := d.Get("service_account_id").(string)
	_, account, err := console.Get("/service_accounts/"+accountID, nil)
	if err != nil {
		return handleReadError(err, d, consoleServiceAccountAPIKeyResourceName)
	}

	// Keys have no endpoint of their own; they are listed on the account. A
	// key that is gone from the listing was removed, so it leaves state.
	key := findConsoleServiceAccountKey(account, d.Id())
	if key == nil {
		d.SetId("")
		return nil
	}
	d.Set("key_id", d.Id())
	d.Set("auth_username", gabsString(key, "auth_username"))
	d.Set("created_at", gabsString(key, "created_at"))
	d.Set("state", gabsString(key, "state"))
	d.Set("expires_in_seconds", gabsInt(key, "expires_in_seconds"))
	return nil
}

func resourceIllumioConsoleServiceAccountAPIKeyDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, consoleServiceAccountAPIKeyResourceName)
	if diags.HasError() {
		return diags
	}

	accountID := d.Get("service_account_id").(string)
	// The endpoint takes the ids to remove as a query parameter.
	endpoint := fmt.Sprintf("/service_accounts/%s/api_keys?key_ids=%s", accountID, url.QueryEscape(d.Id()))
	_, err := console.Delete(endpoint)
	if err := consoleDeleted(err); err != nil {
		return diag.FromErr(fmt.Errorf("removing API key %s of Console service account %s: %w", d.Id(), accountID, err))
	}
	d.SetId("")
	return nil
}

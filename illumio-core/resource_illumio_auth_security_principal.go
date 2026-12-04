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

const authSecurityPrincipalResourceName = "illumio-core_auth_security_principal"

// An auth security principal is the org-level identity permissions are granted
// to: a user (by username) or a group from the identity provider (by the group
// name it sends). Service accounts appear here too, read only.
func resourceIllumioAuthSecurityPrincipal() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIllumioAuthSecurityPrincipalCreate,
		ReadContext:   resourceIllumioAuthSecurityPrincipalRead,
		UpdateContext: resourceIllumioAuthSecurityPrincipalUpdate,
		DeleteContext: resourceIllumioAuthSecurityPrincipalDelete,

		SchemaVersion: 1,
		Description: "Manages an auth security principal of the PCE (`/orgs/{org}/auth_security_principals`): the " +
			"identity permissions are granted to. A `user` principal names a PCE user by username, a `group` " +
			"principal names a group the identity provider sends. Grant roles with `illumio-core_permission`. On " +
			"illumio.ai tenants identities are managed in the Console instead (`illumio-core_console_user`).",

		Schema: map[string]*schema.Schema{
			"href": {Type: schema.TypeString, Computed: true, Description: "URI of the principal"},
			"type": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{"user", "group"}, false)),
				Description:      "`user` or `group`",
			},
			"name": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty),
				Description:      "Username (an email address) of the user, or the group name the identity provider sends",
			},
			"display_name": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: "Display name; defaults to the name",
			},
			"access_restriction_href": {
				Type:             schema.TypeString,
				Optional:         true,
				ValidateDiagFunc: isAccessRestrictionHref,
				Description:      "URI of an access restriction applied to this principal's sessions and keys",
			},
		},
		Importer: &schema.ResourceImporter{StateContext: schema.ImportStatePassthroughContext},
	}
}

func authSecurityPrincipalsEndpoint(orgID int) string {
	return fmt.Sprintf("/orgs/%d/auth_security_principals", orgID)
}

func expandAuthSecurityPrincipal(d *schema.ResourceData, create bool) *models.AuthSecurityPrincipal {
	p := &models.AuthSecurityPrincipal{
		Name:              d.Get("name").(string),
		DisplayName:       d.Get("display_name").(string),
		AccessRestriction: hrefOrNil(d.Get("access_restriction_href").(string)),
	}
	if create {
		p.Type = d.Get("type").(string)
		if p.DisplayName == "" {
			p.DisplayName = p.Name
		}
	}
	return p
}

func flattenAuthSecurityPrincipal(data *gabs.Container) map[string]interface{} {
	return map[string]interface{}{
		"href":                    gabsString(data, "href"),
		"type":                    gabsString(data, "type"),
		"name":                    gabsString(data, "name"),
		"display_name":            gabsString(data, "display_name"),
		"access_restriction_href": gabsString(data, "access_restriction", "href"),
	}
}

func resourceIllumioAuthSecurityPrincipalCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	_, data, err := c.Create(authSecurityPrincipalsEndpoint(c.OrgID), expandAuthSecurityPrincipal(d, true))
	if err != nil {
		return diag.FromErr(fmt.Errorf("creating auth security principal %s: %w", d.Get("name"), err))
	}
	href := gabsString(data, "href")
	if href == "" {
		return diag.Errorf("[%s] the PCE returned no href", authSecurityPrincipalResourceName)
	}
	d.SetId(href)
	return resourceIllumioAuthSecurityPrincipalRead(ctx, d, m)
}

func resourceIllumioAuthSecurityPrincipalRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	_, data, err := c.Get(d.Id(), nil)
	if err != nil {
		return handleReadError(err, d, authSecurityPrincipalResourceName)
	}
	for key, value := range flattenAuthSecurityPrincipal(data) {
		d.Set(key, value)
	}
	return nil
}

func resourceIllumioAuthSecurityPrincipalUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	if _, err := c.Update(d.Id(), expandAuthSecurityPrincipal(d, false)); err != nil {
		return diag.FromErr(fmt.Errorf("updating auth security principal %s: %w", d.Id(), err))
	}
	return resourceIllumioAuthSecurityPrincipalRead(ctx, d, m)
}

func resourceIllumioAuthSecurityPrincipalDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	if _, err := c.Delete(d.Id()); err != nil {
		return diag.FromErr(fmt.Errorf("deleting auth security principal %s: %w", d.Id(), err))
	}
	d.SetId("")
	return nil
}

var authSecurityPrincipalKind = pceObjectKind{
	singular: "auth_security_principal", plural: "auth_security_principals",
	collection:    "/orgs/%d/auth_security_principals",
	noun:          "auth security principal",
	selectors:     []string{"name"},
	filters:       []string{"type"},
	hrefValidator: isAuthSecurityPrincipalHref,
	schema: func() map[string]*schema.Schema {
		return map[string]*schema.Schema{
			"type":                    {Type: schema.TypeString, Computed: true, Description: "`user`, `group` or `service_account`"},
			"display_name":            {Type: schema.TypeString, Computed: true, Description: "Display name"},
			"access_restriction_href": {Type: schema.TypeString, Computed: true, Description: "URI of the access restriction applied, if any"},
		}
	},
	flatten: flattenAuthSecurityPrincipal,
}

// ---- permissions ----

const permissionResourceName = "illumio-core_permission"

func resourceIllumioPermission() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIllumioPermissionCreate,
		ReadContext:   resourceIllumioPermissionRead,
		UpdateContext: resourceIllumioPermissionUpdate,
		DeleteContext: resourceIllumioPermissionDelete,

		SchemaVersion: 1,
		Description: "Manages a permission of the PCE (`/orgs/{org}/permissions`): one role granted to one auth security " +
			"principal, globally or limited to a scope of labels and label groups. Role hrefs come from " +
			"`illumio-core_roles`. On illumio.ai tenants roles are granted in the Console instead.",

		Schema: map[string]*schema.Schema{
			"href": {Type: schema.TypeString, Computed: true, Description: "URI of the permission"},
			"role_href": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: isRoleHref,
				Description:      "URI of the role, e.g. `/orgs/1/roles/ruleset_manager`",
			},
			"auth_security_principal_href": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: isAuthSecurityPrincipalHref,
				Description:      "URI of the principal the role is granted to",
			},
			"scope": permissionScopeSchema(),
		},
		Importer: &schema.ResourceImporter{StateContext: schema.ImportStatePassthroughContext},
	}
}

func expandPermission(d *schema.ResourceData) *models.Permission {
	return &models.Permission{
		Role:                  models.Href{Href: d.Get("role_href").(string)},
		AuthSecurityPrincipal: models.Href{Href: d.Get("auth_security_principal_href").(string)},
		Scope:                 expandPermissionScope(d.Get("scope")),
	}
}

func flattenPermission(data *gabs.Container) map[string]interface{} {
	return map[string]interface{}{
		"href":                         gabsString(data, "href"),
		"role_href":                    gabsString(data, "role", "href"),
		"auth_security_principal_href": gabsString(data, "auth_security_principal", "href"),
		"scope":                        flattenPermissionScope(data.S("scope")),
	}
}

func resourceIllumioPermissionCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	_, data, err := c.Create(fmt.Sprintf("/orgs/%d/permissions", c.OrgID), expandPermission(d))
	if err != nil {
		return diag.FromErr(fmt.Errorf("granting %s to %s: %w", d.Get("role_href"), d.Get("auth_security_principal_href"), err))
	}
	href := gabsString(data, "href")
	if href == "" {
		return diag.Errorf("[%s] the PCE returned no href", permissionResourceName)
	}
	d.SetId(href)
	return resourceIllumioPermissionRead(ctx, d, m)
}

func resourceIllumioPermissionRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	_, data, err := c.Get(d.Id(), nil)
	if err != nil {
		return handleReadError(err, d, permissionResourceName)
	}
	for key, value := range flattenPermission(data) {
		d.Set(key, value)
	}
	return nil
}

func resourceIllumioPermissionUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	if _, err := c.Update(d.Id(), expandPermission(d)); err != nil {
		return diag.FromErr(fmt.Errorf("updating permission %s: %w", d.Id(), err))
	}
	return resourceIllumioPermissionRead(ctx, d, m)
}

func resourceIllumioPermissionDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	if _, err := c.Delete(d.Id()); err != nil {
		return diag.FromErr(fmt.Errorf("revoking permission %s: %w", d.Id(), err))
	}
	d.SetId("")
	return nil
}

func datasourceIllumioPermissions() *schema.Resource {
	return &schema.Resource{
		ReadContext:   datasourceIllumioPermissionsRead,
		SchemaVersion: 1,
		Description:   "Represents the permissions of the PCE organization, optionally filtered by principal, role or scope.",
		Schema: map[string]*schema.Schema{
			"auth_security_principal": {Type: schema.TypeString, Optional: true, Description: "URI of a principal to filter by"},
			"role":                    {Type: schema.TypeString, Optional: true, Description: "URI of a role to filter by"},
			"scope":                   {Type: schema.TypeString, Optional: true, Description: "Scope to filter by, as the API encodes it"},
			"items": {
				Type: schema.TypeList, Computed: true, Description: "List of permissions",
				Elem: &schema.Resource{Schema: map[string]*schema.Schema{
					"href":                         {Type: schema.TypeString, Computed: true, Description: "URI of the permission"},
					"role_href":                    {Type: schema.TypeString, Computed: true, Description: "URI of the role"},
					"auth_security_principal_href": {Type: schema.TypeString, Computed: true, Description: "URI of the principal"},
					"scope":                        permissionScopeComputedSchema(),
				}},
			},
		},
	}
}

func datasourceIllumioPermissionsRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	params := resourceDataToMap(d, []string{"auth_security_principal", "role", "scope"})
	endpoint := fmt.Sprintf("/orgs/%d/permissions", c.OrgID)
	_, data, err := c.Get(endpoint, &params)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing permissions: %w", err))
	}
	items := []interface{}{}
	for _, p := range data.Children() {
		items = append(items, flattenPermission(p))
	}
	d.SetId(fmt.Sprintf("%v", hashcode(endpoint+paramsString(params))))
	d.Set("items", items)
	return nil
}

func datasourceIllumioRoles() *schema.Resource {
	return &schema.Resource{
		ReadContext:   datasourceIllumioRolesRead,
		SchemaVersion: 1,
		Description:   "Represents the roles of the PCE organization (`/orgs/{org}/roles`), as hrefs to grant with `illumio-core_permission`.",
		Schema: map[string]*schema.Schema{
			"items": {
				Type: schema.TypeList, Computed: true, Description: "List of roles",
				Elem: &schema.Resource{Schema: map[string]*schema.Schema{
					"href": {Type: schema.TypeString, Computed: true, Description: "URI of the role"},
					"name": {Type: schema.TypeString, Computed: true, Description: "Name of the role, the last part of the href"},
				}},
			},
			"hrefs": {Type: schema.TypeMap, Computed: true, Elem: &schema.Schema{Type: schema.TypeString}, Description: "Role hrefs by name"},
		},
	}
}

func datasourceIllumioRolesRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	endpoint := fmt.Sprintf("/orgs/%d/roles", c.OrgID)
	_, data, err := c.Get(endpoint, nil)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing roles: %w", err))
	}
	items := []interface{}{}
	byName := map[string]interface{}{}
	for _, r := range data.Children() {
		href := gabsString(r, "href")
		name := href[len(endpoint)+1:]
		items = append(items, map[string]interface{}{"href": href, "name": name})
		byName[name] = href
	}
	d.SetId(endpoint)
	d.Set("items", items)
	d.Set("hrefs", byName)
	return nil
}

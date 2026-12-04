// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"fmt"
	"regexp"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/illumio/terraform-provider-illumio-core/models"
)

const pceAccessRestrictionResourceName = "illumio-core_access_restriction"

func resourceIllumioPCEAccessRestriction() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIllumioPCEAccessRestrictionCreate,
		ReadContext:   resourceIllumioPCEAccessRestrictionRead,
		UpdateContext: resourceIllumioPCEAccessRestrictionUpdate,
		DeleteContext: resourceIllumioPCEAccessRestrictionDelete,

		SchemaVersion: 1,
		Description: "Manages an access restriction of the PCE (`/orgs/{org}/access_restrictions`): a named list of IP " +
			"addresses and CIDR blocks that principals and service accounts referencing it may connect from. On " +
			"illumio.ai tenants use `illumio-core_console_access_restriction`.",

		Schema: map[string]*schema.Schema{
			"href": {Type: schema.TypeString, Computed: true, Description: "URI of the access restriction"},
			"name": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: nameValidation,
				Description:      "Name of the access restriction",
			},
			"description": {Type: schema.TypeString, Optional: true, Description: "Description"},
			"ips": {
				Type:        schema.TypeSet,
				Required:    true,
				MinItems:    1,
				Elem:        &schema.Schema{Type: schema.TypeString, ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty)},
				Description: "IPv4 or IPv6 addresses or CIDR blocks access is restricted to",
			},
			"enforcement_exclusions": {
				Type:     schema.TypeSet,
				Optional: true,
				Elem: &schema.Schema{Type: schema.TypeString,
					ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice(consoleEnforcementExclusions, false))},
				Description: "What the restriction is not enforced on: `user_sessions`, `api_keys` or both",
			},
			"created_at": {Type: schema.TypeString, Computed: true, Description: "When it was created"},
			"updated_at": {Type: schema.TypeString, Computed: true, Description: "When it was last changed"},
		},
		Importer: &schema.ResourceImporter{StateContext: schema.ImportStatePassthroughContext},
	}
}

func expandPCEAccessRestriction(d *schema.ResourceData) *models.PCEAccessRestriction {
	return &models.PCEAccessRestriction{
		Name:                  d.Get("name").(string),
		Description:           d.Get("description").(string),
		IPs:                   setToStrings(d.Get("ips")),
		EnforcementExclusions: setToStrings(d.Get("enforcement_exclusions")),
	}
}

func flattenPCEAccessRestriction(data *gabs.Container) map[string]interface{} {
	return map[string]interface{}{
		"href":                   gabsString(data, "href"),
		"name":                   gabsString(data, "name"),
		"description":            gabsString(data, "description"),
		"ips":                    gabsStrings(data, "ips"),
		"enforcement_exclusions": gabsStrings(data, "enforcement_exclusions"),
		"created_at":             gabsString(data, "created_at"),
		"updated_at":             gabsString(data, "updated_at"),
	}
}

func resourceIllumioPCEAccessRestrictionCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	_, data, err := c.Create(fmt.Sprintf("/orgs/%d/access_restrictions", c.OrgID), expandPCEAccessRestriction(d))
	if err != nil {
		return diag.FromErr(fmt.Errorf("creating access restriction %s: %w", d.Get("name"), err))
	}
	href := gabsString(data, "href")
	if href == "" {
		return diag.Errorf("[%s] the PCE returned no href", pceAccessRestrictionResourceName)
	}
	d.SetId(href)
	return resourceIllumioPCEAccessRestrictionRead(ctx, d, m)
}

func resourceIllumioPCEAccessRestrictionRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	_, data, err := c.Get(d.Id(), nil)
	if err != nil {
		return handleReadError(err, d, pceAccessRestrictionResourceName)
	}
	for key, value := range flattenPCEAccessRestriction(data) {
		d.Set(key, value)
	}
	return nil
}

func resourceIllumioPCEAccessRestrictionUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	if _, err := c.Update(d.Id(), expandPCEAccessRestriction(d)); err != nil {
		return diag.FromErr(fmt.Errorf("updating access restriction %s: %w", d.Id(), err))
	}
	return resourceIllumioPCEAccessRestrictionRead(ctx, d, m)
}

func resourceIllumioPCEAccessRestrictionDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	if _, err := c.Delete(d.Id()); err != nil {
		return diag.FromErr(fmt.Errorf("deleting access restriction %s: %w", d.Id(), err))
	}
	d.SetId("")
	return nil
}

var pceAccessRestrictionKind = pceObjectKind{
	singular: "access_restriction", plural: "access_restrictions",
	collection:    "/orgs/%d/access_restrictions",
	noun:          "access restriction",
	selectors:     []string{"name"},
	hrefValidator: isAccessRestrictionHref,
	schema: func() map[string]*schema.Schema {
		return map[string]*schema.Schema{
			"description":            {Type: schema.TypeString, Computed: true, Description: "Description"},
			"ips":                    {Type: schema.TypeList, Computed: true, Elem: &schema.Schema{Type: schema.TypeString}, Description: "Addresses and CIDR blocks"},
			"enforcement_exclusions": {Type: schema.TypeList, Computed: true, Elem: &schema.Schema{Type: schema.TypeString}, Description: "What it is not enforced on"},
			"created_at":             {Type: schema.TypeString, Computed: true, Description: "When it was created"},
			"updated_at":             {Type: schema.TypeString, Computed: true, Description: "When it was last changed"},
		}
	},
	flatten: flattenPCEAccessRestriction,
}

// ---- Active Directory security principals ----

const securityPrincipalResourceName = "illumio-core_security_principal"

var regexpSID = regexp.MustCompile(`^S-1-[0-9]+(-[0-9]+)+$`)

var isSecurityPrincipalHref = generateHrefValidationFunction("security_principals/S-[0-9-]+", "Security Principal")

func resourceIllumioSecurityPrincipal() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIllumioSecurityPrincipalCreate,
		ReadContext:   resourceIllumioSecurityPrincipalRead,
		UpdateContext: resourceIllumioSecurityPrincipalUpdate,
		DeleteContext: resourceIllumioSecurityPrincipalDelete,

		SchemaVersion: 1,
		Description: "Manages an Active Directory security principal of the PCE (`/orgs/{org}/security_principals`): a " +
			"group or user by SID that adaptive user segmentation rules can name as a consumer.",

		Schema: map[string]*schema.Schema{
			"href": {Type: schema.TypeString, Computed: true, Description: "URI of the security principal"},
			"sid": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringMatch(regexpSID, "must be an Active Directory SID such as S-1-5-21-...")),
				Description:      "Active Directory SID",
			},
			"name": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: nameValidation,
				Description:      "Name of the group or user",
			},
			"description":     {Type: schema.TypeString, Optional: true, Description: "Description"},
			"deleted":         {Type: schema.TypeBool, Computed: true, Description: "Whether the PCE has marked it deleted"},
			"used_by_ruleset": {Type: schema.TypeBool, Computed: true, Description: "Whether a rule set names it"},
			"created_at":      {Type: schema.TypeString, Computed: true, Description: "When it was created"},
			"updated_at":      {Type: schema.TypeString, Computed: true, Description: "When it was last changed"},
		},
		Importer: &schema.ResourceImporter{StateContext: schema.ImportStatePassthroughContext},
	}
}

func flattenSecurityPrincipal(data *gabs.Container) map[string]interface{} {
	return map[string]interface{}{
		"href":            gabsString(data, "href"),
		"sid":             gabsString(data, "sid"),
		"name":            gabsString(data, "name"),
		"description":     gabsString(data, "description"),
		"deleted":         gabsBool(data, "deleted"),
		"used_by_ruleset": gabsBool(data, "used_by_ruleset"),
		"created_at":      gabsString(data, "created_at"),
		"updated_at":      gabsString(data, "updated_at"),
	}
}

func resourceIllumioSecurityPrincipalCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	sp := &models.SecurityPrincipal{SID: d.Get("sid").(string), Name: d.Get("name").(string), Description: d.Get("description").(string)}
	_, data, err := c.Create(fmt.Sprintf("/orgs/%d/security_principals", c.OrgID), sp)
	if err != nil {
		return diag.FromErr(fmt.Errorf("creating security principal %s: %w", sp.Name, err))
	}
	href := gabsString(data, "href")
	if href == "" {
		return diag.Errorf("[%s] the PCE returned no href", securityPrincipalResourceName)
	}
	d.SetId(href)
	return resourceIllumioSecurityPrincipalRead(ctx, d, m)
}

func resourceIllumioSecurityPrincipalRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	_, data, err := c.Get(d.Id(), nil)
	if err != nil {
		return handleReadError(err, d, securityPrincipalResourceName)
	}
	if gabsBool(data, "deleted") {
		d.SetId("")
		return nil
	}
	for key, value := range flattenSecurityPrincipal(data) {
		d.Set(key, value)
	}
	return nil
}

func resourceIllumioSecurityPrincipalUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	sp := &models.SecurityPrincipal{Name: d.Get("name").(string), Description: d.Get("description").(string)}
	if _, err := c.Update(d.Id(), sp); err != nil {
		return diag.FromErr(fmt.Errorf("updating security principal %s: %w", d.Id(), err))
	}
	return resourceIllumioSecurityPrincipalRead(ctx, d, m)
}

func resourceIllumioSecurityPrincipalDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	if _, err := c.Delete(d.Id()); err != nil {
		return diag.FromErr(fmt.Errorf("deleting security principal %s: %w", d.Id(), err))
	}
	d.SetId("")
	return nil
}

var securityPrincipalKind = pceObjectKind{
	singular: "security_principal", plural: "security_principals",
	collection:    "/orgs/%d/security_principals",
	noun:          "security principal",
	selectors:     []string{"sid", "name"},
	filters:       []string{"max_results"},
	hrefValidator: isSecurityPrincipalHref,
	schema: func() map[string]*schema.Schema {
		return map[string]*schema.Schema{
			"description":     {Type: schema.TypeString, Computed: true, Description: "Description"},
			"deleted":         {Type: schema.TypeBool, Computed: true, Description: "Whether the PCE has marked it deleted"},
			"used_by_ruleset": {Type: schema.TypeBool, Computed: true, Description: "Whether a rule set names it"},
			"created_at":      {Type: schema.TypeString, Computed: true, Description: "When it was created"},
			"updated_at":      {Type: schema.TypeString, Computed: true, Description: "When it was last changed"},
		}
	},
	flatten: flattenSecurityPrincipal,
}

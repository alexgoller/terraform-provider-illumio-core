// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"fmt"
	"strings"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/illumio/terraform-provider-illumio-core/client"
)

// Data sources for the Console objects that are referenced from elsewhere:
// external groups, service accounts and access restrictions. Each comes in a
// singular form, looked up by id or by its natural identifier, and a plural
// form that lists everything. One description of the object's attributes
// serves both.

// consoleObjectKind describes one object type well enough to build both data
// sources from it.
type consoleObjectKind struct {
	// singular and plural are the data source suffixes.
	singular, plural string
	path, listKey    string
	noun             string
	// selectors are the fields, besides id, the singular form can look up
	// by, in the order they are tried.
	selectors []string
	schema    func() map[string]*schema.Schema
	flatten   func(*gabs.Container) map[string]interface{}
}

func (k consoleObjectKind) dataSourceOne() *schema.Resource {
	s := map[string]*schema.Schema{}
	for key, v := range k.schema() {
		s[key] = v
	}
	s["id"] = &schema.Schema{
		Type: schema.TypeString, Optional: true, Computed: true,
		Description:  fmt.Sprintf("ID of the %s", k.noun),
		ExactlyOneOf: append([]string{"id"}, k.selectors...),
	}
	for _, sel := range k.selectors {
		s[sel] = &schema.Schema{
			Type: schema.TypeString, Optional: true, Computed: true,
			Description: fmt.Sprintf("%s of the %s, matched ignoring case", strings.ToUpper(sel[:1])+strings.ReplaceAll(sel[1:], "_", " "), k.noun),
		}
	}
	return &schema.Resource{
		ReadContext:   k.readOne,
		SchemaVersion: 1,
		Description: fmt.Sprintf("Represents one %s of the Illumio Console, found by `id` or by `%s`. "+
			"Requires `console_host` on the provider.", k.noun, strings.Join(k.selectors, "` / `")),
		Schema: s,
	}
}

func (k consoleObjectKind) dataSourceMany() *schema.Resource {
	itemSchema := k.schema()
	itemSchema["id"] = &schema.Schema{Type: schema.TypeString, Computed: true, Description: fmt.Sprintf("ID of the %s", k.noun)}
	for _, sel := range k.selectors {
		if _, ok := itemSchema[sel]; !ok {
			itemSchema[sel] = &schema.Schema{Type: schema.TypeString, Computed: true}
		}
	}
	return &schema.Resource{
		ReadContext:   k.readMany,
		SchemaVersion: 1,
		Description:   fmt.Sprintf("Represents every %s of the Illumio Console. Requires `console_host` on the provider.", k.noun),
		Schema: map[string]*schema.Schema{
			"items": {
				Type: schema.TypeList, Computed: true,
				Description: fmt.Sprintf("List of %ss", k.noun),
				Elem:        &schema.Resource{Schema: itemSchema},
			},
		},
	}
}

func (k consoleObjectKind) readOne(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, "illumio-core_console_"+k.singular)
	if diags.HasError() {
		return diags
	}

	var object *gabs.Container
	if id := d.Get("id").(string); id != "" {
		_, data, err := console.Get(fmt.Sprintf("%s/%s", k.path, id), nil)
		if err != nil {
			if client.IsNotFound(err) {
				return diag.FromErr(fmt.Errorf("no Console %s has id %q", k.noun, id))
			}
			return diag.FromErr(fmt.Errorf("reading Console %s %s: %w", k.noun, id, err))
		}
		object = data
	} else {
		_, data, err := console.Get(k.path, nil)
		if err != nil {
			return diag.FromErr(fmt.Errorf("listing Console %ss: %w", k.noun, err))
		}
		for _, sel := range k.selectors {
			value := d.Get(sel).(string)
			if value == "" {
				continue
			}
			object, err = exactlyOneConsoleObject(data.S(k.listKey), sel, value, k.noun)
			if err != nil {
				return diag.FromErr(err)
			}
			break
		}
	}

	d.SetId(gabsString(object, "id"))
	for key, value := range k.flatten(object) {
		d.Set(key, value)
	}
	return nil
}

func (k consoleObjectKind) readMany(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, "illumio-core_console_"+k.plural)
	if diags.HasError() {
		return diags
	}

	_, data, err := console.Get(k.path, nil)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing Console %ss: %w", k.noun, err))
	}
	items := []interface{}{}
	for _, object := range data.S(k.listKey).Children() {
		items = append(items, k.flatten(object))
	}
	d.SetId(fmt.Sprintf("%v", hashcode("console"+k.path)))
	d.Set("items", items)
	return nil
}

// exactlyOneConsoleObject picks the object whose field equals value ignoring
// case, and otherwise says which values exist.
func exactlyOneConsoleObject(list *gabs.Container, field, value, noun string) (*gabs.Container, error) {
	var matched []*gabs.Container
	var seen []string
	for _, object := range list.Children() {
		have := gabsString(object, field)
		if have != "" {
			seen = append(seen, have)
		}
		if strings.EqualFold(have, value) {
			matched = append(matched, object)
		}
	}
	switch len(matched) {
	case 1:
		return matched[0], nil
	case 0:
		return nil, fmt.Errorf("no Console %s has %s %q%s", noun, field, value, suggestionText(seen))
	default:
		return nil, fmt.Errorf("%d Console %ss have %s %q; use id to name one exactly", len(matched), noun, field, value)
	}
}

// flattenConsoleActor reads a created_by / updated_by object.
func flattenConsoleActor(data *gabs.Container, key string) []interface{} {
	actor := data.S(key)
	if actor == nil || actor.Data() == nil {
		return []interface{}{}
	}
	return []interface{}{map[string]interface{}{
		"id":    gabsString(actor, "id"),
		"name":  gabsString(actor, "name"),
		"type":  gabsString(actor, "type"),
		"email": gabsString(actor, "email"),
	}}
}

func consoleActorSchema(description string) *schema.Schema {
	return &schema.Schema{
		Type: schema.TypeList, Computed: true, Description: description,
		Elem: &schema.Resource{Schema: map[string]*schema.Schema{
			"id":    {Type: schema.TypeString, Computed: true, Description: "ID of the actor; absent for the system"},
			"name":  {Type: schema.TypeString, Computed: true, Description: "Name of the actor"},
			"type":  {Type: schema.TypeString, Computed: true, Description: "`user`, `service_account` or `system`"},
			"email": {Type: schema.TypeString, Computed: true, Description: "Email of the actor, for a user"},
		}},
	}
}

// --- external groups ---

var consoleExternalGroupKind = consoleObjectKind{
	singular: "external_group", plural: "external_groups",
	path: "/external_groups", listKey: "external_groups",
	noun:      "external group",
	selectors: []string{"name", "claim"},
	schema: func() map[string]*schema.Schema {
		return map[string]*schema.Schema{
			"roles_and_scopes": consoleRolesAndScopesComputedSchema(),
			"created_by":       consoleActorSchema("Who created the group"),
			"updated_by":       consoleActorSchema("Who last changed the group"),
		}
	},
	flatten: func(g *gabs.Container) map[string]interface{} {
		return map[string]interface{}{
			"id":               gabsString(g, "id"),
			"name":             gabsString(g, "name"),
			"claim":            gabsString(g, "claim"),
			"roles_and_scopes": flattenConsoleRolesAndScopes(g.S("roles_and_scopes")),
			"created_by":       flattenConsoleActor(g, "created_by"),
			"updated_by":       flattenConsoleActor(g, "updated_by"),
		}
	},
}

// --- service accounts ---

func consoleServiceAccountKeySchema() *schema.Schema {
	return &schema.Schema{
		Type: schema.TypeList, Computed: true, Description: "API keys of the account, without their secrets",
		Elem: &schema.Resource{Schema: map[string]*schema.Schema{
			"key_id":             {Type: schema.TypeString, Computed: true, Description: "ID of the key"},
			"auth_username":      {Type: schema.TypeString, Computed: true, Description: "Username of the key"},
			"name":               {Type: schema.TypeString, Computed: true, Description: "Name of the key"},
			"created_at":         {Type: schema.TypeString, Computed: true, Description: "When the key was created"},
			"last_login_on":      {Type: schema.TypeString, Computed: true, Description: "When the key was last used"},
			"expires_in_seconds": {Type: schema.TypeInt, Computed: true, Description: "Lifetime of the key; `-1` for never"},
			"state":              {Type: schema.TypeString, Computed: true, Description: "`active` or `expired`"},
		}},
	}
}

func flattenConsoleServiceAccountKeys(account *gabs.Container) []interface{} {
	out := []interface{}{}
	for _, key := range account.S("api_keys").Children() {
		out = append(out, map[string]interface{}{
			"key_id":             gabsString(key, "key_id"),
			"auth_username":      gabsString(key, "auth_username"),
			"name":               gabsString(key, "name"),
			"created_at":         gabsString(key, "created_at"),
			"last_login_on":      gabsString(key, "last_login_on"),
			"expires_in_seconds": gabsInt(key, "expires_in_seconds"),
			"state":              gabsString(key, "state"),
		})
	}
	return out
}

var consoleServiceAccountKind = consoleObjectKind{
	singular: "service_account", plural: "service_accounts",
	path: "/service_accounts", listKey: "service_accounts",
	noun:      "service account",
	selectors: []string{"name"},
	schema: func() map[string]*schema.Schema {
		return map[string]*schema.Schema{
			"description":             {Type: schema.TypeString, Computed: true, Description: "Description"},
			"access_restriction_id":   {Type: schema.TypeString, Computed: true, Description: "ID of the access restriction applied, if any"},
			"access_restriction_name": {Type: schema.TypeString, Computed: true, Description: "Name of the access restriction applied, if any"},
			"roles_and_scopes":        consoleRolesAndScopesComputedSchema(),
			"api_keys":                consoleServiceAccountKeySchema(),
			"created_by":              consoleActorSchema("Who created the account"),
			"updated_by":              consoleActorSchema("Who last changed the account"),
		}
	},
	flatten: func(a *gabs.Container) map[string]interface{} {
		return map[string]interface{}{
			"id":                      gabsString(a, "id"),
			"name":                    gabsString(a, "name"),
			"description":             gabsString(a, "description"),
			"access_restriction_id":   gabsString(a, "access_restriction", "id"),
			"access_restriction_name": gabsString(a, "access_restriction", "name"),
			"roles_and_scopes":        flattenConsoleRolesAndScopes(a.S("roles_and_scopes")),
			"api_keys":                flattenConsoleServiceAccountKeys(a),
			"created_by":              flattenConsoleActor(a, "created_by"),
			"updated_by":              flattenConsoleActor(a, "updated_by"),
		}
	},
}

// --- access restrictions ---

var consoleAccessRestrictionKind = consoleObjectKind{
	singular: "access_restriction", plural: "access_restrictions",
	path: "/access_restrictions", listKey: "access_restrictions",
	noun:      "access restriction",
	selectors: []string{"name"},
	schema: func() map[string]*schema.Schema {
		return map[string]*schema.Schema{
			"description": {Type: schema.TypeString, Computed: true, Description: "Description"},
			"ips": {Type: schema.TypeList, Computed: true, Elem: &schema.Schema{Type: schema.TypeString},
				Description: "IP addresses and CIDR blocks access is restricted to"},
			"enforcement_exclusions": {Type: schema.TypeList, Computed: true, Elem: &schema.Schema{Type: schema.TypeString},
				Description: "What the restriction is not enforced on: `user_sessions`, `api_keys`"},
			"created_at": {Type: schema.TypeString, Computed: true, Description: "When it was created"},
			"updated_at": {Type: schema.TypeString, Computed: true, Description: "When it was last changed"},
			"created_by": consoleActorSchema("Who created it"),
			"updated_by": consoleActorSchema("Who last changed it"),
		}
	},
	flatten: func(a *gabs.Container) map[string]interface{} {
		return map[string]interface{}{
			"id":                     gabsString(a, "id"),
			"name":                   gabsString(a, "name"),
			"description":            gabsString(a, "description"),
			"ips":                    gabsStrings(a, "ips"),
			"enforcement_exclusions": gabsStrings(a, "enforcement_exclusions"),
			"created_at":             gabsString(a, "created_at"),
			"updated_at":             gabsString(a, "updated_at"),
			"created_by":             flattenConsoleActor(a, "created_by"),
			"updated_by":             flattenConsoleActor(a, "updated_by"),
		}
	},
}

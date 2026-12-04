// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/illumio/terraform-provider-illumio-core/models"
)

// Shared pieces of the PCE access management resources: the scope block a
// permission is limited to, and the permissions a service account carries.

var isRoleHref = generateHrefValidationFunction("roles/[a-z_]+", "Role")
var isAccessRestrictionHref = generateHrefValidationFunction("access_restrictions/[1-9][0-9]*", "Access Restriction")
var isAuthSecurityPrincipalHref = generateHrefValidationFunction("auth_security_principals/"+UUID_V4_REGEX, "Auth Security Principal")

// permissionScopeSchema is the scope set: each block names one label or one
// label group. No blocks means the permission is unscoped.
func permissionScopeSchema() *schema.Schema {
	return &schema.Schema{
		Type:        schema.TypeSet,
		Optional:    true,
		Description: "Labels and label groups the role is limited to; omit for an unscoped grant. Each block names one object",
		Elem: &schema.Resource{Schema: map[string]*schema.Schema{
			"label": {Type: schema.TypeList, Optional: true, MaxItems: 1, Description: "Href of a label",
				Elem: hrefSchemaRequired("Label", isLabelHref)},
			"label_group": {Type: schema.TypeList, Optional: true, MaxItems: 1, Description: "Href of a label group",
				Elem: hrefSchemaRequired("Label Group", isLabelGroupHref)},
		}},
	}
}

func permissionScopeComputedSchema() *schema.Schema {
	return &schema.Schema{
		Type: schema.TypeList, Computed: true, Description: "Labels and label groups the role is limited to",
		Elem: &schema.Resource{Schema: map[string]*schema.Schema{
			"label":       {Type: schema.TypeList, Computed: true, Elem: hrefSchemaComputed("Label", isLabelHref), Description: "Href of a label"},
			"label_group": {Type: schema.TypeList, Computed: true, Elem: hrefSchemaComputed("Label Group", isLabelGroupHref), Description: "Href of a label group"},
		}},
	}
}

func expandPermissionScope(v interface{}) []models.PermissionScope {
	out := []models.PermissionScope{}
	set, ok := v.(*schema.Set)
	if !ok {
		return out
	}
	for _, item := range set.List() {
		block := item.(map[string]interface{})
		entry := models.PermissionScope{}
		if labels, _ := block["label"].([]interface{}); len(labels) > 0 {
			entry.Label = &models.Href{Href: labels[0].(map[string]interface{})["href"].(string)}
		}
		if groups, _ := block["label_group"].([]interface{}); len(groups) > 0 {
			entry.LabelGroup = &models.Href{Href: groups[0].(map[string]interface{})["href"].(string)}
		}
		out = append(out, entry)
	}
	return out
}

func flattenPermissionScope(scope *gabs.Container) []interface{} {
	out := []interface{}{}
	for _, s := range scope.Children() {
		block := map[string]interface{}{"label": []interface{}{}, "label_group": []interface{}{}}
		if href := gabsString(s, "label", "href"); href != "" {
			block["label"] = []interface{}{map[string]interface{}{"href": href}}
		}
		if href := gabsString(s, "label_group", "href"); href != "" {
			block["label_group"] = []interface{}{map[string]interface{}{"href": href}}
		}
		out = append(out, block)
	}
	return out
}

// serviceAccountPermissionsSchema is the permissions set of a PCE service
// account: a role href with its scope.
func serviceAccountPermissionsSchema(required bool) *schema.Schema {
	s := &schema.Schema{
		Type:        schema.TypeSet,
		Description: "Roles the account holds, each with the scope it applies to",
		Elem: &schema.Resource{Schema: map[string]*schema.Schema{
			"role_href": {Type: schema.TypeString, Required: true, ValidateDiagFunc: isRoleHref, Description: "URI of the role, e.g. `/orgs/1/roles/ruleset_manager`"},
			"scope":     permissionScopeSchema(),
		}},
	}
	if required {
		s.Required = true
		s.MinItems = 1
	} else {
		s.Optional = true
	}
	return s
}

func serviceAccountPermissionsComputedSchema() *schema.Schema {
	return &schema.Schema{
		Type: schema.TypeList, Computed: true, Description: "Roles the account holds, each with its scope",
		Elem: &schema.Resource{Schema: map[string]*schema.Schema{
			"role_href": {Type: schema.TypeString, Computed: true, Description: "URI of the role"},
			"scope":     permissionScopeComputedSchema(),
		}},
	}
}

func expandServiceAccountPermissions(v interface{}) []models.ServiceAccountPermission {
	out := []models.ServiceAccountPermission{}
	set, ok := v.(*schema.Set)
	if !ok {
		return out
	}
	for _, item := range set.List() {
		block := item.(map[string]interface{})
		out = append(out, models.ServiceAccountPermission{
			Role:  models.Href{Href: block["role_href"].(string)},
			Scope: expandPermissionScope(block["scope"]),
		})
	}
	return out
}

func flattenServiceAccountPermissions(perms *gabs.Container) []interface{} {
	out := []interface{}{}
	for _, p := range perms.Children() {
		out = append(out, map[string]interface{}{
			"role_href": gabsString(p, "role", "href"),
			"scope":     flattenPermissionScope(p.S("scope")),
		})
	}
	return out
}

// hrefOrNil turns an optional href argument into the nullable object the
// PCE wants: {"href": ...} or null, which clears it.
func hrefOrNil(href string) *models.Href {
	if href == "" {
		return nil
	}
	return &models.Href{Href: href}
}

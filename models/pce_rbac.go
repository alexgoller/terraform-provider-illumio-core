// Copyright 2021 Illumio, Inc. All Rights Reserved.

package models

// The PCE's own access management (users, principals, permissions, service
// accounts, access restrictions, AD security principals). On illumio.ai
// tenants these moved to the Console; an on-prem PCE still manages them here.

// AuthSecurityPrincipal is an org-level identity: a user, a group from the
// identity provider, or (read only) a service account.
type AuthSecurityPrincipal struct {
	Type              string `json:"type,omitempty"`
	Name              string `json:"name,omitempty"`
	DisplayName       string `json:"display_name,omitempty"`
	AccessRestriction *Href  `json:"access_restriction"`
}

func (p *AuthSecurityPrincipal) ToMap() (map[string]interface{}, error) { return toMap(p) }

// PermissionScope is one entry of a permission's scope: a label or a label group.
type PermissionScope struct {
	Label      *Href `json:"label,omitempty"`
	LabelGroup *Href `json:"label_group,omitempty"`
}

// Permission grants a role to a principal over a scope; an empty scope is a
// global grant.
type Permission struct {
	Role                  Href              `json:"role"`
	Scope                 []PermissionScope `json:"scope"`
	AuthSecurityPrincipal Href              `json:"auth_security_principal"`
}

func (p *Permission) ToMap() (map[string]interface{}, error) { return toMap(p) }

// ServiceAccountPermission is a permission carried by a service account.
type ServiceAccountPermission struct {
	Role  Href              `json:"role"`
	Scope []PermissionScope `json:"scope"`
}

// ServiceAccountAPIKeySpec is the api_key of a service account creation: the
// lifetime is an integer, or the string "default" for the org's default.
type ServiceAccountAPIKeySpec struct {
	ExpiresInSeconds interface{} `json:"expires_in_seconds"`
}

// PCEServiceAccount is the body of POST and PUT /orgs/{org}/service_accounts.
type PCEServiceAccount struct {
	Name              string                     `json:"name"`
	Description       string                     `json:"description"`
	AccessRestriction *Href                      `json:"access_restriction"`
	Permissions       []ServiceAccountPermission `json:"permissions"`
	APIKey            *ServiceAccountAPIKeySpec  `json:"api_key,omitempty"`
}

func (s *PCEServiceAccount) ToMap() (map[string]interface{}, error) { return toMap(s) }

func (k *ServiceAccountAPIKeySpec) ToMap() (map[string]interface{}, error) { return toMap(k) }

// PCEAccessRestriction is the body of POST and PUT /orgs/{org}/access_restrictions.
type PCEAccessRestriction struct {
	Name                  string   `json:"name"`
	Description           string   `json:"description"`
	IPs                   []string `json:"ips"`
	EnforcementExclusions []string `json:"enforcement_exclusions"`
}

func (a *PCEAccessRestriction) ToMap() (map[string]interface{}, error) { return toMap(a) }

// SecurityPrincipal is an Active Directory group or user, by SID, for
// adaptive user segmentation rules.
type SecurityPrincipal struct {
	SID         string `json:"sid,omitempty"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (s *SecurityPrincipal) ToMap() (map[string]interface{}, error) { return toMap(s) }

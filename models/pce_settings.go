// Copyright 2021 Illumio, Inc. All Rights Reserved.

package models

// Request bodies for the PCE's organisation-level settings and the objects
// around them that the Terraform provider manages one by one.

// ReportTemplateUpdate is the body of PUT /orgs/{org}/report_templates/{type}.
type ReportTemplateUpdate struct {
	Enabled bool `json:"enabled"`
}

func (r *ReportTemplateUpdate) ToMap() (map[string]interface{}, error) { return toMap(r) }

// OptionalFeature is one entry of PUT /orgs/{org}/optional_features, which
// takes an array. Key is only meaningful for the features that need an
// unlock key from Illumio Support.
type OptionalFeature struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	Key     string `json:"key,omitempty"`
}

// OptionalFeatureList serialises as the bare array the endpoint expects.
type OptionalFeatureList []OptionalFeature

func (l OptionalFeatureList) ToMap() (map[string]interface{}, error) {
	items := make([]interface{}, 0, len(l))
	for _, f := range l {
		m, err := toMap(&f)
		if err != nil {
			return nil, err
		}
		items = append(items, m)
	}
	return map[string]interface{}{"___items___": items}, nil
}

// VENReleaseDefault is the body of PUT /orgs/{org}/software/ven/releases/default:
// one release becomes the default for every VEN type.
type VENReleaseDefault struct {
	Release string `json:"release"`
}

func (r *VENReleaseDefault) ToMap() (map[string]interface{}, error) { return toMap(r) }

// VENReleaseDefaultByType is one entry of PUT .../releases/defaults, which
// sets the default per VEN type and takes an array.
type VENReleaseDefaultByType struct {
	Href    string `json:"href"`
	VENType string `json:"ven_type"`
}

type VENReleaseDefaultList []VENReleaseDefaultByType

func (l VENReleaseDefaultList) ToMap() (map[string]interface{}, error) {
	items := make([]interface{}, 0, len(l))
	for _, r := range l {
		m, err := toMap(&r)
		if err != nil {
			return nil, err
		}
		items = append(items, m)
	}
	return map[string]interface{}{"___items___": items}, nil
}

// VirtualServerActor is one provider of a virtual server: a label or a
// workload, never both.
type VirtualServerActor struct {
	Label    *Href `json:"label,omitempty"`
	Workload *Href `json:"workload,omitempty"`
}

// VirtualServer is the body of POST and PUT
// /orgs/{org}/sec_policy/draft/virtual_servers. Labels and Providers are
// always sent so that an emptied set clears them.
type VirtualServer struct {
	Name                    string               `json:"name"`
	Description             *string              `json:"description,omitempty"`
	ExternalDataSet         *string              `json:"external_data_set,omitempty"`
	ExternalDataReference   *string              `json:"external_data_reference,omitempty"`
	Labels                  []Href               `json:"labels"`
	Service                 Href                 `json:"service"`
	Providers               []VirtualServerActor `json:"providers"`
	DiscoveredVirtualServer Href                 `json:"discovered_virtual_server"`
	Mode                    string               `json:"mode"`
}

func (v *VirtualServer) ToMap() (map[string]interface{}, error) { return toMap(v) }

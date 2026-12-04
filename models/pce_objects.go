// Copyright 2021 Illumio, Inc. All Rights Reserved.

package models

import "encoding/json"

// Request bodies for the PCE objects added with the second coverage round:
// label mapping rules, schedules and core service types.

// LabelMappingRule is the body of POST and PUT /orgs/{org}/label_mapping_rules.
// The expression is a recursive tree the API reference defines in JSON, so it
// travels as raw JSON written by the user.
type LabelMappingRule struct {
	Expression       json.RawMessage   `json:"expression"`
	LabelAssignments []LabelAssignment `json:"label_assignments"`
	Overwrite        bool              `json:"overwrite"`
	Enabled          *bool             `json:"enabled,omitempty"`
}

// LabelAssignment names a label by href, or by key and value for a label the
// rule run should create.
type LabelAssignment struct {
	Label LabelAssignmentLabel `json:"label"`
}

type LabelAssignmentLabel struct {
	Href  string `json:"href,omitempty"`
	Key   string `json:"key,omitempty"`
	Value string `json:"value,omitempty"`
}

func (r *LabelMappingRule) ToMap() (map[string]interface{}, error) { return toMap(r) }

// Position is the body of PUT .../label_mapping_rules/{id}/reorder.
type Position struct {
	Position int `json:"position"`
}

func (p *Position) ToMap() (map[string]interface{}, error) { return toMap(p) }

// ReportSchedule is the body of POST and PUT /orgs/{org}/report_schedules.
// The parameters differ per template, so they travel as raw JSON.
type ReportSchedule struct {
	ReportTemplate            Href            `json:"report_template"`
	Name                      string          `json:"name"`
	ReportGenerationFrequency string          `json:"report_generation_frequency"`
	ScheduledAt               *string         `json:"scheduled_at,omitempty"`
	SendByEmail               *bool           `json:"send_by_email,omitempty"`
	ReportFormat              *string         `json:"report_format,omitempty"`
	ReportParameters          json.RawMessage `json:"report_parameters"`
}

func (r *ReportSchedule) ToMap() (map[string]interface{}, error) { return toMap(r) }

// InactiveVENCleanupSchedule is the body of POST and PUT
// /orgs/{org}/inactive_ven_cleanup_schedules.
type InactiveVENCleanupSchedule struct {
	Name                       string `json:"name"`
	Labels                     []Href `json:"labels"`
	InactivityThresholdInHours int    `json:"inactivity_threshold_in_hours"`
	Enabled                    bool   `json:"enabled"`
}

func (s *InactiveVENCleanupSchedule) ToMap() (map[string]interface{}, error) { return toMap(s) }

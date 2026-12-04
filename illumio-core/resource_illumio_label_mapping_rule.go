// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/illumio/terraform-provider-illumio-core/client"
	"github.com/illumio/terraform-provider-illumio-core/models"
)

const labelMappingRuleResourceName = "illumio-core_label_mapping_rule"

// Label mapping rules assign labels to workloads from their hostname, IP,
// OS, processes or ports. They are an ordered list: the first rule whose
// expression matches a dimension wins, so position is part of the resource.
func resourceIllumioLabelMappingRule() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIllumioLabelMappingRuleCreate,
		ReadContext:   resourceIllumioLabelMappingRuleRead,
		UpdateContext: resourceIllumioLabelMappingRuleUpdate,
		DeleteContext: resourceIllumioLabelMappingRuleDelete,

		SchemaVersion: 1,
		Description: "Manages an Illumio label mapping rule: a condition on workload properties (hostname, IP address, " +
			"OS, process, port) that assigns labels when the rules run, on VEN activation or on the schedule in " +
			"`illumio-core_pce_settings`. Rules are ordered; `position` places this one in the list. The condition is " +
			"the JSON `expression` of the PCE API, because it nests arbitrarily: a leaf is " +
			"`{\"property\": ..., \"operator\": ..., \"values\": [...]}`, a node is " +
			"`{\"logical_operator\": \"and\"|\"or\"|\"not\", \"child_expressions\": [...]}`. Running the rules is an action " +
			"the PCE UI or API performs; this resource only keeps the rule.",

		Schema: map[string]*schema.Schema{
			"href": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "URI of the rule",
			},
			"expression": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: validateJSONObject,
				DiffSuppressFunc: suppressEquivalentJSON,
				Description: "Condition as JSON. Leaf: `property` (`hostname`, `ip_address`, `os`, `process`, `port`), " +
					"`operator` (`starts_with`, `ends_with`, `contains`, `equals`, `is_in`, `regex`) and `values`; " +
					"node: `logical_operator` and `child_expressions`",
			},
			"label_assignments": {
				Type:     schema.TypeSet,
				Required: true,
				MinItems: 1,
				Description: "Labels the rule assigns. Name an existing label by `href`, or by `key` and `value` to have " +
					"the run create it",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"href":  {Type: schema.TypeString, Optional: true, ValidateDiagFunc: isLabelHref, Description: "URI of an existing label"},
						"key":   {Type: schema.TypeString, Optional: true, Description: "Label type, when the label may be created"},
						"value": {Type: schema.TypeString, Optional: true, Description: "Label value, when the label may be created"},
					},
				},
			},
			"overwrite": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Whether a label of the same type already on the workload is replaced",
			},
			"enabled": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     true,
				Description: "Whether the rule takes part in runs",
			},
			"position": {
				Type:             schema.TypeInt,
				Optional:         true,
				Computed:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.IntAtLeast(0)),
				Description:      "Zero-based place in the ordered rule list. Omit to leave the rule where the PCE puts it",
			},
			"created_at": {Type: schema.TypeString, Computed: true, Description: "When the rule was created"},
			"updated_at": {Type: schema.TypeString, Computed: true, Description: "When the rule was last changed"},
		},
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
	}
}

func labelMappingRulesEndpoint(orgID int) string {
	return fmt.Sprintf("/orgs/%d/label_mapping_rules", orgID)
}

func expandLabelMappingRule(d *schema.ResourceData) (*models.LabelMappingRule, error) {
	rule := &models.LabelMappingRule{
		Expression:       json.RawMessage(d.Get("expression").(string)),
		LabelAssignments: []models.LabelAssignment{},
		Overwrite:        d.Get("overwrite").(bool),
		Enabled:          PtrTo(d.Get("enabled").(bool)),
	}
	for _, item := range d.Get("label_assignments").(*schema.Set).List() {
		block := item.(map[string]interface{})
		href, _ := block["href"].(string)
		key, _ := block["key"].(string)
		value, _ := block["value"].(string)
		switch {
		case href != "" && (key != "" || value != ""):
			return nil, fmt.Errorf("a label_assignments block names a label by href or by key and value, not both")
		case href == "" && (key == "" || value == ""):
			return nil, fmt.Errorf("a label_assignments block needs href, or both key and value")
		}
		rule.LabelAssignments = append(rule.LabelAssignments, models.LabelAssignment{
			Label: models.LabelAssignmentLabel{Href: href, Key: key, Value: value},
		})
	}
	return rule, nil
}

// labelMappingRulePosition returns the index of href in the ordered list, or -1.
func labelMappingRulePosition(list *gabs.Container, href string) int {
	for i, r := range list.Children() {
		if gabsString(r, "href") == href {
			return i
		}
	}
	return -1
}

func flattenLabelMappingRule(data *gabs.Container, position int) map[string]interface{} {
	assignments := []interface{}{}
	for _, a := range data.S("label_assignments").Children() {
		assignments = append(assignments, map[string]interface{}{
			"href":  gabsString(a, "label", "href"),
			"key":   gabsString(a, "label", "key"),
			"value": gabsString(a, "label", "value"),
		})
	}
	return map[string]interface{}{
		"href":              gabsString(data, "href"),
		"expression":        jsonAttribute(data, "expression"),
		"label_assignments": assignments,
		"overwrite":         gabsBool(data, "overwrite"),
		"enabled":           gabsBool(data, "enabled"),
		"position":          position,
		"created_at":        gabsString(data, "created_at"),
		"updated_at":        gabsString(data, "updated_at"),
	}
}

func resourceIllumioLabelMappingRuleCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	rule, err := expandLabelMappingRule(d)
	if err != nil {
		return diag.FromErr(err)
	}
	// Create does not take enabled; a rule that starts disabled is updated after.
	wantEnabled := *rule.Enabled
	rule.Enabled = nil
	_, data, err := illumioClient.Create(labelMappingRulesEndpoint(illumioClient.OrgID), rule)
	if err != nil {
		return diag.FromErr(fmt.Errorf("creating label mapping rule: %w", err))
	}
	href := gabsString(data, "href")
	if href == "" {
		return diag.Errorf("[%s] the PCE returned no href", labelMappingRuleResourceName)
	}
	d.SetId(href)

	if !wantEnabled {
		rule.Enabled = PtrTo(false)
		if _, err := illumioClient.Update(href, rule); err != nil {
			return diag.FromErr(fmt.Errorf("disabling label mapping rule %s after creation: %w", href, err))
		}
	}
	// Zero is a valid position, so the raw configuration decides, not GetOk.
	if isConfigured(d, "position") {
		if diags := reorderLabelMappingRule(illumioClient, href, d.Get("position").(int)); diags.HasError() {
			return diags
		}
	}
	return resourceIllumioLabelMappingRuleRead(ctx, d, m)
}

func reorderLabelMappingRule(c *client.V2, href string, position int) diag.Diagnostics {
	if _, err := c.Update(href+"/reorder", &models.Position{Position: position}); err != nil {
		return diag.FromErr(fmt.Errorf("moving label mapping rule %s to position %d: %w", href, position, err))
	}
	return nil
}

func resourceIllumioLabelMappingRuleRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	_, data, err := illumioClient.Get(d.Id(), nil)
	if err != nil {
		return handleReadError(err, d, labelMappingRuleResourceName)
	}
	_, list, err := illumioClient.Get(labelMappingRulesEndpoint(illumioClient.OrgID), nil)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing label mapping rules for the position of %s: %w", d.Id(), err))
	}
	for key, value := range flattenLabelMappingRule(data, labelMappingRulePosition(list, d.Id())) {
		d.Set(key, value)
	}
	return nil
}

func resourceIllumioLabelMappingRuleUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	if d.HasChanges("expression", "label_assignments", "overwrite", "enabled") {
		rule, err := expandLabelMappingRule(d)
		if err != nil {
			return diag.FromErr(err)
		}
		if _, err := illumioClient.Update(d.Id(), rule); err != nil {
			return diag.FromErr(fmt.Errorf("updating label mapping rule %s: %w", d.Id(), err))
		}
	}
	if d.HasChange("position") && isConfigured(d, "position") {
		if diags := reorderLabelMappingRule(illumioClient, d.Id(), d.Get("position").(int)); diags.HasError() {
			return diags
		}
	}
	return resourceIllumioLabelMappingRuleRead(ctx, d, m)
}

func resourceIllumioLabelMappingRuleDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	if _, err := illumioClient.Delete(d.Id()); err != nil {
		return diag.FromErr(fmt.Errorf("deleting label mapping rule %s: %w", d.Id(), err))
	}
	d.SetId("")
	return nil
}

func datasourceIllumioLabelMappingRules() *schema.Resource {
	return &schema.Resource{
		ReadContext:   datasourceIllumioLabelMappingRulesRead,
		SchemaVersion: 1,
		Description:   "Represents the PCE's label mapping rules in their evaluation order.",
		Schema: map[string]*schema.Schema{
			"max_results": {Type: schema.TypeInt, Optional: true, Description: "Maximum number of rules to return"},
			"items": {
				Type: schema.TypeList, Computed: true, Description: "Rules, first evaluated first",
				Elem: &schema.Resource{Schema: map[string]*schema.Schema{
					"href":       {Type: schema.TypeString, Computed: true, Description: "URI of the rule"},
					"expression": {Type: schema.TypeString, Computed: true, Description: "Condition as JSON"},
					"label_assignments": {Type: schema.TypeList, Computed: true, Description: "Labels the rule assigns",
						Elem: &schema.Resource{Schema: map[string]*schema.Schema{
							"href":  {Type: schema.TypeString, Computed: true, Description: "URI of the label"},
							"key":   {Type: schema.TypeString, Computed: true, Description: "Label type"},
							"value": {Type: schema.TypeString, Computed: true, Description: "Label value"},
						}}},
					"overwrite":  {Type: schema.TypeBool, Computed: true, Description: "Whether an existing label of the same type is replaced"},
					"enabled":    {Type: schema.TypeBool, Computed: true, Description: "Whether the rule takes part in runs"},
					"position":   {Type: schema.TypeInt, Computed: true, Description: "Zero-based place in the list"},
					"created_at": {Type: schema.TypeString, Computed: true, Description: "When the rule was created"},
					"updated_at": {Type: schema.TypeString, Computed: true, Description: "When the rule was last changed"},
				}},
			},
		},
	}
}

func datasourceIllumioLabelMappingRulesRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	params := map[string]string{}
	if v := d.Get("max_results").(int); v > 0 {
		params["max_results"] = fmt.Sprint(v)
	}
	endpoint := labelMappingRulesEndpoint(illumioClient.OrgID)
	_, data, err := illumioClient.Get(endpoint, &params)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing label mapping rules: %w", err))
	}
	items := []interface{}{}
	for i, r := range data.Children() {
		items = append(items, flattenLabelMappingRule(r, i))
	}
	d.SetId(endpoint)
	d.Set("items", items)
	return nil
}

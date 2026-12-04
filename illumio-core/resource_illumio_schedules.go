// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/illumio/terraform-provider-illumio-core/models"
)

// Two scheduled jobs of the PCE: recurring reports and the cleanup of VENs
// that have gone quiet. Both are ordinary CRUD collections under the org.

// ---- report schedules ----

const reportScheduleResourceName = "illumio-core_report_schedule"

var reportFrequencies = []string{"once", "daily", "weekly", "monthly", "quarterly"}

func resourceIllumioReportSchedule() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIllumioReportScheduleCreate,
		ReadContext:   resourceIllumioReportScheduleRead,
		UpdateContext: resourceIllumioReportScheduleUpdate,
		DeleteContext: resourceIllumioReportScheduleDelete,

		SchemaVersion: 1,
		Description: "Manages a recurring report of the PCE (`/orgs/{org}/report_schedules`): which template to render, " +
			"how often, and the template's own parameters. Those parameters differ per template, so they are the JSON " +
			"`report_parameters` object of the PCE API, e.g. `{\"report_time_range\": {\"last_num_days\": 30}}`.",

		Schema: map[string]*schema.Schema{
			"href": {Type: schema.TypeString, Computed: true, Description: "URI of the schedule"},
			"name": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: nameValidation,
				Description:      "Name of the schedule",
			},
			"report_template_href": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty),
				Description:      "URI of the report template, from `illumio-core_report_templates`",
			},
			"report_generation_frequency": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice(reportFrequencies, false)),
				Description:      "`once`, `daily`, `weekly`, `monthly` or `quarterly`",
			},
			"report_parameters": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: validateJSONObject,
				DiffSuppressFunc: suppressEquivalentJSON,
				Description:      "Template parameters as JSON; every template takes `report_time_range`",
			},
			"scheduled_at": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: "UTC timestamp of the (first) generation, RFC 3339",
			},
			"send_by_email": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Whether the report is mailed to the user who owns the schedule",
			},
			"report_format": {
				Type:             schema.TypeString,
				Optional:         true,
				Computed:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{"pdf", "json"}, false)),
				Description:      "`pdf` or `json`",
			},
			"report_template_name": {Type: schema.TypeString, Computed: true, Description: "Name of the template"},
		},
		Importer: &schema.ResourceImporter{StateContext: schema.ImportStatePassthroughContext},
	}
}

func expandReportSchedule(d *schema.ResourceData) *models.ReportSchedule {
	s := &models.ReportSchedule{
		ReportTemplate:            models.Href{Href: d.Get("report_template_href").(string)},
		Name:                      d.Get("name").(string),
		ReportGenerationFrequency: d.Get("report_generation_frequency").(string),
		SendByEmail:               PtrTo(d.Get("send_by_email").(bool)),
		ReportParameters:          json.RawMessage(d.Get("report_parameters").(string)),
	}
	if v := d.Get("scheduled_at").(string); v != "" && isConfigured(d, "scheduled_at") {
		s.ScheduledAt = PtrTo(v)
	}
	if v := d.Get("report_format").(string); v != "" && isConfigured(d, "report_format") {
		s.ReportFormat = PtrTo(v)
	}
	return s
}

func flattenReportSchedule(data *gabs.Container) map[string]interface{} {
	return map[string]interface{}{
		"href":                        gabsString(data, "href"),
		"name":                        gabsString(data, "name"),
		"report_template_href":        gabsString(data, "report_template", "href"),
		"report_template_name":        gabsString(data, "report_template", "name"),
		"report_generation_frequency": gabsString(data, "report_generation_frequency"),
		"report_parameters":           jsonAttribute(data, "report_parameters"),
		"scheduled_at":                gabsString(data, "scheduled_at"),
		"send_by_email":               gabsBool(data, "send_by_email"),
		"report_format":               gabsString(data, "report_format"),
	}
}

func resourceIllumioReportScheduleCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	_, data, err := illumioClient.Create(fmt.Sprintf("/orgs/%d/report_schedules", illumioClient.OrgID), expandReportSchedule(d))
	if err != nil {
		return diag.FromErr(fmt.Errorf("creating report schedule %s: %w", d.Get("name"), err))
	}
	href := gabsString(data, "href")
	if href == "" {
		return diag.Errorf("[%s] the PCE returned no href", reportScheduleResourceName)
	}
	d.SetId(href)
	return resourceIllumioReportScheduleRead(ctx, d, m)
}

func resourceIllumioReportScheduleRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	_, data, err := illumioClient.Get(d.Id(), nil)
	if err != nil {
		return handleReadError(err, d, reportScheduleResourceName)
	}
	for key, value := range flattenReportSchedule(data) {
		d.Set(key, value)
	}
	return nil
}

func resourceIllumioReportScheduleUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	if _, err := illumioClient.Update(d.Id(), expandReportSchedule(d)); err != nil {
		return diag.FromErr(fmt.Errorf("updating report schedule %s: %w", d.Id(), err))
	}
	return resourceIllumioReportScheduleRead(ctx, d, m)
}

func resourceIllumioReportScheduleDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	if _, err := illumioClient.Delete(d.Id()); err != nil {
		return diag.FromErr(fmt.Errorf("deleting report schedule %s: %w", d.Id(), err))
	}
	d.SetId("")
	return nil
}

func datasourceIllumioReportSchedules() *schema.Resource {
	return &schema.Resource{
		ReadContext:   datasourceIllumioReportSchedulesRead,
		SchemaVersion: 1,
		Description:   "Represents the PCE's report schedules.",
		Schema: map[string]*schema.Schema{
			"items": {
				Type: schema.TypeList, Computed: true, Description: "List of schedules",
				Elem: &schema.Resource{Schema: map[string]*schema.Schema{
					"href":                        {Type: schema.TypeString, Computed: true, Description: "URI of the schedule"},
					"name":                        {Type: schema.TypeString, Computed: true, Description: "Name"},
					"report_template_href":        {Type: schema.TypeString, Computed: true, Description: "URI of the template"},
					"report_template_name":        {Type: schema.TypeString, Computed: true, Description: "Name of the template"},
					"report_generation_frequency": {Type: schema.TypeString, Computed: true, Description: "How often the report runs"},
					"report_parameters":           {Type: schema.TypeString, Computed: true, Description: "Template parameters as JSON"},
					"scheduled_at":                {Type: schema.TypeString, Computed: true, Description: "UTC timestamp of generation"},
					"send_by_email":               {Type: schema.TypeBool, Computed: true, Description: "Whether the report is mailed"},
					"report_format":               {Type: schema.TypeString, Computed: true, Description: "`pdf` or `json`"},
				}},
			},
		},
	}
}

func datasourceIllumioReportSchedulesRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	endpoint := fmt.Sprintf("/orgs/%d/report_schedules", illumioClient.OrgID)
	_, data, err := illumioClient.Get(endpoint, nil)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing report schedules: %w", err))
	}
	items := []interface{}{}
	for _, s := range data.Children() {
		items = append(items, flattenReportSchedule(s))
	}
	d.SetId(endpoint)
	d.Set("items", items)
	return nil
}

// ---- inactive VEN cleanup schedules ----

const inactiveVENCleanupScheduleResourceName = "illumio-core_inactive_ven_cleanup_schedule"

func resourceIllumioInactiveVENCleanupSchedule() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIllumioInactiveVENCleanupScheduleCreate,
		ReadContext:   resourceIllumioInactiveVENCleanupScheduleRead,
		UpdateContext: resourceIllumioInactiveVENCleanupScheduleUpdate,
		DeleteContext: resourceIllumioInactiveVENCleanupScheduleDelete,

		SchemaVersion: 1,
		Description: "Manages an inactive VEN cleanup schedule of the PCE (`/orgs/{org}/inactive_ven_cleanup_schedules`): " +
			"VENs carrying the given labels that have not reported for `inactivity_threshold_in_hours` are unpaired.",

		Schema: map[string]*schema.Schema{
			"href": {Type: schema.TypeString, Computed: true, Description: "URI of the schedule"},
			"name": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: nameValidation,
				Description:      "Name of the schedule",
			},
			"labels": {
				Type:        schema.TypeSet,
				Required:    true,
				MinItems:    1,
				Description: "Labels a VEN must carry to be covered by the schedule",
				Elem:        hrefSchemaRequired("Label", isLabelHref),
			},
			"inactivity_threshold_in_hours": {
				Type:             schema.TypeInt,
				Required:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.IntBetween(24, 4320)),
				Description:      "Hours without a heartbeat before a VEN is cleaned up, 24 to 4320",
			},
			"enabled": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     true,
				Description: "Whether the schedule runs",
			},
			"uuid":       {Type: schema.TypeString, Computed: true, Description: "UUID of the schedule"},
			"created_at": {Type: schema.TypeString, Computed: true, Description: "When the schedule was created"},
			"updated_at": {Type: schema.TypeString, Computed: true, Description: "When the schedule was last changed"},
		},
		Importer: &schema.ResourceImporter{StateContext: schema.ImportStatePassthroughContext},
	}
}

func expandInactiveVENCleanupSchedule(d *schema.ResourceData) *models.InactiveVENCleanupSchedule {
	s := &models.InactiveVENCleanupSchedule{
		Name:                       d.Get("name").(string),
		Labels:                     []models.Href{},
		InactivityThresholdInHours: d.Get("inactivity_threshold_in_hours").(int),
		Enabled:                    d.Get("enabled").(bool),
	}
	for _, l := range d.Get("labels").(*schema.Set).List() {
		s.Labels = append(s.Labels, models.Href{Href: l.(map[string]interface{})["href"].(string)})
	}
	return s
}

func flattenInactiveVENCleanupSchedule(data *gabs.Container) map[string]interface{} {
	labels := []interface{}{}
	for _, l := range data.S("labels").Children() {
		labels = append(labels, map[string]interface{}{"href": gabsString(l, "href")})
	}
	// The live PCE leaves uuid out of the object; it is the last part of the href.
	uuid := gabsString(data, "uuid")
	if href := gabsString(data, "href"); uuid == "" && href != "" {
		uuid = href[strings.LastIndex(href, "/")+1:]
	}
	return map[string]interface{}{
		"href":                          gabsString(data, "href"),
		"name":                          gabsString(data, "name"),
		"labels":                        labels,
		"inactivity_threshold_in_hours": gabsInt(data, "inactivity_threshold_in_hours"),
		"enabled":                       gabsBool(data, "enabled"),
		"uuid":                          uuid,
		"created_at":                    gabsString(data, "created_at"),
		"updated_at":                    gabsString(data, "updated_at"),
	}
}

func resourceIllumioInactiveVENCleanupScheduleCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	_, data, err := illumioClient.Create(fmt.Sprintf("/orgs/%d/inactive_ven_cleanup_schedules", illumioClient.OrgID), expandInactiveVENCleanupSchedule(d))
	if err != nil {
		return diag.FromErr(fmt.Errorf("creating inactive VEN cleanup schedule %s: %w", d.Get("name"), err))
	}
	href := gabsString(data, "href")
	if href == "" {
		return diag.Errorf("[%s] the PCE returned no href", inactiveVENCleanupScheduleResourceName)
	}
	d.SetId(href)
	return resourceIllumioInactiveVENCleanupScheduleRead(ctx, d, m)
}

func resourceIllumioInactiveVENCleanupScheduleRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	_, data, err := illumioClient.Get(d.Id(), nil)
	if err != nil {
		return handleReadError(err, d, inactiveVENCleanupScheduleResourceName)
	}
	for key, value := range flattenInactiveVENCleanupSchedule(data) {
		d.Set(key, value)
	}
	return nil
}

func resourceIllumioInactiveVENCleanupScheduleUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	if _, err := illumioClient.Update(d.Id(), expandInactiveVENCleanupSchedule(d)); err != nil {
		return diag.FromErr(fmt.Errorf("updating inactive VEN cleanup schedule %s: %w", d.Id(), err))
	}
	return resourceIllumioInactiveVENCleanupScheduleRead(ctx, d, m)
}

func resourceIllumioInactiveVENCleanupScheduleDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	if _, err := illumioClient.Delete(d.Id()); err != nil {
		return diag.FromErr(fmt.Errorf("deleting inactive VEN cleanup schedule %s: %w", d.Id(), err))
	}
	d.SetId("")
	return nil
}

func datasourceIllumioInactiveVENCleanupSchedules() *schema.Resource {
	return &schema.Resource{
		ReadContext:   datasourceIllumioInactiveVENCleanupSchedulesRead,
		SchemaVersion: 1,
		Description:   "Represents the PCE's inactive VEN cleanup schedules.",
		Schema: map[string]*schema.Schema{
			"items": {
				Type: schema.TypeList, Computed: true, Description: "List of schedules",
				Elem: &schema.Resource{Schema: map[string]*schema.Schema{
					"href":                          {Type: schema.TypeString, Computed: true, Description: "URI of the schedule"},
					"name":                          {Type: schema.TypeString, Computed: true, Description: "Name"},
					"labels":                        {Type: schema.TypeList, Computed: true, Elem: hrefSchemaComputed("Label", isLabelHref), Description: "Labels the schedule covers"},
					"inactivity_threshold_in_hours": {Type: schema.TypeInt, Computed: true, Description: "Hours of inactivity before cleanup"},
					"enabled":                       {Type: schema.TypeBool, Computed: true, Description: "Whether the schedule runs"},
					"uuid":                          {Type: schema.TypeString, Computed: true, Description: "UUID of the schedule"},
					"created_at":                    {Type: schema.TypeString, Computed: true, Description: "When it was created"},
					"updated_at":                    {Type: schema.TypeString, Computed: true, Description: "When it was last changed"},
				}},
			},
		},
	}
}

func datasourceIllumioInactiveVENCleanupSchedulesRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	endpoint := fmt.Sprintf("/orgs/%d/inactive_ven_cleanup_schedules", illumioClient.OrgID)
	_, data, err := illumioClient.Get(endpoint, nil)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing inactive VEN cleanup schedules: %w", err))
	}
	items := []interface{}{}
	for _, s := range data.Children() {
		items = append(items, flattenInactiveVENCleanupSchedule(s))
	}
	d.SetId(endpoint)
	d.Set("items", items)
	return nil
}

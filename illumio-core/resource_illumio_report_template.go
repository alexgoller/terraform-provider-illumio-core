// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/illumio/terraform-provider-illumio-core/models"
)

const reportTemplateResourceName = "illumio-core_report_template"

// Report templates are built into the PCE; the only thing an organization
// decides is whether each one is enabled. The resource is therefore keyed by
// the template type and never creates or deletes anything.
func resourceIllumioReportTemplate() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceIllumioReportTemplateCreate,
		ReadContext:   resourceIllumioReportTemplateRead,
		UpdateContext: resourceIllumioReportTemplateCreate,
		DeleteContext: resourceIllumioReportTemplateDelete,

		SchemaVersion: 1,
		Description: "Manages whether one of the PCE's built-in report templates is enabled " +
			"(`PUT /orgs/{org}/report_templates/{template_type}`). Templates cannot be created or removed; destroying " +
			"this resource only forgets it. Find the template types with the `illumio-core_report_templates` data source." +
			saasWriteCaveat,

		Schema: map[string]*schema.Schema{
			"template_type": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsNotEmpty),
				Description:      "Type of the template, the last part of its href, e.g. `executive_summary_report`",
			},
			"enabled": {
				Type:        schema.TypeBool,
				Required:    true,
				Description: "Whether reports of this type can be generated",
			},
			"href":       {Type: schema.TypeString, Computed: true, Description: "URI of the template"},
			"name":       {Type: schema.TypeString, Computed: true, Description: "Display name of the template"},
			"show_in_ui": {Type: schema.TypeBool, Computed: true, Description: "Whether the PCE UI offers the template"},
		},
		Importer: &schema.ResourceImporter{
			StateContext: func(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
				// Either the template type or the full href is accepted.
				d.Set("template_type", d.Id()[strings.LastIndex(d.Id(), "/")+1:])
				return []*schema.ResourceData{d}, nil
			},
		},
	}
}

func reportTemplateHref(orgID int, templateType string) string {
	return fmt.Sprintf("/orgs/%d/report_templates/%s", orgID, templateType)
}

func resourceIllumioReportTemplateCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	href := reportTemplateHref(illumioClient.OrgID, d.Get("template_type").(string))
	if _, err := illumioClient.Update(href, &models.ReportTemplateUpdate{Enabled: d.Get("enabled").(bool)}); err != nil {
		return diag.FromErr(fmt.Errorf("updating report template %s: %w", d.Get("template_type"), err))
	}
	d.SetId(href)
	return resourceIllumioReportTemplateRead(ctx, d, m)
}

func setReportTemplateState(data *gabs.Container, d *schema.ResourceData) {
	d.Set("href", gabsString(data, "href"))
	d.Set("name", gabsString(data, "name"))
	d.Set("enabled", gabsBool(data, "enabled"))
	d.Set("show_in_ui", gabsBool(data, "show_in_ui"))
	d.Set("template_type", gabsString(data, "href")[strings.LastIndex(gabsString(data, "href"), "/")+1:])
}

func resourceIllumioReportTemplateRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	href := reportTemplateHref(illumioClient.OrgID, d.Get("template_type").(string))
	_, data, err := illumioClient.Get(href, nil)
	if err != nil {
		return handleReadError(err, d, reportTemplateResourceName)
	}
	d.SetId(href)
	setReportTemplateState(data, d)
	return nil
}

func resourceIllumioReportTemplateDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[WARN] %s: report templates are built in; %s is only removed from state", reportTemplateResourceName, d.Id())
	d.SetId("")
	return nil
}

func datasourceIllumioReportTemplates() *schema.Resource {
	return &schema.Resource{
		ReadContext:   datasourceIllumioReportTemplatesRead,
		SchemaVersion: 1,
		Description:   "Represents the PCE's built-in report templates and whether each is enabled.",
		Schema: map[string]*schema.Schema{
			"items": {
				Type: schema.TypeList, Computed: true, Description: "List of report templates",
				Elem: &schema.Resource{Schema: map[string]*schema.Schema{
					"href":          {Type: schema.TypeString, Computed: true, Description: "URI of the template"},
					"template_type": {Type: schema.TypeString, Computed: true, Description: "Type of the template, as used by `illumio-core_report_template`"},
					"name":          {Type: schema.TypeString, Computed: true, Description: "Display name"},
					"enabled":       {Type: schema.TypeBool, Computed: true, Description: "Whether reports of this type can be generated"},
					"show_in_ui":    {Type: schema.TypeBool, Computed: true, Description: "Whether the PCE UI offers the template"},
				}},
			},
		},
	}
}

func datasourceIllumioReportTemplatesRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	illumioClient := pConfig.IllumioClient

	endpoint := fmt.Sprintf("/orgs/%d/report_templates", illumioClient.OrgID)
	_, data, err := illumioClient.Get(endpoint, nil)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing report templates: %w", err))
	}
	items := []interface{}{}
	for _, t := range data.Children() {
		href := gabsString(t, "href")
		items = append(items, map[string]interface{}{
			"href":          href,
			"template_type": href[strings.LastIndex(href, "/")+1:],
			"name":          gabsString(t, "name"),
			"enabled":       gabsBool(t, "enabled"),
			"show_in_ui":    gabsBool(t, "show_in_ui"),
		})
	}
	d.SetId(endpoint)
	d.Set("items", items)
	return nil
}

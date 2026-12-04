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

// pceObjectKind builds the singular (by href or natural key) and plural data
// sources of a PCE collection from one description, the way consoleObjectKind
// does for the Console.
type pceObjectKind struct {
	singular, plural string
	// collection is the path under /api/v2 with %d for the org id.
	collection string
	noun       string
	// selectors are the arguments, besides href, that find one object; they
	// are also sent as query parameters when the API filters on them.
	selectors []string
	// filters are extra plural-only query parameters.
	filters []string
	// hrefValidator checks the href argument.
	hrefValidator schema.SchemaValidateDiagFunc
	schema        func() map[string]*schema.Schema
	flatten       func(*gabs.Container) map[string]interface{}
}

func (k pceObjectKind) dataSourceOne() *schema.Resource {
	s := k.schema()
	exactly := append([]string{"href"}, k.selectors...)
	s["href"] = &schema.Schema{Type: schema.TypeString, Optional: true, Computed: true, ValidateDiagFunc: k.hrefValidator,
		ExactlyOneOf: exactly, Description: fmt.Sprintf("URI of the %s", k.noun)}
	for _, sel := range k.selectors {
		s[sel] = &schema.Schema{Type: schema.TypeString, Optional: true, Computed: true, ExactlyOneOf: exactly,
			Description: fmt.Sprintf("%s of the %s, matched exactly", strings.ToUpper(sel[:1])+strings.ReplaceAll(sel[1:], "_", " "), k.noun)}
	}
	return &schema.Resource{
		ReadContext:   k.readOne,
		SchemaVersion: 1,
		Description:   fmt.Sprintf("Represents one Illumio %s, found by `href` or by `%s`.", k.noun, strings.Join(k.selectors, "` / `")),
		Schema:        s,
	}
}

func (k pceObjectKind) dataSourceMany() *schema.Resource {
	item := k.schema()
	item["href"] = &schema.Schema{Type: schema.TypeString, Computed: true, Description: fmt.Sprintf("URI of the %s", k.noun)}
	for _, sel := range k.selectors {
		if _, ok := item[sel]; !ok {
			item[sel] = &schema.Schema{Type: schema.TypeString, Computed: true}
		}
	}
	s := map[string]*schema.Schema{
		"items": {Type: schema.TypeList, Computed: true, Description: fmt.Sprintf("List of %ss", k.noun), Elem: &schema.Resource{Schema: item}},
	}
	for _, f := range append(append([]string{}, k.selectors...), k.filters...) {
		s[f] = &schema.Schema{Type: schema.TypeString, Optional: true, Description: fmt.Sprintf("Only %ss whose %s matches", k.noun, strings.ReplaceAll(f, "_", " "))}
	}
	return &schema.Resource{
		ReadContext:   k.readMany,
		SchemaVersion: 1,
		Description:   fmt.Sprintf("Represents the Illumio %ss of the organization, optionally filtered.", k.noun),
		Schema:        s,
	}
}

func (k pceObjectKind) readOne(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	href, err := resolveDataSourceHref(d, c, lookupSpec{collection: k.collection, fields: k.selectors, kind: k.noun})
	if err != nil {
		return diag.FromErr(err)
	}
	_, data, err := c.Get(href, nil)
	if err != nil {
		if client.IsNotFound(err) {
			return diag.FromErr(fmt.Errorf("no %s has href %q", k.noun, href))
		}
		return diag.FromErr(fmt.Errorf("reading %s %s: %w", k.noun, href, err))
	}
	d.SetId(href)
	for key, value := range k.flatten(data) {
		d.Set(key, value)
	}
	return nil
}

func (k pceObjectKind) readMany(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	pConfig, _ := m.(Config)
	c := pConfig.IllumioClient

	params := resourceDataToMap(d, append(append([]string{}, k.selectors...), k.filters...))
	endpoint := fmt.Sprintf(k.collection, c.OrgID)
	_, data, err := c.AsyncGet(endpoint, &params)
	if err != nil {
		return diag.FromErr(fmt.Errorf("listing %ss: %w", k.noun, err))
	}
	items := []interface{}{}
	for _, o := range data.Children() {
		items = append(items, k.flatten(o))
	}
	d.SetId(fmt.Sprintf("%v", hashcode(endpoint+paramsString(params))))
	d.Set("items", items)
	return nil
}

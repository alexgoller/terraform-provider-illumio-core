// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/illumio/terraform-provider-illumio-core/models"
)

// The tenant settings of the Illumio Console (/settings/...) are singletons:
// each has a GET and a PUT, nothing is ever created or deleted. One framework
// turns a field table into a resource (Create and Update both PUT, Read GETs,
// Delete only forgets) and into the matching read-only data source, so the
// eight settings endpoints differ only in their fields.

// consoleFieldMode says when a field is written to the Console.
type consoleFieldMode int

const (
	// consoleFieldReadOnly is never sent; the Console computes it.
	consoleFieldReadOnly consoleFieldMode = iota
	// consoleFieldAlways goes into every PUT: the endpoint replaces the
	// whole object, or the field is required.
	consoleFieldAlways
	// consoleFieldConfigured goes into a PUT only when written in the
	// configuration. These endpoints keep the current value of an omitted
	// field, so an explicit false or 0 must be sent and an absent field must
	// not be. Read fills the attribute from the Console afterwards.
	consoleFieldConfigured
	// consoleFieldWriteOnly is sent when configured and never read back,
	// such as a client secret the Console does not return.
	consoleFieldWriteOnly
)

type consoleField struct {
	key    string
	schema *schema.Schema
	mode   consoleFieldMode
	// asString quotes an integer in the request, for the API key settings
	// whose PUT documents the numbers as strings.
	asString bool
	// flatten overrides the default read for nested shapes.
	flatten func(data *gabs.Container) interface{}
}

type consoleSettings struct {
	// name is the resource suffix, e.g. "api_key_settings".
	name string
	// path is the endpoint under /api/public/v3.
	path        string
	noun        string
	description string
	fields      []consoleField
}

func (s consoleSettings) resourceName() string { return "illumio-core_console_" + s.name }

// id is the fixed resource id: there is exactly one of each setting.
func (s consoleSettings) id() string { return strings.TrimPrefix(s.path, "/") }

func (s consoleSettings) resourceSchema() map[string]*schema.Schema {
	out := map[string]*schema.Schema{}
	for _, f := range s.fields {
		out[f.key] = f.schema
	}
	return out
}

// dataSourceSchema is the resource schema with every attribute computed.
// Write-only fields are left out: the Console never returns them.
func (s consoleSettings) dataSourceSchema() map[string]*schema.Schema {
	out := map[string]*schema.Schema{}
	for _, f := range s.fields {
		if f.mode == consoleFieldWriteOnly {
			continue
		}
		out[f.key] = computedCopy(f.schema)
	}
	return out
}

// computedCopy strips everything from a schema that only makes sense on a
// resource, leaving a read-only attribute of the same shape.
func computedCopy(in *schema.Schema) *schema.Schema {
	out := *in
	out.Computed = true
	out.Optional = false
	out.Required = false
	out.ForceNew = false
	out.Default = nil
	out.ValidateFunc = nil
	out.ValidateDiagFunc = nil
	out.DiffSuppressFunc = nil
	out.MinItems = 0
	out.MaxItems = 0
	if res, ok := in.Elem.(*schema.Resource); ok {
		nested := map[string]*schema.Schema{}
		for k, v := range res.Schema {
			nested[k] = computedCopy(v)
		}
		out.Elem = &schema.Resource{Schema: nested}
	}
	return &out
}

func (s consoleSettings) resource() *schema.Resource {
	return &schema.Resource{
		CreateContext: s.create,
		ReadContext:   s.read,
		UpdateContext: s.update,
		DeleteContext: s.delete,
		SchemaVersion: 1,
		Description: s.description + " There is one per tenant, so this resource is a singleton: creating it " +
			"writes the configured values, destroying it only removes it from state and leaves the " +
			"Console as it is. Requires `console_host` on the provider.",
		Schema: s.resourceSchema(),
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
	}
}

func (s consoleSettings) dataSource() *schema.Resource {
	return &schema.Resource{
		ReadContext:   s.readDataSource,
		SchemaVersion: 1,
		Description:   s.description + " Requires `console_host` on the provider.",
		Schema:        s.dataSourceSchema(),
	}
}

// body builds the PUT body from the configuration.
func (s consoleSettings) body(d *schema.ResourceData) models.ConsoleFields {
	body := models.ConsoleFields{}
	for _, f := range s.fields {
		switch f.mode {
		case consoleFieldReadOnly:
			continue
		case consoleFieldConfigured, consoleFieldWriteOnly:
			if !isConfigured(d, f.key) {
				continue
			}
		}
		body[f.key] = s.requestValue(f, d.Get(f.key))
	}
	return body
}

func (s consoleSettings) requestValue(f consoleField, v interface{}) interface{} {
	switch f.schema.Type {
	case schema.TypeSet:
		return setToStrings(v)
	case schema.TypeList:
		return listToStrings(v)
	case schema.TypeInt:
		if f.asString {
			return strconv.Itoa(v.(int))
		}
	}
	return v
}

func setToStrings(v interface{}) []string {
	out := []string{}
	if set, ok := v.(*schema.Set); ok {
		for _, item := range set.List() {
			out = append(out, item.(string))
		}
	}
	return out
}

func listToStrings(v interface{}) []string {
	out := []string{}
	if list, ok := v.([]interface{}); ok {
		for _, item := range list {
			out = append(out, item.(string))
		}
	}
	return out
}

// setState writes the Console's answer into state, field by field.
func (s consoleSettings) setState(d *schema.ResourceData, data *gabs.Container) {
	for _, f := range s.fields {
		if f.mode == consoleFieldWriteOnly {
			continue
		}
		if f.flatten != nil {
			d.Set(f.key, f.flatten(data))
			continue
		}
		switch f.schema.Type {
		case schema.TypeString:
			d.Set(f.key, gabsString(data, f.key))
		case schema.TypeInt:
			d.Set(f.key, gabsInt(data, f.key))
		case schema.TypeBool:
			d.Set(f.key, gabsBool(data, f.key))
		case schema.TypeSet, schema.TypeList:
			d.Set(f.key, gabsStrings(data, f.key))
		}
	}
}

func (s consoleSettings) put(d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, s.resourceName())
	if diags.HasError() {
		return diags
	}
	if _, err := console.Update(s.path, s.body(d)); err != nil {
		return diag.FromErr(fmt.Errorf("updating Console %s: %w", s.noun, err))
	}
	return nil
}

func (s consoleSettings) create(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	if diags := s.put(d, m); diags.HasError() {
		return diags
	}
	d.SetId(s.id())
	return s.read(ctx, d, m)
}

func (s consoleSettings) read(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	console, diags := consoleClient(m, s.resourceName())
	if diags.HasError() {
		return diags
	}
	_, data, err := console.Get(s.path, nil)
	if err != nil {
		return diag.FromErr(fmt.Errorf("reading Console %s: %w", s.noun, err))
	}
	// Any import id is accepted; the real id is fixed.
	d.SetId(s.id())
	s.setState(d, data)
	return nil
}

func (s consoleSettings) update(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	if diags := s.put(d, m); diags.HasError() {
		return diags
	}
	return s.read(ctx, d, m)
}

// delete forgets the settings. They cannot be removed from the Console and
// resetting them to some default would be a change nobody asked for.
func (s consoleSettings) delete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	log.Printf("[WARN] %s: the Console %s cannot be deleted; removing it from state only", s.resourceName(), s.noun)
	d.SetId("")
	return nil
}

func (s consoleSettings) readDataSource(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	return s.read(ctx, d, m)
}

// Field constructors keep the tables below short.

func consoleStringField(key, description string, mode consoleFieldMode) consoleField {
	s := &schema.Schema{Type: schema.TypeString, Description: description}
	applyMode(s, mode)
	return consoleField{key: key, schema: s, mode: mode}
}

func consoleIntField(key, description string, mode consoleFieldMode) consoleField {
	s := &schema.Schema{Type: schema.TypeInt, Description: description}
	applyMode(s, mode)
	return consoleField{key: key, schema: s, mode: mode}
}

func consoleBoolField(key, description string, mode consoleFieldMode) consoleField {
	s := &schema.Schema{Type: schema.TypeBool, Description: description}
	applyMode(s, mode)
	return consoleField{key: key, schema: s, mode: mode}
}

func consoleStringSetField(key, description string, mode consoleFieldMode) consoleField {
	s := &schema.Schema{Type: schema.TypeSet, Description: description, Elem: &schema.Schema{Type: schema.TypeString}}
	applyMode(s, mode)
	return consoleField{key: key, schema: s, mode: mode}
}

func applyMode(s *schema.Schema, mode consoleFieldMode) {
	switch mode {
	case consoleFieldReadOnly:
		s.Computed = true
	case consoleFieldAlways:
		s.Required = true
	case consoleFieldConfigured:
		s.Optional = true
		s.Computed = true
	case consoleFieldWriteOnly:
		s.Optional = true
		s.Sensitive = true
	}
}

func withValidation(f consoleField, v schema.SchemaValidateDiagFunc) consoleField {
	f.schema.ValidateDiagFunc = v
	return f
}

// optionalNotComputed is for a replace-everything field with a sensible
// absent value, such as a list that is cleared when omitted.
func optionalNotComputed(f consoleField) consoleField {
	f.schema.Required = false
	f.schema.Optional = true
	f.schema.Computed = false
	return f
}

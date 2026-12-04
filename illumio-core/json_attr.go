// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/Jeffail/gabs/v2"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// A few PCE objects carry a free-form or recursive JSON document that the
// Terraform SDK v2 schema cannot express as blocks: the expression tree of a
// label mapping rule, the per-template parameters of a report schedule. They
// are plain string attributes holding JSON; these helpers validate them and
// keep whitespace and key order from showing up as drift.

// validateJSONObject accepts a string that parses as a JSON object.
func validateJSONObject(v interface{}, p cty.Path) diag.Diagnostics {
	s, ok := v.(string)
	if !ok {
		return diag.Errorf("expected a string holding JSON")
	}
	var obj map[string]interface{}
	if err := json.Unmarshal([]byte(s), &obj); err != nil {
		return diag.FromErr(fmt.Errorf("not a JSON object: %w", err))
	}
	return nil
}

// normalizeJSON re-encodes a JSON document compactly with sorted keys, so two
// spellings of the same document compare equal.
func normalizeJSON(s string) string {
	var v interface{}
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return s
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return s
	}
	return string(bytes.TrimSpace(buf.Bytes()))
}

// suppressEquivalentJSON is the DiffSuppressFunc for JSON attributes.
func suppressEquivalentJSON(_, oldValue, newValue string, _ *schema.ResourceData) bool {
	return normalizeJSON(oldValue) == normalizeJSON(newValue)
}

// jsonAttribute renders a sub-document of an API response as the normalized
// string the attribute holds.
func jsonAttribute(c *gabs.Container, path ...string) string {
	if c == nil {
		return ""
	}
	sub := c
	if len(path) > 0 {
		sub = c.S(path...)
	}
	if sub == nil || sub.Data() == nil {
		return ""
	}
	return normalizeJSON(sub.String())
}

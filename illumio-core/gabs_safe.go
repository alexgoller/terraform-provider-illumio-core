// Copyright 2021 Illumio, Inc. All Rights Reserved.

package illumiocore

import (
	"strconv"
	"strings"

	"github.com/Jeffail/gabs/v2"
)

// gabsString reads a string from a JSON path without panicking.
//
// c.S("name").Data().(string) panics with
//
//	interface conversion: interface {} is nil, not string
//
// whenever the PCE omits the field - a different PCE version, an optional
// attribute, or a permission that hides it. That crashes the provider
// mid-apply, which risks leaving Terraform state diverged from reality.
// A missing value is not exceptional here, so it reads as the empty string.
func gabsString(c *gabs.Container, path ...string) string {
	if c == nil {
		return ""
	}

	value := c
	if len(path) > 0 {
		value = c.S(path...)
	}
	if value == nil {
		return ""
	}

	s, _ := value.Data().(string)
	return s
}

// gabsInt reads an integer the same forgiving way. The Console is not
// consistent about numbers: the API key settings and the trusted proxy limit
// come back as quoted strings ("7776000") while everything else is a JSON
// number, so both are accepted. Anything else reads as zero.
func gabsInt(c *gabs.Container, path ...string) int {
	if c == nil {
		return 0
	}
	value := c
	if len(path) > 0 {
		value = c.S(path...)
	}
	if value == nil {
		return 0
	}
	switch v := value.Data().(type) {
	case float64:
		return int(v)
	case int:
		return v
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(v))
		return n
	}
	return 0
}

// gabsBool reads a boolean, false when absent or not a boolean.
func gabsBool(c *gabs.Container, path ...string) bool {
	if c == nil {
		return false
	}
	value := c
	if len(path) > 0 {
		value = c.S(path...)
	}
	if value == nil {
		return false
	}
	b, _ := value.Data().(bool)
	return b
}

// gabsStrings reads an array of strings, skipping anything that is not one.
func gabsStrings(c *gabs.Container, path ...string) []string {
	out := []string{}
	if c == nil {
		return out
	}
	value := c
	if len(path) > 0 {
		value = c.S(path...)
	}
	if value == nil {
		return out
	}
	for _, item := range value.Children() {
		if s, ok := item.Data().(string); ok {
			out = append(out, s)
		}
	}
	return out
}

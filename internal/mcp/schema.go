package mcp

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// A field is one argument of a tool.
type field struct {
	name     string
	required bool
	schema   object
}

func req(name string, schema object) field { return field{name, true, schema} }
func opt(name string, schema object) field { return field{name, false, schema} }

func str(desc string) object  { return object{"type": "string", "description": desc} }
func num(desc string) object  { return object{"type": "number", "description": desc} }
func boo(desc string) object  { return object{"type": "boolean", "description": desc} }
func dict(desc string) object { return object{"type": "object", "description": desc} }
func whole(desc string, min, max int) object {
	return object{"type": "integer", "description": desc, "minimum": min, "maximum": max}
}
func percent(desc string) object {
	return object{"type": "number", "description": desc, "minimum": 0, "maximum": 100}
}
func enum(desc string, values ...string) object {
	return object{"type": "string", "description": desc, "enum": values}
}
func arr(desc string, items object) object {
	return object{"type": "array", "description": desc, "items": items}
}
func strs(desc string) object { return arr(desc, object{"type": "string"}) }

// anything takes any JSON value.
func anything(desc string) object { return object{"description": desc} }

func obj(fields ...field) object {
	props, required := object{}, []string{}
	for _, f := range fields {
		props[f.name] = f.schema
		if f.required {
			required = append(required, f.name)
		}
	}
	o := object{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		o["required"] = required
	}
	return o
}

// check validates a value against a schema built above. Its messages are for
// the agent that has to fix the call.
func check(path string, v any, schema object) error {
	typ, _ := schema["type"].(string)
	wrong := func(want string) error { return fmt.Errorf("%s must be %s", path, want) }
	switch typ {
	case "string":
		s, ok := v.(string)
		if !ok {
			return wrong("a string")
		}
		if values, ok := schema["enum"].([]string); ok && !slices.Contains(values, s) {
			return wrong("one of " + strings.Join(values, ", "))
		}
		if pattern, ok := schema["pattern"].(string); ok && !regexp.MustCompile(pattern).MatchString(s) {
			return wrong("as it says: " + fmt.Sprint(schema["description"]))
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			return wrong("true or false")
		}
	case "number", "integer":
		n, ok := v.(json.Number)
		if !ok {
			return wrong("a number")
		}
		f, err := n.Float64()
		if err != nil || (typ == "integer" && f != math.Trunc(f)) {
			return wrong("a whole number")
		}
		if min, ok := schema["minimum"].(int); ok && f < float64(min) {
			return wrong(fmt.Sprintf("at least %d", min))
		}
		if max, ok := schema["maximum"].(int); ok && f > float64(max) {
			return wrong(fmt.Sprintf("at most %d", max))
		}
	case "array":
		items, ok := v.([]any)
		if !ok {
			return wrong("a list")
		}
		if each, ok := schema["items"].(object); ok {
			for i, it := range items {
				if err := check(fmt.Sprintf("%s[%d]", path, i), it, each); err != nil {
					return err
				}
			}
		}
	case "object":
		m, ok := v.(map[string]any)
		if !ok {
			return wrong("an object")
		}
		props, ok := schema["properties"].(object)
		if !ok {
			return nil
		}
		prefix := path + "."
		if path == "" {
			prefix = ""
		}
		if required, ok := schema["required"].([]string); ok {
			for _, name := range required {
				if _, ok := m[name]; !ok {
					return fmt.Errorf("%s%s is missing", prefix, name)
				}
			}
		}
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			sub, ok := props[k].(object)
			if !ok {
				known := make([]string, 0, len(props))
				for p := range props {
					known = append(known, p)
				}
				sort.Strings(known)
				return fmt.Errorf("there is no %s%s; it takes %s", prefix, k, strings.Join(known, ", "))
			}
			if err := check(prefix+k, m[k], sub); err != nil {
				return err
			}
		}
	}
	return nil
}

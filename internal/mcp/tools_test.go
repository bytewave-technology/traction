package mcp

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/traction-analytics/traction/internal/access"
	"github.com/traction-analytics/traction/internal/store"
)

// What every tool must have for an agent to use it well and safely.
func TestCatalog(t *testing.T) {
	name := regexp.MustCompile(`^[a-z]+(_[a-z]+)+$|^whoami$`)
	total := 0
	for _, tool := range allTools() {
		if !name.MatchString(tool.Name) || len(tool.Name) > 40 {
			t.Errorf("%s: bad name", tool.Name)
		}
		if tool.Scope != "" && !access.Known(tool.Scope) || tool.Or != "" && !access.Known(tool.Or) {
			t.Errorf("%s: unknown permission %s %s", tool.Name, tool.Scope, tool.Or)
		}
		if strings.HasPrefix(tool.Name, "delete_") != (tool.Access == accessDestructive) && strings.HasPrefix(tool.Name, "delete_") {
			t.Errorf("%s deletes without asking", tool.Name)
		}
		if tool.Access != accessRead && strings.HasSuffix(tool.Scope, ":read") {
			t.Errorf("%s changes data with a permission to read", tool.Name)
		}
		if tool.Access == accessRead && !access.Has(access.ReadOnly([]string{tool.Scope}), tool.Scope) && tool.Scope != "" && tool.Scope != "keys:read" {
			t.Errorf("%s reads, but needs %s", tool.Name, tool.Scope)
		}
		if tool.Description == "" || len(tool.Description) > 700 {
			t.Errorf("%s: description of %d characters", tool.Name, len(tool.Description))
		}
		def, err := json.Marshal(tool.definition(&session{projects: []store.Project{{Name: "A"}, {Name: "B"}}}))
		if err != nil {
			t.Fatal(err)
		}
		total += len(def)
		if props := tool.Input["properties"].(object); props["project"] != nil || props["confirmation"] != nil {
			t.Errorf("%s has an argument named like one of the server's", tool.Name)
		}
	}
	t.Logf("the catalog takes %d KB", total/1024)
}

// argumentNames collects the names of the arguments of a schema, the nested
// ones too.
func argumentNames(schema object, into map[string]bool) {
	if props, ok := schema["properties"].(object); ok {
		for k, v := range props {
			into[k] = true
			argumentNames(v.(object), into)
		}
	}
	if items, ok := schema["items"].(object); ok {
		argumentNames(items, into)
	}
}

// A guide that names a tool or an argument that does not exist teaches agents
// to fail.
func TestGuidesNameRealTools(t *testing.T) {
	s := NewServer(Options{AppURL: "https://t.example"})
	defer s.Close()
	word := regexp.MustCompile("`([a-z]+_[a-z_]+)`")
	known := map[string]bool{}
	for _, tool := range s.tools {
		known[tool.Name] = true
		argumentNames(tool.Input, known)
	}
	for _, k := range []string{"snake_case", "public_write_key", "off_variant", "unique_groups", "unique_users", "api_host", "group_type_mapping", "error_issues", "error_events", "person_distinct_ids"} {
		known[k] = true
	}
	for _, g := range guides {
		body := s.guideText(g.name)
		if body == "" || strings.Contains(body, "{{") {
			t.Errorf("guide %s: %q", g.name, body)
		}
		for _, found := range word.FindAllStringSubmatch(body, -1) {
			if !known[found[1]] {
				t.Errorf("guide %s names %s, which does not exist", g.name, found[1])
			}
		}
		// The examples in JSON are arguments of a tool: they must pass its check.
		for i, part := range strings.Split(body, "```") {
			raw, ok := strings.CutPrefix(part, "json\n")
			if !ok || i%2 == 0 {
				continue
			}
			var args map[string]any
			dec := json.NewDecoder(strings.NewReader(raw))
			dec.UseNumber()
			if err := dec.Decode(&args); err != nil {
				t.Errorf("guide %s: %v", g.name, err)
				continue
			}
			tool := map[string]string{"analytics": "query_trends", "flags": "set_flag_rollout"}[g.name]
			if err := check("", args, s.byName[tool].Input); err != nil {
				t.Errorf("guide %s: %v", g.name, err)
			}
		}
	}
	if names := guideNames(); !slices.Contains(names, "sql") {
		t.Error("the sql guide is gone")
	}
}

func TestTidy(t *testing.T) {
	var in map[string]any
	dec := json.NewDecoder(strings.NewReader(`{"secret_api_key":"sk_1","secret":"w","project_id":"p","rollout_bps":2550,"default_weights":{"a":5000},
		"properties":{"secret":"theirs","price_bps":12},"properties_json":"{\"n\":12345678901234567890}"}`))
	dec.UseNumber()
	if err := dec.Decode(&in); err != nil {
		t.Fatal(err)
	}
	delete(in, "properties")
	got := encode(tidy(in))
	want := `{"default_weights_percent":{"a":50},"has_secret":true,"properties":{"n":12345678901234567890},"rollout_percent":25.5}`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if got := encode(tidy(map[string]any{"properties": map[string]any{"secret": "theirs", "price_bps": 12}})); !strings.Contains(got, "theirs") || !strings.Contains(got, "price_bps") {
		t.Fatalf("a customer's own data was changed: %s", got)
	}
}

func TestShrink(t *testing.T) {
	rows := []any{}
	for i := 0; i < 5000; i++ {
		rows = append(rows, map[string]any{"i": i, "text": strings.Repeat("é", 30)})
	}
	out, err := shrink(map[string]any{"events": rows, "total": 5000})
	if err != nil || len(out) > maxAnswer {
		t.Fatalf("%d characters, %v", len(out), err)
	}
	var back map[string]any
	if err := json.Unmarshal([]byte(out), &back); err != nil {
		t.Fatal(err)
	}
	cut := back["_cut"].(map[string]any)["lists"].(map[string]any)["events"].(map[string]any)
	if int(cut["shown"].(float64)) != len(back["events"].([]any)) || cut["of"] != 5000.0 {
		t.Fatalf("the answer says %v and has %d", cut, len(back["events"].([]any)))
	}
	if out, err = shrink(map[string]any{"text": strings.Repeat("é", 100_000)}); err != nil || len(out) > maxAnswer {
		t.Fatalf("a long text: %d characters, %v", len(out), err)
	}
}

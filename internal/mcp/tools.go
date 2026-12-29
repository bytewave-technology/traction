package mcp

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/traction-analytics/traction/internal/access"
	"github.com/traction-analytics/traction/internal/store"
)

// allTools is the catalog, in the order clients list it.
func allTools() []*Tool {
	tools := slices.Concat(contextTools(), analyticsTools(), insightTools(), peopleTools(), flagTools(), experimentTools(),
		errorTools(), surveyTools(), projectTools(), organizationTools())
	for _, t := range tools {
		if t.Role == "" {
			t.Role = access.RoleFor(t.Scope)
		}
		if t.Input == nil {
			t.Input = obj()
		}
		if t.Access == accessDestructive && t.Confirm == nil {
			panic("mcp: " + t.Name + " is destructive and asks nobody")
		}
	}
	return tools
}

// get is a tool that reads one address of the project.
func get(path string, query ...string) func(*Call) (any, error) {
	return func(c *Call) (any, error) { return reply(c.api("GET", path, c.query(query...), nil)) }
}

// reply hands an answer of the API over without turning a nil map into data.
func reply(m map[string]any, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return m, nil
}

// find takes one item of a list by id, for resources that have no address of
// their own.
func (c *Call) find(path, key, id, kind, listTool string) (map[string]any, error) {
	res, err := c.api("GET", path, nil, nil)
	if err != nil {
		return nil, err
	}
	items, _ := res[key].([]any)
	for _, it := range items {
		if m, ok := it.(map[string]any); ok && m["id"] == id {
			return m, nil
		}
	}
	return nil, fail("not_found", "there is no "+kind+" "+id+" in "+c.project.Name, "Take the id from "+listTool+".")
}

// removal is a tool that deletes one item of a list.
type removal struct {
	tool, title, kind, scope string
	path, key, listTool      string
	// lost says what goes away with it.
	lost string
	// guard may refuse, or ask for one more permission.
	guard func(c *Call, item map[string]any) error
}

func (r removal) Tool() *Tool {
	item := func(c *Call) (map[string]any, error) {
		m, err := c.find(r.path, r.key, c.str("id"), r.kind, r.listTool)
		if err == nil && r.guard != nil {
			err = r.guard(c, m)
		}
		return m, err
	}
	return &Tool{
		Name: r.tool, Title: r.title, Scope: r.scope, Access: accessDestructive, Idempotent: true,
		Description: "Delete one " + r.kind + ". " + r.lost + " It cannot be undone.",
		Input:       obj(req("id", str("Id, from "+r.listTool+"."))),
		Confirm: func(c *Call) (string, error) {
			m, err := item(c)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("Delete the %s %q from %s? %s It cannot be undone.", r.kind, nameOf(m), c.project.Name, r.lost), nil
		},
		Run: func(c *Call) (any, error) {
			m, err := item(c)
			if err != nil {
				return nil, err
			}
			if _, err := c.api("DELETE", r.path+"/"+seg(c.str("id")), nil, nil); err != nil {
				return nil, err
			}
			return object{"deleted": object{"id": m["id"], "name": nameOf(m)}}, nil
		},
	}
}

func nameOf(m map[string]any) string {
	for _, k := range []string{"name", "key", "title", "id"} {
		if s, _ := m[k].(string); s != "" {
			return s
		}
	}
	return ""
}

// link is the page of the dashboard that shows something, for the person.
func (c *Call) link(path string) string { return c.srv.AppURL + "/app/" + c.project.ID + path }

// environments of the project, read once per call.
func (c *Call) environments() ([]store.Environment, error) {
	if c.envs == nil {
		envs, err := c.srv.Flags.ListEnvironments(c.ctx, c.project.ID)
		if err != nil {
			return nil, err
		}
		c.envs = envs
	}
	return c.envs, nil
}

// production is where a change reaches real people: the default environment,
// which shares the project's keys, and any other called production.
func production(e store.Environment) bool {
	return e.IsDefault || strings.HasPrefix(strings.ToLower(e.Key), "prod") || strings.HasPrefix(strings.ToLower(e.Name), "prod")
}

// environment takes an id, key or name. An empty one is the default when the
// tool only reads; a change must say where.
func (c *Call) environment(ref string, required bool) (*store.Environment, error) {
	envs, err := c.environments()
	if err != nil {
		return nil, err
	}
	names := make([]string, len(envs))
	for i, e := range envs {
		names[i] = e.Key
		if ref == "" && !required && e.IsDefault {
			return &envs[i], nil
		}
		if ref != "" && (e.ID == ref || strings.EqualFold(e.Key, ref) || strings.EqualFold(e.Name, ref)) {
			return &envs[i], nil
		}
	}
	if ref == "" && !required && len(envs) > 0 {
		return &envs[0], nil
	}
	message := "say which environment"
	if ref != "" {
		message = "there is no environment " + ref
	}
	return nil, fail("which_environment", message, "There are: "+strings.Join(names, ", ")+".")
}

// release asks for the permission to change production when the environment is
// one.
func (c *Call) release(e *store.Environment) error {
	if production(*e) {
		return c.need("flags:release")
	}
	return nil
}

// decodeArg reads an argument into a Go value. Its shape was checked before.
func decodeArg(v any, dst any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, dst); err != nil {
		return fail("invalid_arguments", "an argument has a wrong shape: "+err.Error(), "See the description of the argument.")
	}
	return nil
}

const rangeHelp = `Period ending now: "24h", "7d", "30d", "12w", "6m", "1y", "mtd" (this month) or "ytd". Days follow the project's time zone.`

// --- Context ---

func contextTools() []*Tool {
	return []*Tool{
		{
			Name: "whoami", Title: "What this connection can do", Access: accessRead, Reach: onNothing,
			Description: "Who this connection acts as, in which organization, with which role, permissions and projects. Call it first, or when something is refused.",
			Run: func(c *Call) (any, error) {
				g := c.sess.grant
				perms := []object{}
				for _, s := range g.Scopes {
					perms = append(perms, object{"permission": s, "allows": access.Describe(s), "role_is_enough": store.RoleRank(c.sess.role) >= store.RoleRank(access.RoleFor(s))})
				}
				missing := []string{}
				for _, s := range access.PresetScopes(access.PresetFull) {
					if !access.Has(g.Scopes, s) {
						missing = append(missing, s)
					}
				}
				out := object{
					"person":        object{"email": c.sess.user.Email, "name": c.sess.user.Name, "role": c.sess.role},
					"organization":  object{"id": c.sess.org.ID, "name": c.sess.org.Name},
					"connection":    object{"name": c.sess.full.Name, "read_only": c.sess.readOnly, "expires_at": c.sess.full.ExpiresAt},
					"permissions":   perms,
					"not_permitted": missing,
					"projects":      projectList(c.sess.projects),
					"all_projects":  access.OrgWide(g),
				}
				return out, nil
			},
		},
		{
			Name: "list_projects", Title: "List projects", Access: accessRead, Reach: onNothing,
			Description: "Projects this connection reaches, with their ids and public keys.",
			Run: func(c *Call) (any, error) {
				return object{"projects": projectList(c.sess.projects)}, nil
			},
		},
		{
			Name: "read_guide", Title: "Read a guide", Access: accessRead, Reach: onNothing,
			Description: "Short guides to do a task well with these tools: " + guideSummary() + " Read the one for your task before you start.",
			Input:       obj(req("name", enum("Guide.", guideNames()...))),
			Run: func(c *Call) (any, error) {
				return object{"guide": c.srv.guideText(c.str("name"))}, nil
			},
		},
	}
}

func projectList(projects []store.Project) []object {
	out := []object{}
	for _, p := range projects {
		out = append(out, object{"id": p.ID, "name": p.Name, "public_write_key": p.PublicWriteKey, "replay_enabled": p.ReplayEnabled, "allowed_domains": p.AllowedDomains, "created_at": p.CreatedAt})
	}
	return out
}

// --- Analytics ---

func propertyFilters() object {
	return arr("Only events that match all of these.", obj(
		opt("source", enum(`Where the property lives. Default "event".`, "event", "person", "group", "cohort")),
		opt("property", str(`Property key, or an event column: $pathname, $browser, $os, $country, $device_type, $referrer, $utm_source. Not used with "cohort".`)),
		req("operator", enum(`"equals" and "not_equals" also take a list of values. With "cohort", use "in" or "not_in".`,
			"equals", "not_equals", "contains", "not_contains", "regex", "not_regex", "gt", "gte", "lt", "lte", "exists", "not_exists", "in", "not_in")),
		opt("value", anything("Value to compare with. With \"cohort\", the cohort id.")),
		opt("group_type", str(`Group type, when source is "group".`)),
	))
}

func trendsInput() []field {
	return []field{
		req("series", arr("What to count, one line each.", obj(
			req("event", str("Event name, from list_event_names. $pageview is a page view.")),
			opt("name", str("Label of the line.")),
			opt("math", enum(`How to count. Default "total".`, "total", "unique_users", "unique_groups", "unique_sessions", "sum", "avg", "min", "max")),
			opt("math_property", str("Numeric property, for sum, avg, min and max.")),
			opt("math_group_type", str("Group type, for unique_groups.")),
			opt("filters", propertyFilters()),
		))),
		opt("range", str(rangeHelp+" Default 30d.")),
		opt("interval", enum("Size of each point. Default by range.", "hour", "day", "week", "month")),
		opt("formulas", strs(`Math over the series by letter, A being the first: "B / A * 100".`)),
		opt("breakdown", str(`Split each line by a property: "$pathname", "plan", "person:plan" or "group:workspace:plan".`)),
		opt("breakdown_limit", whole("How many values of the breakdown.", 1, 50)),
		opt("filters", propertyFilters()),
		opt("compare_to_previous", boo("Add each line over the period just before.")),
		opt("filter_test_accounts", boo("Leave out internal traffic, as set in the project's settings.")),
	}
}

func funnelInput() []field {
	return []field{
		req("steps", strs("2 to 8 event names, in order.")),
		opt("range", str(rangeHelp+" Default 30d.")),
		opt("window_seconds", whole("Time to finish the funnel. 0 is the whole range.", 0, 365*86400)),
		opt("order_mode", enum(`"strict" wants the steps in order; "any" in any order.`, "strict", "any")),
		opt("breakdown", str(`Split by a property: "device_type", "country", "utm_source", "prop:plan" or "flag:<flag key>".`)),
		opt("filters", propertyFilters()),
		opt("cohort_id", str("Only people of this cohort.")),
		opt("group_type", str("Count groups of this type, like workspaces, instead of people.")),
		opt("filter_test_accounts", boo("Leave out internal traffic.")),
	}
}

func retentionInput() []field {
	return []field{
		opt("range", str(rangeHelp+" Default 90d.")),
		opt("granularity", enum("Size of each period.", "day", "week", "month")),
		opt("periods", whole("How many periods to follow.", 1, 52)),
		opt("start_event", str("Event that puts a person in. Empty is any event.")),
		opt("return_event", str("Event that counts as coming back. Empty is any event.")),
		opt("filters", propertyFilters()),
		opt("cohort_id", str("Only people of this cohort.")),
		opt("group_type", str("Follow groups of this type instead of people.")),
		opt("filter_test_accounts", boo("Leave out internal traffic.")),
	}
}

// query runs one kind of query from the call's own arguments.
func query(kind string) func(*Call) (any, error) {
	return func(c *Call) (any, error) {
		return reply(c.api("POST", "/query", nil, object{"kind": kind, "query": c.args}))
	}
}

func analyticsTools() []*Tool {
	return []*Tool{
		{
			Name: "get_web_analytics", Title: "Web analytics", Scope: "analytics:read", Access: accessRead,
			Description: "Traffic of a site: visitors, page views, sessions, bounce rate and duration with the change from the period before, a series, and top pages, referrers, sources, countries, devices, browsers and custom events.",
			Input: obj(opt("range", str(rangeHelp+" Default 30d.")),
				opt("filters", arr("Only visits that match all of these.", obj(
					req("field", enum("Field.", "page", "referrer", "utm_source", "device", "browser", "os", "country", "event")),
					req("value", str("Exact value, like /pricing or BR.")))))),
			Run: func(c *Call) (any, error) {
				q := c.query("range")
				filters, _ := c.args["filters"].([]any)
				for _, f := range filters {
					m := f.(map[string]any)
					q.Add("filter", fmt.Sprintf("%s:%s", m["field"], m["value"]))
				}
				return reply(c.api("GET", "/analytics/web", q, nil))
			},
		},
		{
			Name: "list_event_names", Title: "List event names", Scope: "analytics:read", Access: accessRead,
			Description: "Every event name the project received. Start here before a trend, funnel or retention: names must match exactly.",
			Run:         get("/events/names"),
		},
		{
			Name: "describe_event", Title: "Describe an event", Scope: "analytics:read", Access: accessRead,
			Description: "The properties an event carries, with how often each one appears and sample values, read from its latest occurrences. Use it before filtering or breaking down by a property.",
			Input:       obj(req("event", str("Event name.")), opt("range", str(rangeHelp+" Default 30d."))),
			Run:         describeEvent,
		},
		{
			Name: "list_events", Title: "List events", Scope: "analytics:read", Access: accessRead,
			Description: "Latest raw events, with their properties. For counts, use query_trends.",
			Input: obj(opt("range", str(rangeHelp+" Default 30d.")), opt("event", str("Only this event name.")), opt("distinct_id", str("Only this person's distinct id.")),
				opt("search", str("Text in the event name, URL or properties.")), opt("limit", whole("Default 25.", 1, 200)), opt("offset", whole("Skip this many.", 0, 1_000_000))),
			Run: func(c *Call) (any, error) {
				q := c.query("range", "distinct_id", "search", "limit", "offset")
				q.Set("event_name", c.str("event"))
				if !c.has("limit") {
					q.Set("limit", "25")
				}
				res, err := c.api("GET", "/events", q, nil)
				if err != nil {
					return nil, err
				}
				res["events"] = compactRows(res["events"])
				return res, nil
			},
		},
		{
			Name: "query_trends", Title: "Query a trend", Scope: "analytics:read", Access: accessRead,
			Description: "Count events, people, groups or sessions over time, or sum and average a numeric property, with filters, breakdowns, formulas and comparison with the period before.",
			Input:       obj(trendsInput()...), Run: query("trends"),
		},
		{
			Name: "query_funnel", Title: "Query a funnel", Scope: "analytics:read", Access: accessRead,
			Description: "How many people go through a list of steps, and where they stop.",
			Input:       obj(funnelInput()...), Run: query("funnel"),
		},
		{
			Name: "query_retention", Title: "Query retention", Scope: "analytics:read", Access: accessRead,
			Description: "How many people come back in each period after their first one.",
			Input:       obj(retentionInput()...), Run: query("retention"),
		},
		{
			Name: "query_paths", Title: "Query paths", Scope: "analytics:read", Access: accessRead,
			Description: "What people do next: the most common moves between pages or events.",
			Input: obj(opt("range", str(rangeHelp+" Default 30d.")), opt("mode", enum(`Default "pages".`, "pages", "events")),
				opt("max_steps", whole("Steps from the start of a session.", 2, 10))),
			Run: query("paths"),
		},
		{
			Name: "query_stickiness", Title: "Query stickiness", Scope: "analytics:read", Access: accessRead,
			Description: "On how many different days people did something in a period.",
			Input:       obj(opt("range", str(rangeHelp+" Default 30d.")), opt("event_name", str("Event name. Empty is any event."))), Run: query("stickiness"),
		},
		{
			Name: "run_sql", Title: "Run SQL", Scope: "sql:read", Access: accessRead,
			Description: "Run one read-only SELECT (SQLite) over the project's data, for what the other tools cannot answer. It reaches people, replays and errors too. " +
				"Read the sql guide first: it has the tables, the columns and examples.",
			Input: obj(req("query", str("One SELECT or WITH statement. Times are Unix milliseconds.")), opt("max_rows", whole("Default 500.", 1, 1000))),
			Run:   query("sql"),
		},
	}
}

func describeEvent(c *Call) (any, error) {
	q := c.query("range")
	q.Set("event_name", c.str("event"))
	q.Set("limit", "200")
	res, err := c.api("GET", "/events", q, nil)
	if err != nil {
		return nil, err
	}
	events, _ := res["events"].([]any)
	if len(events) == 0 {
		return nil, fail("not_found", "no "+c.str("event")+" event in this period", "Check the name with list_event_names, or use a longer range.")
	}
	type prop struct {
		seen    int
		samples []string
		types   []string
	}
	props := map[string]*prop{}
	for _, e := range events {
		raw, _ := e.(map[string]any)["properties_json"].(string)
		var m map[string]any
		if json.Unmarshal([]byte(raw), &m) != nil {
			continue
		}
		for k, v := range m {
			p := props[k]
			if p == nil {
				p = &prop{}
				props[k] = p
			}
			p.seen++
			if t := jsonType(v); !slices.Contains(p.types, t) {
				p.types = append(p.types, t)
			}
			if s := clip(strings.Trim(encode(v), `"`), 80); len(p.samples) < 5 && !slices.Contains(p.samples, s) {
				p.samples = append(p.samples, s)
			}
		}
	}
	out := object{}
	for k, p := range props {
		out[k] = object{"types": p.types, "in_percent_of_events": p.seen * 100 / len(events), "samples": p.samples}
	}
	return object{"event": c.str("event"), "occurrences_in_range": res["total"], "occurrences_read": len(events), "event_properties": out}, nil
}

func jsonType(v any) string {
	switch v.(type) {
	case string:
		return "text"
	case float64:
		return "number"
	case bool:
		return "true or false"
	case []any:
		return "list"
	case map[string]any:
		return "object"
	}
	return "empty"
}

// --- Dashboards, insights and the event dictionary ---

var insightKindNames = []string{"trends", "funnel", "retention", "paths", "stickiness", "sql"}

const configHelp = "The query: the same arguments as query_trends, query_funnel, query_retention, query_paths, query_stickiness or run_sql, by kind."

// tryQuery runs a query before it is saved, so that no saved insight is broken.
func (c *Call) tryQuery(kind string, config any) (any, error) {
	if kind == "sql" {
		if err := c.need("sql:read"); err != nil {
			return nil, err
		}
	}
	if m, ok := config.(map[string]any); ok {
		for _, t := range analyticsTools() {
			if t.Name == "query_"+kind || (kind == "sql" && t.Name == "run_sql") {
				if err := check("", m, t.Input); err != nil {
					return nil, fail("invalid_arguments", "query_config: "+err.Error(), "query_config takes the arguments of "+t.Name+".")
				}
			}
		}
	}
	return reply(c.api("POST", "/query", nil, object{"kind": kind, "query": config}))
}

func insightTools() []*Tool {
	dashboard := func(c *Call, id string) (map[string]any, error) {
		res, err := c.api("GET", "/dashboards/"+seg(id), nil, nil)
		if err != nil {
			return nil, err
		}
		d, _ := res["dashboard"].(map[string]any)
		return d, nil
	}
	return []*Tool{
		{
			Name: "list_dashboards", Title: "List dashboards", Scope: "insights:read", Access: accessRead,
			Description: "Every dashboard of a project.", Run: get("/dashboards"),
		},
		{
			Name: "get_dashboard", Title: "Open a dashboard", Scope: "insights:read", Access: accessRead,
			Description: "A dashboard and its insights. With run, also the current numbers of each one.",
			Input:       obj(req("id", str("Dashboard id.")), opt("run", boo("Run its insights too.")), opt("range", str("Use this period in every insight instead of its own."))),
			Run: func(c *Call) (any, error) {
				d, err := dashboard(c, c.str("id"))
				if err != nil {
					return nil, err
				}
				if c.flag("run") {
					tiles, _ := d["insights"].([]any)
					for i, t := range tiles {
						tile := t.(map[string]any)
						if i == 20 || c.ctx.Err() != nil {
							tile["not_run"] = "run it on its own with run_insight"
							continue
						}
						id, _ := tile["id"].(string)
						res, err := c.api("GET", "/insights/"+seg(id)+"/result", c.query("range"), nil)
						if err != nil {
							tile["error"] = err.Error()
							continue
						}
						tile["result"] = res["result"]
					}
				}
				return object{"dashboard": d, "url": c.link("/dashboards/" + c.str("id"))}, nil
			},
		},
		{
			Name: "create_dashboard", Title: "Create a dashboard", Scope: "insights:write", Access: accessWrite,
			Description: "Create an empty dashboard. Then add insights to it with create_insight.",
			Input:       obj(req("name", str("Name.")), opt("description", str("What it answers.")), opt("pinned", boo("Keep it at the top."))),
			Run: func(c *Call) (any, error) {
				res, err := c.api("POST", "/dashboards", nil, c.args)
				if err != nil {
					return nil, err
				}
				d, _ := res["dashboard"].(map[string]any)
				return object{"dashboard": d, "url": c.link(fmt.Sprintf("/dashboards/%v", d["id"]))}, nil
			},
		},
		{
			Name: "update_dashboard", Title: "Change a dashboard", Scope: "insights:write", Access: accessWrite, Idempotent: true,
			Description: "Rename, describe or pin a dashboard. Only what you give changes.",
			Input:       obj(req("id", str("Dashboard id.")), opt("name", str("Name.")), opt("description", str("Description.")), opt("pinned", boo("Keep it at the top."))),
			Run: func(c *Call) (any, error) {
				return reply(c.api("PATCH", "/dashboards/"+seg(c.str("id")), nil, c.pick("name", "description", "pinned")))
			},
		},
		removal{tool: "delete_dashboard", title: "Delete a dashboard", kind: "dashboard", scope: "insights:write", path: "/dashboards", key: "dashboards", listTool: "list_dashboards",
			lost: "Its insights go with it."}.Tool(),
		{
			Name: "list_insights", Title: "List insights", Scope: "insights:read", Access: accessRead,
			Description: "Saved insights, with the query of each one.",
			Input:       obj(opt("dashboard_id", str("Only the ones on this dashboard."))),
			Run:         get("/insights", "dashboard_id"),
		},
		{
			Name: "run_insight", Title: "Run an insight", Scope: "insights:read", Access: accessRead,
			Description: "The current numbers of a saved insight.",
			Input:       obj(req("id", str("Insight id.")), opt("range", str("Use this period instead of its own."))),
			Run: func(c *Call) (any, error) {
				return reply(c.api("GET", "/insights/"+seg(c.str("id"))+"/result", c.query("range"), nil))
			},
		},
		{
			Name: "create_insight", Title: "Create an insight", Scope: "insights:write", Access: accessWrite,
			Description: "Save a query as an insight, on a dashboard or on its own. The query runs first: one that fails is not saved.",
			Input: obj(req("name", str("Name.")), req("kind", enum("Kind of query.", insightKindNames...)), req("query_config", dict(configHelp)),
				opt("description", str("What it answers.")), opt("dashboard_id", str("Put it on this dashboard.")), opt("wide", boo("Take the full width of the dashboard."))),
			Run: func(c *Call) (any, error) {
				result, err := c.tryQuery(c.str("kind"), c.args["query_config"])
				if err != nil {
					return nil, err
				}
				body := c.pick("name", "kind", "query_config", "description", "dashboard_id")
				body["col_span"] = 1
				if c.flag("wide") {
					body["col_span"] = 2
				}
				res, err := c.api("POST", "/insights", nil, body)
				if err != nil {
					return nil, err
				}
				res["result"] = result
				if id := c.str("dashboard_id"); id != "" {
					res["url"] = c.link("/dashboards/" + id)
				}
				return res, nil
			},
		},
		{
			Name: "update_insight", Title: "Change an insight", Scope: "insights:write", Access: accessWrite, Idempotent: true,
			Description: "Change a saved insight, or move it to another dashboard. Only what you give changes; query_config is replaced whole.",
			Input: obj(req("id", str("Insight id.")), opt("name", str("Name.")), opt("description", str("Description.")), opt("kind", enum("Kind of query.", insightKindNames...)),
				opt("query_config", dict(configHelp)), opt("dashboard_id", str("Dashboard id. Empty takes it off.")), opt("wide", boo("Take the full width of the dashboard.")),
				opt("sort_order", whole("Place on the dashboard, from 0.", 0, 1000))),
			Run: func(c *Call) (any, error) {
				if c.has("kind") && !c.has("query_config") {
					return nil, fail("invalid_arguments", "a new kind needs its query_config", "Give both.")
				}
				if c.has("query_config") {
					kind := c.str("kind")
					if kind == "" {
						ins, err := c.find("/insights", "insights", c.str("id"), "insight", "list_insights")
						if err != nil {
							return nil, err
						}
						kind, _ = ins["kind"].(string)
					}
					if _, err := c.tryQuery(kind, c.args["query_config"]); err != nil {
						return nil, err
					}
				}
				body := c.pick("name", "description", "kind", "query_config", "dashboard_id", "sort_order")
				if c.has("wide") {
					body["col_span"] = 1
					if c.flag("wide") {
						body["col_span"] = 2
					}
				}
				return reply(c.api("PATCH", "/insights/"+seg(c.str("id")), nil, body))
			},
		},
		removal{tool: "delete_insight", title: "Delete an insight", kind: "insight", scope: "insights:write", path: "/insights", key: "insights", listTool: "list_insights",
			lost: "The events it counts stay."}.Tool(),

		{
			Name: "list_event_definitions", Title: "Read the event dictionary", Scope: "definitions:read", Access: accessRead,
			Description: "Events with what the team wrote about them, their tags, volume in 30 days and when they were last seen.",
			Run:         get("/events/meta"),
		},
		{
			Name: "update_event_definition", Title: "Describe an event in the dictionary", Scope: "definitions:write", Access: accessWrite, Idempotent: true,
			Description: "Write what an event means, tag it, mark it verified or hide it. Only what you give changes. The events themselves do not.",
			Input: obj(req("event_name", str("Event name.")), opt("description", str("When it is sent and what it means.")), opt("tags", strs("Tags.")),
				opt("verified", boo("The team trusts this event.")), opt("hidden", boo("Leave it out of pickers."))),
			Run: func(c *Call) (any, error) {
				res, err := c.api("GET", "/events/meta", nil, nil)
				if err != nil {
					return nil, err
				}
				body := map[string]any{}
				events, _ := res["events"].([]any)
				for _, e := range events {
					if m := e.(map[string]any); m["event_name"] == c.args["event_name"] {
						for _, k := range []string{"description", "tags", "verified", "hidden"} {
							body[k] = m[k]
						}
					}
				}
				for k, v := range c.args {
					body[k] = v
				}
				return reply(c.api("PUT", "/events/meta", nil, body))
			},
		},
		{
			Name: "list_actions", Title: "List actions", Scope: "definitions:read", Access: accessRead,
			Description: "Actions: names the team gave to a set of events, like \"Clicked sign up\".", Run: get("/actions"),
		},
		{
			Name: "create_action", Title: "Create an action", Scope: "definitions:write", Access: accessWrite,
			Description: "Give one name to events that match any of the steps.",
			Input:       obj(req("name", str("Name.")), opt("description", str("Description.")), req("steps", actionSteps())),
			Run:         func(c *Call) (any, error) { return reply(c.api("POST", "/actions", nil, c.args)) },
		},
		{
			Name: "update_action", Title: "Change an action", Scope: "definitions:write", Access: accessWrite, Idempotent: true,
			Description: "Change an action. Only what you give changes; steps are replaced whole.",
			Input:       obj(req("id", str("Action id.")), opt("name", str("Name.")), opt("description", str("Description.")), opt("steps", actionSteps())),
			Run: func(c *Call) (any, error) {
				return reply(c.api("PATCH", "/actions/"+seg(c.str("id")), nil, c.pick("name", "description", "steps")))
			},
		},
		removal{tool: "delete_action", title: "Delete an action", kind: "action", scope: "definitions:write", path: "/actions", key: "actions", listTool: "list_actions",
			lost: "The events it names stay."}.Tool(),
	}
}

func actionSteps() object {
	return arr("An event matches the action when it matches any step.", obj(
		req("event_name", str("Event name, like $autocapture or $pageview.")), opt("url_contains", str("Text in the URL.")), opt("selector", str("CSS selector of the element.")),
		opt("text", str("Text of the element.")), opt("property", str("Property key.")), opt("operator", str("Operator, like equals.")), opt("value", str("Value."))))
}

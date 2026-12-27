package mcp

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

func cohortDefinition() object {
	return obj(
		req("match", enum(`"all": every condition. "any": at least one.`, "all", "any")),
		req("conditions", arr("Conditions.", obj(
			req("kind", enum(`"property": of the person. "group_property": of their group. "event": something they did.`, "property", "group_property", "event")),
			opt("property", str("Property key, for property and group_property.")),
			opt("operator", enum("For properties.", "equals", "not_equals", "contains", "not_contains", "gt", "gte", "lt", "lte", "exists", "not_exists")),
			opt("value", anything("Value to compare with.")),
			opt("event", str("Event name, for kind event.")),
			opt("min_count", whole("At least this many times. Default 1.", 1, 1_000_000)),
			opt("days", whole("In the last days. Default: ever.", 1, 3650)),
		))),
	)
}

func peopleTools() []*Tool {
	return []*Tool{
		{
			Name: "list_people", Title: "List people", Scope: "people:read", Access: accessRead,
			Description: "People, the last seen first, with their properties. Search looks in ids and properties, an email for one.",
			Input:       obj(opt("search", str("Text to look for.")), opt("limit", whole("Default 50.", 1, 200)), opt("offset", whole("Skip this many.", 0, 1_000_000))),
			Run:         get("/persons", "search", "limit", "offset"),
		},
		{
			Name: "get_person", Title: "Open a person", Scope: "people:read", Access: accessRead,
			Description: "One person: properties, latest events and the value of every feature flag for them.",
			Input:       obj(req("id", str("Person id, or one of their distinct ids."))),
			Run: func(c *Call) (any, error) {
				res, err := c.api("GET", "/persons/"+seg(c.str("id")), nil, nil)
				var te *ToolError
				if errors.As(err, &te) && te.Code == "not_found" {
					id, ferr := c.personByDistinctID(c.str("id"))
					if ferr != nil {
						return nil, ferr
					}
					res, err = c.api("GET", "/persons/"+seg(id), nil, nil)
				}
				if err != nil {
					return nil, err
				}
				res["events"] = compactRows(res["events"])
				return res, nil
			},
		},
		{
			Name: "list_group_types", Title: "List group types", Scope: "people:read", Access: accessRead,
			Description: "Kinds of group the project sends, like workspace or company.", Run: get("/group-types"),
		},
		{
			Name: "list_groups", Title: "List groups", Scope: "people:read", Access: accessRead,
			Description: "Groups of a type, like each workspace, with their properties.",
			Input:       obj(opt("group_type", str("Only this type.")), opt("search", str("Text in the key or properties."))),
			Run:         get("/groups", "group_type", "search"),
		},
		{
			Name: "update_group", Title: "Set properties of a group", Scope: "people:write", Access: accessWrite, Idempotent: true,
			Description: "Set properties of a group, which is created if it does not exist. The properties you do not give stay. Flag rules can read them, so this can change what the group gets.",
			Input:       obj(req("group_type", str("Group type.")), req("group_key", str("Key of the group.")), req("properties", dict("Properties to set."))),
			Run: func(c *Call) (any, error) {
				envs, err := c.environments()
				if err != nil {
					return nil, err
				}
				if err := c.liveTargeting(envs, func(source, ref string) bool {
					// A cohort can look at groups too.
					return strings.HasPrefix(source, "group:") || strings.HasPrefix(ref, "coh_")
				}); err != nil {
					return nil, err
				}
				return reply(c.api("POST", "/groups", nil, c.args))
			},
		},
		{
			Name: "list_cohorts", Title: "List cohorts", Scope: "people:read", Access: accessRead,
			Description: "Saved sets of people, with their conditions and size.", Run: get("/cohorts"),
		},
		{
			Name: "create_cohort", Title: "Create a cohort", Scope: "people:write", Access: accessWrite,
			Description: "Save a set of people by what they are and what they did. Use it in filters, funnels, flags and surveys.",
			Input:       obj(req("name", str("Name.")), opt("description", str("Who they are.")), req("definition", cohortDefinition())),
			Run:         func(c *Call) (any, error) { return reply(c.api("POST", "/cohorts", nil, c.args)) },
		},
		{
			Name: "update_cohort", Title: "Change a cohort", Scope: "people:write", Access: accessWrite, Idempotent: true,
			Description: "Change a cohort. Only what you give changes; the definition is replaced whole. If a production flag uses it, flags:release is needed too.",
			Input:       obj(req("id", str("Cohort id.")), opt("name", str("Name.")), opt("description", str("Description.")), opt("definition", cohortDefinition())),
			Run: func(c *Call) (any, error) {
				if c.has("definition") {
					if err := cohortGuard(c, map[string]any{"id": c.str("id")}); err != nil {
						return nil, err
					}
				}
				return reply(c.api("PATCH", "/cohorts/"+seg(c.str("id")), nil, c.pick("name", "description", "definition")))
			},
		},
		removal{tool: "delete_cohort", title: "Delete a cohort", kind: "cohort", scope: "people:write", path: "/cohorts", key: "cohorts", listTool: "list_cohorts",
			lost: "The people stay. Filters, flags and surveys that use it stop matching anyone.", guard: cohortGuard}.Tool(),

		{
			Name: "list_replays", Title: "List session replays", Scope: "replays:read", Access: accessRead,
			Description: "Recorded sessions: who, when, how long and whether there were errors.",
			Input: obj(opt("range", str(rangeHelp+" Default 30d.")), opt("limit", whole("Default 50.", 1, 500)), opt("distinct_id", str("Only this person.")),
				opt("with_errors", boo("Only sessions with errors."))),
			Run: func(c *Call) (any, error) {
				q := c.query("range")
				q.Set("limit", "500")
				res, err := c.api("GET", "/replays", q, nil)
				if err != nil {
					return nil, err
				}
				limit := 50
				if c.has("limit") {
					limit = c.integer("limit")
				}
				all, _ := res["replays"].([]any)
				out := []any{}
				for _, r := range all {
					m := r.(map[string]any)
					if c.str("distinct_id") != "" && m["distinct_id"] != c.str("distinct_id") || c.flag("with_errors") && m["has_errors"] != true {
						continue
					}
					if len(out) == limit {
						break
					}
					m["url"] = c.link(fmt.Sprintf("/replays/%v", m["id"]))
					out = append(out, m)
				}
				return object{"replays": out}, nil
			},
		},
		{
			Name: "get_replay", Title: "Read a session replay", Scope: "replays:read", Access: accessRead,
			Description: "What happened in a recorded session, in order: pages, clicks, events and errors. The url opens the video for a person.",
			Input:       obj(req("id", str("Replay id."))),
			Run: func(c *Call) (any, error) {
				res, err := c.api("GET", "/replays/"+seg(c.str("id"))+"/timeline", nil, nil)
				if err != nil {
					return nil, err
				}
				return object{"timeline": compactRows(res["timeline"]), "url": c.link("/replays/" + c.str("id"))}, nil
			},
		},
	}
}

func (c *Call) personByDistinctID(distinctID string) (string, error) {
	res, err := c.api("GET", "/persons", url.Values{"search": {distinctID}, "limit": {"200"}}, nil)
	if err != nil {
		return "", err
	}
	people, _ := res["persons"].([]any)
	for _, p := range people {
		m := p.(map[string]any)
		ids, _ := m["distinct_ids"].([]any)
		if id, ok := m["id"].(string); ok && slices.Contains(ids, any(distinctID)) {
			return id, nil
		}
	}
	return "", fail("not_found", "there is no person "+distinctID+" in "+c.project.Name, "Look for them with list_people.")
}

// cohortGuard asks for the permission to change production when a flag there
// uses the cohort.
func cohortGuard(c *Call, item map[string]any) error {
	envs, err := c.environments()
	if err != nil {
		return err
	}
	return c.liveTargeting(envs, func(_, cohort string) bool { return cohort != "" && cohort == item["id"] })
}

func errorTools() []*Tool {
	return []*Tool{
		{
			Name: "list_errors", Title: "List errors", Scope: "errors:read", Access: accessRead,
			Description: "Errors of the app, grouped, with how many times each happened and to how many people.",
			Input: obj(opt("status", enum("Default: all.", "open", "resolved", "ignored")), opt("search", str("Text in the title or where it happened.")),
				opt("limit", whole("Default 50.", 1, 200))),
			Run: get("/errors", "status", "search", "limit"),
		},
		{
			Name: "get_error", Title: "Open an error", Scope: "errors:read", Access: accessRead,
			Description: "One error with its latest occurrences: stack trace, page, browser, release, the flags that were on and the replay of the session. Use it to find and fix the cause in the code.",
			Input:       obj(req("id", str("Error id."))),
			Run: func(c *Call) (any, error) {
				res, err := c.api("GET", "/errors/"+seg(c.str("id")), nil, nil)
				if err != nil {
					return nil, err
				}
				events, _ := res["events"].([]any)
				if len(events) > 5 { // the rest say the same
					res["events_not_shown"] = len(events) - 5
					events = events[:5]
				}
				res["events"] = compactRows(events)
				res["url"] = c.link("/errors/" + c.str("id"))
				return res, nil
			},
		},
		{
			Name: "set_error_status", Title: "Resolve, ignore or reopen an error", Scope: "errors:write", Access: accessWrite, Idempotent: true,
			Description: "Mark an error resolved, ignored or open. Resolve it once the fix is live.",
			Input:       obj(req("id", str("Error id.")), req("status", enum("New status.", "open", "resolved", "ignored"))),
			Run: func(c *Call) (any, error) {
				if _, err := c.api("PATCH", "/errors/"+seg(c.str("id")), nil, c.pick("status")); err != nil {
					return nil, err
				}
				return object{"id": c.str("id"), "status": c.str("status")}, nil
			},
		},
		{
			Name: "list_source_maps", Title: "List source maps", Scope: "errors:read", Access: accessRead,
			Description: "Source maps uploaded, which turn minified stack traces into the original code.",
			Input:       obj(opt("release", str("Only this release."))), Run: get("/sourcemaps", "release"),
		},
		{
			Name: "upload_source_map", Title: "Upload a source map", Scope: "errors:write", Access: accessWrite, Idempotent: true,
			Description: "Upload one source map of a release, up to 10 MB. For every build, do it in CI with the secret key instead.",
			Input:       obj(req("release", str("Release, the same the SDK sends.")), req("filename", str("Name of the minified file, like app.min.js.")), req("content", str("Content of the .map file."))),
			Run:         func(c *Call) (any, error) { return reply(c.api("POST", "/sourcemaps", nil, c.args)) },
		},
	}
}

func surveyQuestions() object {
	return arr("Questions, in order.", obj(
		opt("id", str("Id. Keep it when changing a question, so its answers stay together.")),
		req("type", enum(`"nps" is 0 to 10, "rating" 1 to 5.`, "nps", "rating", "single_choice", "multi_choice", "yes_no", "open_text")),
		req("question", str("What to ask.")), opt("choices", strs("Options, for the choice types.")), opt("required", boo("It must be answered."))))
}

func surveyTargeting() object {
	return object{"type": "object", "description": "Who sees it, and where. Empty is everyone. It is replaced whole.", "additionalProperties": false, "properties": object{
		"url_contains": str("Text in the page URL."), "event_name": str("Show it after this event."), "flag_key": str("Only when this flag is on."),
		"flag_variant": str("Only for this variant of the flag."), "cohort_id": str("Only this cohort."),
	}}
}

func surveyTools() []*Tool {
	number := func(c *Call) {
		qs, _ := c.args["questions"].([]any)
		for i, q := range qs {
			if m := q.(map[string]any); m["id"] == nil {
				m["id"] = fmt.Sprintf("q%d", i+1)
			}
		}
	}
	return []*Tool{
		{
			Name: "list_surveys", Title: "List surveys", Scope: "surveys:read", Access: accessRead,
			Description: "Surveys with their questions, who sees them and how many answers they have.", Run: get("/surveys"),
		},
		{
			Name: "create_survey", Title: "Create a survey", Scope: "surveys:write", Access: accessWrite,
			Description: "Create a survey for the site or app. It stays off until active is true: with it, people start to see the survey at once.",
			Input: obj(req("name", str("Name, for the team.")), opt("description", str("What you want to learn.")), req("questions", surveyQuestions()),
				opt("targeting", surveyTargeting()), opt("active", boo("Show it now. Default false."))),
			Run: func(c *Call) (any, error) {
				number(c)
				return reply(c.api("POST", "/surveys", nil, c.args))
			},
		},
		{
			Name: "update_survey", Title: "Change a survey", Scope: "surveys:write", Access: accessWrite, Idempotent: true,
			Description: "Change a survey, or turn it on or off. Only what you give changes; questions and targeting are replaced whole.",
			Input: obj(req("id", str("Survey id.")), opt("name", str("Name.")), opt("description", str("Description.")), opt("questions", surveyQuestions()),
				opt("targeting", surveyTargeting()), opt("active", boo("Show it."))),
			Run: func(c *Call) (any, error) {
				cur, err := c.find("/surveys", "surveys", c.str("id"), "survey", "list_surveys")
				if err != nil {
					return nil, err
				}
				number(c)
				body := map[string]any{}
				for _, k := range []string{"name", "description", "questions", "targeting", "active"} {
					body[k] = cur[k]
					if v, ok := c.args[k]; ok {
						body[k] = v
					}
				}
				return reply(c.api("PATCH", "/surveys/"+seg(c.str("id")), nil, body))
			},
		},
		removal{tool: "delete_survey", title: "Delete a survey", kind: "survey", scope: "surveys:write", path: "/surveys", key: "surveys", listTool: "list_surveys",
			lost: "Every answer to it goes too. To stop showing it, turn it off with update_survey."}.Tool(),
		{
			Name: "list_survey_responses", Title: "Read survey answers", Scope: "surveys:read", Access: accessRead,
			Description: "Answers to a survey, the latest first, with the page and the flags of the person.",
			Input:       obj(req("id", str("Survey id.")), opt("limit", whole("Default 100.", 1, 500))),
			Run: func(c *Call) (any, error) {
				q := c.query("limit")
				if !c.has("limit") {
					q.Set("limit", "100")
				}
				return reply(c.api("GET", "/surveys/"+seg(c.str("id"))+"/responses", q, nil))
			},
		},
	}
}

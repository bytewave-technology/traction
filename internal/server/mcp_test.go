package server_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// agent is an MCP client: the smallest one that follows the protocol.
type agent struct {
	t      *testing.T
	url    string
	token  string
	modern bool // speaks 2026-07-28 and can ask the person
	header map[string]string
	used   map[string]bool
	renew  func() string // another token, for a test that makes more calls than one may
}

type rpcAnswer struct {
	status int
	header http.Header
	Result map[string]any `json:"result"`
	Error  *struct {
		Code    int            `json:"code"`
		Message string         `json:"message"`
		Data    map[string]any `json:"data"`
	} `json:"error"`
}

func (a *agent) rpc(method string, params map[string]any) rpcAnswer {
	a.t.Helper()
	if params == nil {
		params = map[string]any{}
	}
	version := "2025-11-25"
	if a.modern {
		version = "2026-07-28"
		params["_meta"] = map[string]any{
			"io.modelcontextprotocol/protocolVersion": version, "io.modelcontextprotocol/clientCapabilities": map[string]any{"elicitation": map[string]any{}},
		}
	}
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	req, _ := http.NewRequest("POST", a.url, bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+a.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("MCP-Protocol-Version", version)
	if a.modern {
		req.Header.Set("Mcp-Method", method)
		if name, ok := params["name"].(string); ok {
			req.Header.Set("Mcp-Name", name)
		}
	}
	for k, v := range a.header {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatalf("%s: %v", method, err)
	}
	defer res.Body.Close()
	out := rpcAnswer{status: res.StatusCode, header: res.Header}
	raw, _ := io.ReadAll(res.Body)
	if err := json.Unmarshal(raw, &out); err != nil {
		a.t.Fatalf("%s answered %d with %q", method, res.StatusCode, raw)
	}
	return out
}

// try calls a tool once and gives what it said, also when it failed.
func (a *agent) try(tool string, args map[string]any) (map[string]any, string) {
	a.t.Helper()
	if a.used != nil {
		a.used[tool] = true
	}
	res := a.rpc("tools/call", map[string]any{"name": tool, "arguments": args})
	if res.Error != nil {
		return nil, fmt.Sprintf("rpc %d (http %d): %s", res.Error.Code, res.status, res.Error.Message)
	}
	return parseAnswer(a.t, res.Result)
}

func parseAnswer(t *testing.T, result map[string]any) (map[string]any, string) {
	t.Helper()
	content, _ := result["content"].([]any)
	if len(content) == 0 {
		return result, ""
	}
	var out map[string]any
	raw := content[0].(map[string]any)["text"].(string)
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("the answer is not JSON: %q", raw)
	}
	if result["isError"] == true {
		e := out["error"].(map[string]any)
		return nil, fmt.Sprintf("%v: %v", e["code"], e["message"])
	}
	return out, ""
}

// call uses a tool to the end, saying yes to what it asks.
func (a *agent) call(tool string, args map[string]any) map[string]any {
	a.t.Helper()
	if a.renew != nil {
		a.token = a.renew()
	}
	out, failure := a.try(tool, args)
	if failure != "" {
		a.t.Fatalf("%s: %s", tool, failure)
	}
	if ticket, ok := out["confirmation"].(string); ok {
		again := map[string]any{"confirmation": ticket}
		for k, v := range args {
			again[k] = v
		}
		if out, failure = a.try(tool, again); failure != "" {
			a.t.Fatalf("%s, confirmed: %s", tool, failure)
		}
	}
	return out
}

func (a *agent) refused(want, tool string, args map[string]any) {
	a.t.Helper()
	out, failure := a.try(tool, args)
	if !strings.Contains(failure, want) {
		a.t.Fatalf("%s should fail with %q, got %q %v", tool, want, failure, out)
	}
}

func dig(t *testing.T, v any, path ...any) any {
	t.Helper()
	for _, p := range path {
		switch p := p.(type) {
		case string:
			m, ok := v.(map[string]any)
			if !ok || m[p] == nil {
				t.Fatalf("there is no %v in %v", p, v)
			}
			v = m[p]
		case int:
			l, ok := v.([]any)
			if !ok || len(l) <= p {
				t.Fatalf("there is no item %d in %v", p, v)
			}
			v = l[p]
		}
	}
	return v
}

func postJSON(t *testing.T, address string, body any) int {
	t.Helper()
	raw, _ := json.Marshal(body)
	res, err := http.Post(address, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

func readJSON(t *testing.T, res *http.Response, want int) map[string]any {
	t.Helper()
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != want {
		t.Fatalf("%s %s answered %d, not %d: %s", res.Request.Method, res.Request.URL.Path, res.StatusCode, want, raw)
	}
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out
}

// workspace is a server with one organization, for the tests of agents.
type workspace struct {
	*httptest.Server
	t       *testing.T
	owner   *http.Cookie
	project map[string]any
	org     string
	scopes  []string // every permission there is
}

func newWorkspace(t *testing.T) *workspace {
	ts, cookie, project, _ := setupFullTestServer(t)
	w := &workspace{Server: ts, t: t, owner: cookie, project: project, org: project["organization_id"].(string)}
	info := readJSON(t, doAuthed(t, "GET", ts.URL+"/api/orgs/"+w.org+"/agents", cookie, nil), 200)
	for _, r := range info["resources"].([]any) {
		m := r.(map[string]any)
		for _, a := range m["levels"].([]any) {
			w.scopes = append(w.scopes, m["key"].(string)+":"+a.(map[string]any)["action"].(string))
		}
	}
	return w
}

func (w *workspace) id() string { return w.project["id"].(string) }

func (w *workspace) agent(who *http.Cookie, scopes []string, projects ...string) *agent {
	w.t.Helper()
	res := readJSON(w.t, doAuthed(w.t, "POST", w.URL+"/api/orgs/"+w.org+"/agents/tokens", who, map[string]any{"name": "Test agent", "scopes": scopes, "project_ids": projects}), 201)
	return &agent{t: w.t, url: w.URL + "/mcp", token: res["token"].(string)}
}

func (w *workspace) signup(email string) *http.Cookie {
	w.t.Helper()
	raw, _ := json.Marshal(map[string]any{"email": email, "password": "Password123!", "name": "Person", "org_name": "Other", "project_name": "Other"})
	res, err := http.Post(w.URL+"/api/auth/signup", "application/json", bytes.NewReader(raw))
	if err != nil || res.StatusCode != 201 {
		w.t.Fatalf("signup: %v %v", err, res.StatusCode)
	}
	res.Body.Close()
	return res.Cookies()[0]
}

func (w *workspace) seed() {
	w.t.Helper()
	pub := w.project["public_write_key"].(string)
	now := time.Now().UTC()
	at := func(m int) string { return now.Add(-time.Duration(m) * time.Minute).Format(time.RFC3339Nano) }
	events := []map[string]any{
		{"event": "$identify", "distinct_id": "u1", "properties": map[string]any{"$anon_distinct_id": "anon1", "email": "ana@example.com", "plan": "pro"}, "timestamp": at(60)},
		{"event": "$groupidentify", "distinct_id": "u1", "properties": map[string]any{"$group_type": "company", "$group_key": "acme", "$group_set": map[string]any{"plan": "pro"}}, "timestamp": at(59)},
		{"event": "$pageview", "distinct_id": "u1", "session_id": "s1", "url": "https://shop.test/pricing", "pathname": "/pricing", "timestamp": at(50)},
		{"event": "signup", "distinct_id": "u1", "session_id": "s1", "properties": map[string]any{"plan": "pro", "total": 49, "$groups": map[string]any{"company": "acme"}}, "timestamp": at(40)},
		{"event": "$pageview", "distinct_id": "u2", "session_id": "s2", "url": "https://shop.test/", "pathname": "/", "timestamp": at(30)},
	}
	if code := postJSON(w.t, w.URL+"/ingest/batch", map[string]any{"api_key": pub, "events": events}); code >= 300 {
		w.t.Fatalf("events answered %d", code)
	}
	if code := postJSON(w.t, w.URL+"/ingest/error", map[string]any{"api_key": pub, "type": "TypeError", "message": "x is undefined", "stack_trace": "TypeError: x\n at a (https://shop.test/a.js:1:2)", "distinct_id": "u1", "session_id": "s1", "url": "https://shop.test/pricing"}); code >= 300 {
		w.t.Fatalf("error answered %d", code)
	}
	if code := postJSON(w.t, w.URL+"/ingest/replay", map[string]any{"api_key": pub, "session_id": "s1", "distinct_id": "u1", "events": []map[string]any{
		{"type": 4, "timestamp": now.Add(-50 * time.Minute).UnixMilli(), "data": map[string]any{"href": "https://shop.test/pricing", "width": 100, "height": 100}},
		{"type": 3, "timestamp": now.Add(-40 * time.Minute).UnixMilli(), "data": map[string]any{"source": 2, "type": 2, "id": 1}},
	}}); code >= 300 {
		w.t.Fatalf("replay answered %d", code)
	}
	time.Sleep(200 * time.Millisecond) // the flusher writes every 50 ms
}

type m = map[string]any
type l = []any

// Every tool of the catalog is used here at least once, as an agent would. A
// tool nobody tests fails the test.
func TestMCPEveryTool(t *testing.T) {
	w := newWorkspace(t)
	w.seed()
	w.signup("bia@example.com")
	a := w.agent(w.owner, w.scopes)
	a.used = map[string]bool{}
	a.renew = func() string { return w.agent(w.owner, w.scopes).token }

	// Context
	if role := dig(t, a.call("whoami", nil), "person", "role"); role != "owner" {
		t.Fatalf("role is %v", role)
	}
	a.call("list_projects", nil)
	if g := a.call("read_guide", m{"name": "setup"}); !strings.Contains(fmt.Sprint(g), "http://localhost:8080/sdk.js") {
		t.Fatalf("the guide does not have this server's address: %v", g)
	}

	// Analytics
	web := a.call("get_web_analytics", m{"range": "7d", "filters": l{m{"field": "page", "value": "/pricing"}}})
	_ = web
	if names := fmt.Sprint(a.call("list_event_names", nil)); !strings.Contains(names, "signup") {
		t.Fatalf("names: %s", names)
	}
	desc := a.call("describe_event", m{"event": "signup"})
	dig(t, desc, "event_properties", "plan", "samples", 0)
	ev := a.call("list_events", m{"event": "signup", "limit": 5})
	if dig(t, ev, "events", 0, "properties", "plan") != "pro" {
		t.Fatalf("events: %v", ev)
	}
	trend := a.call("query_trends", m{"series": l{m{"event": "$pageview", "math": "unique_users"}, m{"event": "signup", "math": "unique_users"}}, "formulas": l{"B / A * 100"}, "range": "7d", "compare_to_previous": true})
	if !strings.Contains(fmt.Sprint(trend), "50") {
		t.Fatalf("1 of 2 visitors signed up, the trend says %v", trend)
	}
	a.call("query_trends", m{"series": l{m{"event": "signup", "math": "unique_groups", "math_group_type": "company"}}, "breakdown": "plan", "filters": l{m{"source": "group", "group_type": "company", "property": "plan", "operator": "equals", "value": "pro"}}})
	a.call("query_funnel", m{"steps": l{"$pageview", "signup"}, "window_seconds": 86400})
	a.call("query_retention", m{"granularity": "week", "periods": 4, "start_event": "signup"})
	a.call("query_paths", m{"max_steps": 3})
	a.call("query_stickiness", m{"event_name": "$pageview"})
	a.call("run_sql", m{"query": "SELECT event_name, COUNT(*) AS n FROM events GROUP BY 1", "max_rows": 10})
	a.refused("invalid", "run_sql", m{"query": "DELETE FROM events"})
	for i, q := range sqlExamples(t, a) {
		if _, failure := a.try("run_sql", m{"query": q}); failure != "" {
			t.Fatalf("example %d of the sql guide: %s\n%s", i, failure, q)
		}
	}

	// Dashboards and insights
	dash := dig(t, a.call("create_dashboard", m{"name": "Growth"}), "dashboard", "id")
	ins := dig(t, a.call("create_insight", m{"name": "Signups", "kind": "trends", "dashboard_id": dash, "query_config": m{"series": l{m{"event": "signup"}}, "range": "7d"}}), "insight", "id")
	a.refused("query_config", "create_insight", m{"name": "x", "kind": "trends", "query_config": m{"events": l{"signup"}}})
	a.refused("not_found", "create_insight", m{"name": "x", "kind": "sql", "dashboard_id": "dash_none", "query_config": m{"query": "SELECT 1"}})
	a.call("update_dashboard", m{"id": dash, "pinned": true})
	a.call("update_insight", m{"id": ins, "name": "New signups"})
	open := a.call("get_dashboard", m{"id": dash, "run": true})
	if d := dig(t, open, "dashboard").(m); d["name"] != "Growth" || dig(t, d, "insights", 0, "result") == nil {
		t.Fatalf("dashboard: %v", open)
	}
	a.call("list_dashboards", nil)
	a.call("list_insights", m{"dashboard_id": dash})
	a.call("run_insight", m{"id": ins, "range": "30d"})
	a.call("delete_insight", m{"id": ins})
	a.call("delete_dashboard", m{"id": dash})

	// Dictionary
	a.call("update_event_definition", m{"event_name": "signup", "description": "Finished sign up", "verified": true})
	if d := fmt.Sprint(a.call("list_event_definitions", nil)); !strings.Contains(d, "Finished sign up") {
		t.Fatalf("definitions: %s", d)
	}
	act := dig(t, a.call("create_action", m{"name": "Interested", "steps": l{m{"event_name": "$pageview", "url_contains": "/pricing"}}}), "action", "id")
	upd := a.call("update_action", m{"id": act, "description": "Saw the prices"})
	if dig(t, upd, "action", "name") != "Interested" || dig(t, upd, "action", "steps", 0, "url_contains") != "/pricing" {
		t.Fatalf("a partial update lost data: %v", upd)
	}
	a.call("list_actions", nil)
	a.call("delete_action", m{"id": act})

	// People
	person := dig(t, a.call("list_people", m{"search": "ana@example.com"}), "persons", 0, "id")
	byID, byDistinct := a.call("get_person", m{"id": person}), a.call("get_person", m{"id": "u1"})
	if dig(t, byID, "person", "id") != dig(t, byDistinct, "person", "id") {
		t.Fatal("a person is not found by distinct id")
	}
	a.refused("not_found", "get_person", m{"id": "nobody"})
	a.call("list_group_types", nil)
	a.call("update_group", m{"group_type": "company", "group_key": "acme", "properties": m{"seats": 9}})
	if g := fmt.Sprint(a.call("list_groups", m{"group_type": "company"})); !strings.Contains(g, "seats") {
		t.Fatalf("groups: %s", g)
	}
	coh := dig(t, a.call("create_cohort", m{"name": "Pro", "definition": m{"match": "all", "conditions": l{m{"kind": "property", "property": "plan", "operator": "equals", "value": "pro"}}}}), "cohort", "id")
	a.call("update_cohort", m{"id": coh, "name": "Pro plan"})
	if c := a.call("list_cohorts", nil); dig(t, c, "cohorts", 0, "definition", "conditions", 0, "value") != "pro" {
		t.Fatalf("cohorts: %v", c)
	}
	replay := dig(t, a.call("list_replays", m{"distinct_id": "u1"}), "replays", 0, "id")
	a.call("get_replay", m{"id": replay})

	// Flags
	a.call("create_flag", m{"key": "new-checkout", "tags": l{"shop"}, "temporary": true})
	set := a.call("set_flag_rollout", m{"flag": "new-checkout", "environment": "production", "enabled": true, "rollout_percent": 0, "off_variant": "false", "default_variant": "true", "reason": "First step", "rules": l{
		m{"description": "Company", "conditions": l{m{"source": "group:company", "property": "plan", "operator": "equals", "value": "pro"}}, "variant": "true"},
		m{"description": "Cohort", "conditions": l{m{"operator": "in_cohort", "value": coh}}, "variant": "true", "rollout_percent": 100},
	}})
	if dig(t, set, "after", "rules", 1, "rollout_percent") != 100.0 {
		t.Fatalf("after: %v", set)
	}
	value := func(args m) any {
		t.Helper()
		args["flag"] = "new-checkout"
		return dig(t, a.call("test_flag", args), "result", "variant")
	}
	if v := value(m{"distinct_id": "u9", "groups": m{"company": m{"plan": "pro"}}}); v != "true" {
		t.Fatalf("someone of a pro company gets %v", v)
	}
	if v := value(m{"distinct_id": "u9"}); v != "false" {
		t.Fatalf("a stranger gets %v", v)
	}
	a.refused("source must be", "set_flag_rollout", m{"flag": "new-checkout", "environment": "production", "rules": l{m{"conditions": l{m{"source": "group", "property": "plan", "operator": "equals", "value": "pro"}}}}})
	a.refused("has no variant", "set_flag_rollout", m{"flag": "new-checkout", "environment": "production", "default_variant": "blue"})
	a.refused("not 100", "set_flag_rollout", m{"flag": "new-checkout", "environment": "production", "variant_weights": m{"true": 30, "false": 30}})
	a.call("set_flag_rollout", m{"flag": "new-checkout", "environment": "production", "variant_weights": m{"true": 30, "false": 70}})
	hist := a.call("list_flag_history", m{"flag": "new-checkout"})
	version := dig(t, hist, "revisions", 1, "version")
	if !strings.Contains(fmt.Sprint(hist), "First step (through Test agent)") {
		t.Fatalf("the history does not say that an agent did it: %v", hist)
	}
	a.call("rollback_flag", m{"flag": "new-checkout", "environment": "production", "version": version})
	a.call("update_flag", m{"flag": "new-checkout", "description": "The new checkout"})
	flag := a.call("get_flag", m{"flag": "new-checkout"})
	if dig(t, flag, "flag", "description") != "The new checkout" || dig(t, flag, "flag", "tags", 0) != "shop" {
		t.Fatalf("flag: %v", flag)
	}
	a.call("create_environment", m{"key": "preview"})
	a.call("copy_flag_config", m{"flag": "new-checkout", "from": "production", "to": "preview"})
	a.call("list_flags", m{"environment": "preview"})
	sg := dig(t, a.call("create_segment", m{"key": "team", "conditions": l{m{"property": "email", "operator": "ends_with", "value": "@example.com"}}}), "segment", "id")
	sgu := a.call("update_segment", m{"id": sg, "name": "Our team"})
	if dig(t, sgu, "segment", "conditions", 0, "value") != "@example.com" {
		t.Fatalf("a partial update lost the conditions: %v", sgu)
	}
	a.call("list_segments", nil)
	a.call("delete_segment", m{"id": sg})
	a.call("archive_flag", m{"flag": "new-checkout"})
	a.call("archive_flag", m{"flag": "new-checkout", "archived": false})

	// Experiments
	met := dig(t, a.call("create_metric", m{"name": "Signed up", "event_name": "signup"}), "metric", "id")
	mu := a.call("update_metric", m{"id": met, "description": "Main one"})
	if dig(t, mu, "metric", "event_name") != "signup" {
		t.Fatalf("metric: %v", mu)
	}
	a.refused("funnel_steps", "create_metric", m{"name": "x", "type": "funnel"})
	a.call("list_metrics", nil)
	a.call("calculate_sample_size", m{"metric_id": met, "minimum_change_percent": 10})
	a.call("calculate_sample_size", m{"baseline_percent": 5, "significance_level": 0.05, "power": 0.8, "variants": 2})
	ns := dig(t, a.call("create_namespace", m{"key": "checkout"}), "namespace", "id")
	a.call("create_flag", m{"key": "button"})
	exp := dig(t, a.call("create_experiment", m{"name": "Button", "flag": "button", "metrics": l{m{"metric_id": met, "role": "primary"}}, "traffic_percent": 100,
		"variants": l{m{"key": "false", "percent": 50, "control": true}, m{"key": "true", "percent": 50}}}), "experiment", "id")
	a.refused("primary", "create_experiment", m{"name": "x", "flag": "button", "metrics": l{}})
	started := a.call("set_experiment_status", m{"id": exp, "action": "start"})
	if dig(t, started, "experiment", "status") != "running" {
		t.Fatalf("experiment: %v", started)
	}
	list := a.call("list_experiments", nil)
	if dig(t, list, "experiments", 0, "variants", 0, "weight_percent") != 50.0 {
		t.Fatalf("experiments: %v", list)
	}
	a.call("get_experiment_results", m{"id": exp})
	a.call("ship_experiment", m{"id": exp, "variant": "true"})
	a.call("delete_experiment", m{"id": exp})
	a.call("list_namespaces", nil)
	a.call("delete_namespace", m{"id": ns})
	a.call("delete_metric", m{"id": met})
	a.call("delete_flag", m{"flag": "new-checkout"})
	a.call("delete_cohort", m{"id": coh})

	// Errors
	issue := dig(t, a.call("list_errors", m{"status": "open"}), "issues", 0, "id")
	a.call("get_error", m{"id": issue})
	a.call("set_error_status", m{"id": issue, "status": "resolved"})
	big := `{"version":3,"sources":["a.ts"],"names":[],"mappings":"AAAA","sourcesContent":["` + strings.Repeat("x", 2<<20) + `"]}`
	a.call("upload_source_map", m{"release": "1.0", "filename": "a.js", "content": big})
	a.call("list_source_maps", m{"release": "1.0"})

	// Surveys
	sv := dig(t, a.call("create_survey", m{"name": "NPS", "questions": l{m{"type": "nps", "question": "Would you recommend us?"}}}), "survey", "id")
	su := a.call("update_survey", m{"id": sv, "active": true})
	if dig(t, su, "survey", "questions", 0, "type") != "nps" {
		t.Fatalf("survey: %v", su)
	}
	postJSON(t, w.URL+"/ingest/survey", m{"api_key": w.project["public_write_key"], "survey_id": sv, "distinct_id": "u1", "answers": m{"q1": 9}})
	if r := a.call("list_survey_responses", m{"id": sv}); dig(t, r, "responses", 0, "answers", "q1") != 9.0 {
		t.Fatalf("answers: %v", r)
	}
	a.call("list_surveys", nil)
	a.call("delete_survey", m{"id": sv})

	// Project
	up := a.call("update_project", m{"timezone": "America/Sao_Paulo", "replay_sample_percent": 25, "name": "Core"})
	if dig(t, up, "settings", "timezone") != "America/Sao_Paulo" || dig(t, up, "settings", "replay_sample_rate") != 0.25 {
		t.Fatalf("settings: %v", up)
	}
	a.call("set_data_retention", m{"days": 90})
	pr := a.call("get_project", nil)
	if dig(t, pr, "settings", "timezone") != "America/Sao_Paulo" || dig(t, pr, "settings", "retention_days") != 90.0 {
		t.Fatalf("a change of one setting lost another: %v", pr)
	}
	secret := w.project["secret_api_key"].(string)
	if strings.Contains(fmt.Sprint(pr), ":sk_") {
		t.Fatalf("a secret key leaked: %v", pr)
	}
	if k := a.call("reveal_keys", nil); dig(t, k, "secret_key") != secret {
		t.Fatalf("keys: %v", k)
	}
	a.call("send_test_event", nil)
	rot := a.call("rotate_keys", nil)
	if k := dig(t, rot, "secret_key"); k == secret || !strings.HasPrefix(k.(string), "sk_") {
		t.Fatalf("rotated: %v", rot)
	}
	dig(t, a.call("rotate_keys", m{"environment": "preview"}), "secret_key")

	hits := 0
	hook := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits++ }))
	defer hook.Close()
	al := dig(t, a.call("create_alert", m{"url": hook.URL, "events": l{"error.created"}, "secret": "whsec"}), "webhook", "id")
	alu := a.call("update_alert", m{"id": al, "name": "Errors"})
	if dig(t, alu, "webhook", "enabled") != true || dig(t, alu, "webhook", "events", 0) != "error.created" {
		t.Fatalf("alert: %v", alu)
	}
	if s := fmt.Sprint(a.call("list_alerts", nil)); strings.Contains(s, "whsec") || !strings.Contains(s, "has_secret") {
		t.Fatalf("the secret of an alert leaked: %s", s)
	}
	a.call("test_alert", m{"id": al})
	if hits == 0 {
		t.Fatal("the test alert did not arrive")
	}
	a.call("delete_alert", m{"id": al})

	// Organization
	a.call("set_member", m{"email": "bia@example.com", "role": "member"})
	if s := fmt.Sprint(a.call("list_members", nil)); !strings.Contains(s, "bia@example.com") {
		t.Fatalf("members: %s", s)
	}
	a.call("remove_member", m{"email": "bia@example.com"})
	px := dig(t, a.call("create_proxy_domain", m{"domain": "t.example.com"}), "proxy", "id")
	a.call("list_proxy_domains", nil)
	a.try("verify_proxy_domain", m{"id": px}) // there is no DNS record
	a.call("delete_proxy_domain", m{"id": px})
	a.call("get_usage", nil)
	a.call("list_plans", nil)
	a.try("create_billing_link", m{"kind": "portal"}) // there is no Stripe here
	a.try("backup_server", nil)                       // the database is in memory
	a.call("prune_old_data", nil)
	a.call("create_project", m{"name": "Second"})
	a.refused("which_project", "list_flags", nil)
	a.call("create_demo_project", nil)
	a.refused("does not match", "delete_project", m{"project": "Second", "name": "Core"})
	a.call("delete_project", m{"project": "Second", "name": "Second"})

	for _, tool := range a.rpc("tools/list", nil).Result["tools"].([]any) {
		if name := tool.(m)["name"].(string); !a.used[name] {
			t.Errorf("no test uses %s", name)
		}
	}
}

// sqlExamples are the queries of the sql guide: an example that fails teaches
// every agent to fail.
func sqlExamples(t *testing.T, a *agent) []string {
	t.Helper()
	guide := fmt.Sprint(a.call("read_guide", m{"name": "sql"}))
	var out []string
	for i, part := range strings.Split(guide, "```") {
		if q, ok := strings.CutPrefix(part, "sql\n"); ok && i%2 == 1 {
			out = append(out, q)
		}
	}
	if len(out) < 2 {
		t.Fatalf("the sql guide has %d examples", len(out))
	}
	return out
}

func TestMCPPermissions(t *testing.T) {
	w := newWorkspace(t)
	w.seed()
	owner := w.agent(w.owner, w.scopes)
	owner.call("create_flag", m{"key": "pay"})
	second := dig(t, owner.call("create_project", m{"name": "Second"}), "project", "id").(string)
	coh := dig(t, owner.call("create_cohort", m{"project": "Core", "name": "Pro", "definition": m{"match": "all", "conditions": l{m{"kind": "property", "property": "plan", "operator": "equals", "value": "pro"}}}}), "cohort", "id")

	t.Run("scopes", func(t *testing.T) {
		a := w.agent(w.owner, []string{"flags:write", "people:write"}, w.id())
		a.t = t
		names := fmt.Sprint(a.rpc("tools/list", nil).Result)
		if !strings.Contains(names, "set_flag_rollout") || strings.Contains(names, "delete_flag") || strings.Contains(names, "query_trends") {
			t.Fatal("the list of tools does not follow the permissions")
		}
		a.refused("missing_permission", "query_trends", m{"series": l{m{"event": "signup"}}})
		a.call("set_flag_rollout", m{"flag": "pay", "environment": "development", "enabled": true})
		a.refused("missing_permission", "set_flag_rollout", m{"flag": "pay", "environment": "production", "enabled": true})
		a.refused("missing_permission", "update_flag", m{"flag": "pay", "salt": "x"})
		a.call("update_cohort", m{"id": coh, "definition": m{"match": "any", "conditions": l{m{"kind": "property", "property": "plan", "operator": "exists"}}}})

		// A cohort that a production flag uses decides who gets the flag.
		owner.call("set_flag_rollout", m{"project": "Core", "flag": "pay", "environment": "production", "enabled": true, "rules": l{m{"conditions": l{m{"operator": "in_cohort", "value": coh}}, "variant": "true"}}})
		a.refused("missing_permission", "update_cohort", m{"id": coh, "definition": m{"match": "any", "conditions": l{m{"kind": "property", "property": "email", "operator": "exists"}}}})
		a.call("update_cohort", m{"id": coh, "name": "Renamed"})
		a.refused("missing_permission", "delete_cohort", m{"id": coh})
		// The same for a group, which that cohort could look at.
		a.refused("missing_permission", "update_group", m{"group_type": "company", "group_key": "acme", "properties": m{"plan": "pro"}})
	})

	t.Run("projects", func(t *testing.T) {
		a := w.agent(w.owner, w.scopes, second)
		a.t = t
		a.refused("not_found", "list_flags", m{"project": w.id()})
		a.refused("project_only", "list_members", nil)
		a.refused("project_only", "create_project", m{"name": "Third"})
		if s := fmt.Sprint(a.call("list_projects", nil)); strings.Contains(s, w.id()) {
			t.Fatalf("a project out of reach shows: %s", s)
		}
		a.call("list_flags", nil) // one project: no need to say which
	})

	t.Run("sql needs its own permission", func(t *testing.T) {
		ins := dig(t, owner.call("create_insight", m{"project": "Core", "name": "Raw", "kind": "sql", "query_config": m{"query": "SELECT id FROM persons"}}), "insight", "id")
		a := w.agent(w.owner, []string{"insights:write"}, w.id())
		a.t = t
		a.refused("missing_permission", "run_insight", m{"id": ins})
		a.refused("missing_permission", "create_insight", m{"name": "x", "kind": "sql", "query_config": m{"query": "SELECT 1"}})
	})

	t.Run("role", func(t *testing.T) {
		vera := w.signup("vera@example.com")
		owner.call("set_member", m{"email": "vera@example.com", "role": "admin"})
		a := w.agent(vera, w.adminScopes())
		a.t = t
		a.refused("only an owner", "set_member", m{"email": "owner@paas.dev", "role": "viewer", "confirmation": a.ticket("set_member", m{"email": "owner@paas.dev", "role": "viewer"})})
		owner.call("set_member", m{"email": "vera@example.com", "role": "viewer"})
		a.call("list_flags", m{"project": "Core"})
		a.refused("role_too_low", "create_flag", m{"project": "Core", "key": "x"})
		res := doAuthed(t, "POST", w.URL+"/api/orgs/"+w.org+"/agents/tokens", vera, m{"name": "x", "scopes": l{"flags:write"}})
		readJSON(t, res, 400)
		readJSON(t, doAuthed(t, "PUT", w.URL+"/api/orgs/"+w.org+"/agents/policy", vera, m{"policy": "off"}), 403)
		mine := readJSON(t, doAuthed(t, "GET", w.URL+"/api/orgs/"+w.org+"/agents", vera, nil), 200)["agents"].([]any)
		if len(mine) != 1 {
			t.Fatalf("a viewer sees %d agents, not only their own", len(mine))
		}
		owner.call("remove_member", m{"email": "vera@example.com"})
		if res := a.rpc("tools/list", nil); res.status != 401 {
			t.Fatalf("someone who left still gets %d", res.status)
		}
	})

	t.Run("limits a client sets", func(t *testing.T) {
		a := *owner
		a.t, a.header = t, map[string]string{"X-Traction-Read-Only": "true", "X-Traction-Project": "Core"}
		if s := fmt.Sprint(a.rpc("tools/list", nil).Result); strings.Contains(s, "create_flag") || !strings.Contains(s, "list_flags") {
			t.Fatal("read only still offers changes")
		}
		a.refused("read_only", "create_flag", m{"key": "x"})
		a.call("list_flags", nil)
		a.header = nil
		a.url = w.URL + "/mcp?toolsets=flags"
		a.refused("there is no tool", "list_people", nil)
		a.url = w.URL + "/mcp?toolsets=nope"
		if res := a.rpc("tools/list", nil); res.status != 400 {
			t.Fatalf("an unknown toolset answers %d", res.status)
		}
		a.url = w.URL + "/mcp?mode=compact"
		if n := len(a.rpc("tools/list", nil).Result["tools"].([]any)); n > 8 {
			t.Fatalf("compact mode has %d tools", n)
		}
		dig(t, a.call("find_tools", m{"query": "create flag"}), "tools", 0, "inputSchema")
		a.call("run_read_tool", m{"tool": "list_flags", "arguments": m{"project": "Core"}})
		a.refused("changes data", "run_read_tool", m{"tool": "create_flag", "arguments": m{}})
	})

	t.Run("policy", func(t *testing.T) {
		set := func(p string) {
			readJSON(t, doAuthed(t, "PUT", w.URL+"/api/orgs/"+w.org+"/agents/policy", w.owner, m{"policy": p}), 200)
		}
		a := *owner
		a.t = t
		set("read_only")
		a.refused("read_only", "create_flag", m{"project": "Core", "key": "x"})
		a.call("list_flags", m{"project": "Core"})
		set("off")
		if res := a.rpc("tools/list", nil); res.status != 403 {
			t.Fatalf("policy off answers %d", res.status)
		}
		set("full")
		a.call("create_flag", m{"project": "Core", "key": "x"})
	})

	t.Run("activity and revoking", func(t *testing.T) {
		a := w.agent(w.owner, []string{"flags:write"})
		a.t = t
		a.call("create_flag", m{"project": "Core", "key": "logged"})
		log := readJSON(t, doAuthed(t, "GET", w.URL+"/api/orgs/"+w.org+"/agents/activity?changes=true", w.owner, nil), 200)
		first := dig(t, log, "activity", 0).(m)
		if first["tool"] != "create_flag" || first["status"] != "ok" || first["project_name"] != "Core" || !strings.Contains(fmt.Sprint(first["arguments"]), "logged") {
			t.Fatalf("activity: %v", first)
		}
		agents := readJSON(t, doAuthed(t, "GET", w.URL+"/api/orgs/"+w.org+"/agents", w.owner, nil), 200)["agents"].([]any)
		for _, g := range agents {
			if strings.Contains(fmt.Sprint(g), a.token) {
				t.Fatal("the token can be read again")
			}
			readJSON(t, doAuthed(t, "DELETE", w.URL+"/api/orgs/"+w.org+"/agents/"+g.(m)["id"].(string), w.owner, nil), 200)
		}
		if res := a.rpc("tools/list", nil); res.status != 401 {
			t.Fatalf("a revoked token answers %d", res.status)
		}
	})
}

// adminScopes leaves out what only an owner can give.
func (w *workspace) adminScopes() []string {
	var out []string
	for _, s := range w.scopes {
		if s != "maintenance:write" && s != "project:delete" {
			out = append(out, s)
		}
	}
	return out
}

func (a *agent) ticket(tool string, args map[string]any) string {
	a.t.Helper()
	out, failure := a.try(tool, args)
	if failure != "" {
		a.t.Fatalf("%s: %s", tool, failure)
	}
	return dig(a.t, out, "confirmation").(string)
}

func TestMCPConfirmation(t *testing.T) {
	w := newWorkspace(t)
	a := w.agent(w.owner, w.scopes)
	for _, k := range []string{"one", "two", "three"} {
		a.call("create_flag", m{"key": k})
	}
	ticket := a.ticket("delete_flag", m{"flag": "one"})
	a.refused("confirmation_invalid", "delete_flag", m{"flag": "two", "confirmation": ticket})
	if n := len(dig(t, a.call("list_flags", nil), "flags").([]any)); n != 3 {
		t.Fatalf("a flag was deleted with nobody agreeing: %d left", n)
	}
	if _, failure := a.try("delete_flag", m{"flag": "one", "confirmation": ticket}); failure != "" {
		t.Fatal(failure)
	}
	a.refused("confirmation_invalid", "delete_flag", m{"flag": "one", "confirmation": ticket})

	// An app that can ask the person asks them, and the agent cannot answer.
	b := *a
	b.modern = true
	ask := func() map[string]any {
		t.Helper()
		res := b.rpc("tools/call", m{"name": "delete_flag", "arguments": m{"flag": "two"}}).Result
		if res["resultType"] != "input_required" || !strings.Contains(fmt.Sprint(dig(t, res, "inputRequests", "confirm", "params", "message")), "two") {
			t.Fatalf("the person was not asked: %v", res)
		}
		return res
	}
	answer := func(asked map[string]any, action string) map[string]any {
		return b.rpc("tools/call", m{"name": "delete_flag", "arguments": m{"flag": "two"}, "requestState": asked["requestState"],
			"inputResponses": m{"confirm": m{"action": action, "content": m{}}}}).Result
	}
	asked := ask()
	b.rpc("tools/call", m{"name": "delete_flag", "arguments": m{"flag": "two", "confirmation": asked["requestState"]}})
	if out, _ := parseAnswer(t, answer(ask(), "decline")); out["status"] != "declined" {
		t.Fatalf("declined: %v", out)
	}
	if n := len(dig(t, a.call("list_flags", nil), "flags").([]any)); n != 2 {
		t.Fatalf("%d flags left, not 2", n)
	}
	if out, failure := parseAnswer(t, answer(ask(), "accept")); out["deleted"] != "two" {
		t.Fatalf("accepted: %v %s", out, failure)
	}
}

func TestMCPProtocol(t *testing.T) {
	w := newWorkspace(t)
	old := w.agent(w.owner, []string{"flags:read"})
	hello := old.rpc("initialize", m{"protocolVersion": "2025-06-18", "capabilities": m{}, "clientInfo": m{"name": "t", "version": "1"}})
	if hello.Result["protocolVersion"] != "2025-06-18" || hello.Result["ttlMs"] != nil {
		t.Fatalf("initialize: %v", hello)
	}
	now := *old
	now.modern = true
	disc := now.rpc("server/discover", nil).Result
	if disc["resultType"] != "complete" || disc["ttlMs"] == nil || dig(t, disc, "_meta", "io.modelcontextprotocol/serverInfo", "name") != "traction" {
		t.Fatalf("discover: %v", disc)
	}
	for _, method := range []string{"tools/list", "resources/list", "resources/templates/list", "prompts/list"} {
		if res := now.rpc(method, nil); res.Error != nil || res.Result["cacheScope"] == nil {
			t.Fatalf("%s: %+v", method, res)
		}
	}
	if res := now.rpc("prompts/get", m{"name": "flags", "arguments": m{"task": "Launch it"}}); !strings.Contains(fmt.Sprint(res.Result), "Launch it") {
		t.Fatalf("prompts/get: %+v", res)
	}
	if res := old.rpc("resources/read", m{"uri": "traction://guides/flags"}); !strings.Contains(fmt.Sprint(res.Result), "set_flag_rollout") {
		t.Fatalf("resources/read: %+v", res)
	}
	if res := old.rpc("resources/read", m{"uri": "traction://guides/../server"}); res.Error == nil || res.Error.Code != -32602 {
		t.Fatalf("an unknown resource: %+v", res)
	}
	if res := now.rpc("nope", nil); res.status != 404 || res.Error.Code != -32601 {
		t.Fatalf("an unknown method: %+v", res)
	}
	now.header = map[string]string{"Mcp-Method": "ping"}
	if res := now.rpc("tools/list", nil); res.status != 400 || res.Error.Code != -32020 {
		t.Fatalf("headers that differ from the body: %+v", res)
	}
	now.header = map[string]string{"Origin": "https://evil.example"}
	req, _ := http.NewRequest("POST", now.url, strings.NewReader("{}"))
	req.Header.Set("Origin", "https://evil.example")
	if res, err := http.DefaultClient.Do(req); err != nil || res.StatusCode != 403 {
		t.Fatalf("another site may call the server: %v %v", res.StatusCode, err)
	}
	bad := *old
	bad.token = "trpat_wrong"
	if res := bad.rpc("tools/list", nil); res.status != 401 || !strings.Contains(res.header.Get("WWW-Authenticate"), "/.well-known/oauth-protected-resource") {
		t.Fatalf("a wrong token: %+v", res)
	}
	// An agent's token opens nothing but the MCP server.
	req, _ = http.NewRequest("GET", w.URL+"/api/orgs", nil)
	req.Header.Set("Authorization", "Bearer "+old.token)
	if res, err := http.DefaultClient.Do(req); err != nil || res.StatusCode != 401 {
		t.Fatalf("the token opens the API: %v %v", res.StatusCode, err)
	}
}

func TestMCPOAuth(t *testing.T) {
	w := newWorkspace(t)
	quiet := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	form := func(path string, v url.Values) (int, map[string]any) {
		t.Helper()
		res, err := http.PostForm(w.URL+path, v)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}
	meta := readJSON(t, doAuthed(t, "GET", w.URL+"/.well-known/oauth-protected-resource/mcp", w.owner, nil), 200)
	resource := meta["resource"].(string)
	server := readJSON(t, doAuthed(t, "GET", w.URL+"/.well-known/oauth-authorization-server", w.owner, nil), 200)
	if server["authorization_endpoint"] != "http://localhost:8080/oauth/authorize" {
		t.Fatalf("metadata: %v", server)
	}
	readJSON(t, doAuthed(t, "GET", w.URL+"/.well-known/openid-configuration-x", w.owner, nil), 404)

	const back = "http://127.0.0.1:7777/callback"
	client := readJSON(t, doAuthed(t, "POST", w.URL+"/oauth/register", w.owner, m{"client_name": "Test app", "redirect_uris": l{back}, "token_endpoint_auth_method": "none"}), 201)["client_id"].(string)
	verifier := strings.Repeat("v", 50)
	sum := sha256.Sum256([]byte(verifier))
	ask := func(scope string) string {
		t.Helper()
		q := url.Values{"response_type": {"code"}, "client_id": {client}, "redirect_uri": {back}, "state": {"st"}, "scope": {scope}, "resource": {resource},
			"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}}
		res, err := quiet.Get(w.URL + "/oauth/authorize?" + q.Encode())
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		to, _ := url.Parse(res.Header.Get("Location"))
		if to == nil || to.Path != "/app/connect" {
			t.Fatalf("authorize went to %v (%d)", to, res.StatusCode)
		}
		return to.Query().Get("request")
	}
	approve := func(body map[string]any) url.Values {
		t.Helper()
		res := readJSON(t, doAuthed(t, "POST", w.URL+"/api/connect", w.owner, body), 200)
		to, _ := url.Parse(res["redirect_to"].(string))
		if !strings.HasPrefix(to.String(), back) || to.Query().Get("state") != "st" {
			t.Fatalf("back to %v", to)
		}
		return to.Query()
	}

	request := ask("flags:read flags:write")
	info := readJSON(t, doAuthed(t, "GET", w.URL+"/api/connect?request="+url.QueryEscape(request), w.owner, nil), 200)
	if dig(t, info, "client", "name") != "Test app" || dig(t, info, "client", "on_this_computer") != true || fmt.Sprint(info["scopes"]) != "[flags:write]" {
		t.Fatalf("consent: %v", info)
	}
	// Another site cannot agree for the person.
	req, _ := http.NewRequest("POST", w.URL+"/api/connect", strings.NewReader(`{"allow":true}`))
	req.AddCookie(w.owner)
	req.Header.Set("Origin", "https://evil.example")
	if res, _ := http.DefaultClient.Do(req); res.StatusCode != 403 {
		t.Fatalf("consent from another site answers %d", res.StatusCode)
	}
	if q := approve(m{"request": request, "allow": false}); q.Get("error") != "access_denied" {
		t.Fatalf("denied: %v", q)
	}
	grant := m{"request": request, "allow": true, "organization_id": w.org, "scopes": l{"flags:read"}, "project_ids": l{w.id()}}
	code := approve(grant).Get("code")
	exchange := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "client_id": {client}, "redirect_uri": {back}, "code_verifier": {verifier}, "resource": {resource}}
	wrong := url.Values{}
	for k, v := range exchange {
		wrong[k] = v
	}
	wrong.Set("code_verifier", strings.Repeat("w", 50))
	if status, out := form("/oauth/token", wrong); status != 400 {
		t.Fatalf("a wrong verifier answers %d %v", status, out)
	}
	status, tokens := form("/oauth/token", exchange)
	if status != 200 { // the wrong try may have spent the code
		exchange.Set("code", approve(m{"request": ask("flags:read"), "allow": true, "organization_id": w.org, "scopes": l{"flags:read"}, "project_ids": l{w.id()}}).Get("code"))
		if status, tokens = form("/oauth/token", exchange); status != 200 {
			t.Fatalf("token: %d %v", status, tokens)
		}
	}
	if tokens["scope"] != "flags:read" {
		t.Fatalf("the person gave flags:read, the token has %v", tokens["scope"])
	}
	a := &agent{t: t, url: w.URL + "/mcp", token: tokens["access_token"].(string)}
	a.call("list_flags", nil)

	// What is missing sends the app back to the person, with the scope to ask.
	res := a.rpc("tools/call", m{"name": "create_flag", "arguments": m{"key": "x"}})
	if h := res.header.Get("WWW-Authenticate"); res.status != 403 || !strings.Contains(h, "insufficient_scope") || !strings.Contains(h, "flags:write") {
		t.Fatalf("step up: %d %q", res.status, h)
	}
	// An app that only renews its token and tries again gets words, not a 403.
	a.refused("missing_permission", "create_flag", m{"key": "x"})

	refresh := url.Values{"grant_type": {"refresh_token"}, "client_id": {client}, "refresh_token": {tokens["refresh_token"].(string)}}
	status, second := form("/oauth/token", refresh)
	if status != 200 {
		t.Fatalf("refresh: %d %v", status, second)
	}
	a.token = second["access_token"].(string)
	a.call("list_flags", nil)
	// Signing out of the app stops everything it had.
	if status, _ := form("/oauth/revoke", url.Values{"token": {second["refresh_token"].(string)}, "client_id": {client}}); status != 200 {
		t.Fatalf("revoke answers %d", status)
	}
	if res := a.rpc("tools/list", nil); res.status != 401 {
		t.Fatalf("after revoking, the connection still answers %d", res.status)
	}
}

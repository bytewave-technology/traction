package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/traction-analytics/traction/internal/access"
	"github.com/traction-analytics/traction/internal/auth"
	"github.com/traction-analytics/traction/internal/store"
)

// What a tool does to the data.
const (
	accessRead        = "read"
	accessWrite       = "write"
	accessDestructive = "destructive"
)

// reach is what a tool works on.
type reach int

const (
	onProject reach = iota // one project: the tool takes a "project" argument
	onOrg                  // the organization: a grant limited to projects cannot use it
	onNothing              // the connection itself
)

// Tool is one thing an agent can do.
type Tool struct {
	Name        string
	Title       string
	Description string
	// Scope is the permission it needs. Or is another that does as well.
	Scope string
	Or    string
	// Role is the lowest role that can use it.
	Role   string
	Access string
	Reach  reach
	// Idempotent: calling it again changes nothing more.
	Idempotent bool
	// OpenWorld: it reaches outside of Traction.
	OpenWorld bool
	Input     object
	// Confirm says what will happen, for a person to agree to. Every
	// destructive tool has one, and nothing runs before the yes.
	Confirm func(c *Call) (string, error)
	Run     func(c *Call) (any, error)
}

// Toolset is the part of the product a tool belongs to: the resource of its
// permission.
func (t *Tool) Toolset() string {
	if t.Scope == "" {
		return "context"
	}
	key, _, _ := strings.Cut(t.Scope, ":")
	return key
}

func toolsetNames() []string {
	var out []string
	for _, r := range access.Resources {
		out = append(out, r.Key)
	}
	return out
}

// ToolError is a failure the agent can act on.
type ToolError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Fix     string `json:"fix,omitempty"`
}

func (e *ToolError) Error() string { return e.Message }

func fail(code, message, fix string) *ToolError { return &ToolError{code, message, fix} }

// Call is one use of a tool.
type Call struct {
	ctx     context.Context
	srv     *Server
	sess    *session
	tool    *Tool
	args    map[string]any
	project *store.Project
	envs    []store.Environment
}

func (c *Call) has(name string) bool { _, ok := c.args[name]; return ok }

func (c *Call) str(name string) string {
	s, _ := c.args[name].(string)
	return strings.TrimSpace(s)
}

func (c *Call) flag(name string) bool { b, _ := c.args[name].(bool); return b }

func (c *Call) float(name string) float64 {
	n, _ := c.args[name].(json.Number)
	f, _ := n.Float64()
	return f
}

func (c *Call) integer(name string) int { return int(c.float(name)) }

// pick copies the arguments the agent gave, among these.
func (c *Call) pick(names ...string) map[string]any {
	out := map[string]any{}
	for _, n := range names {
		if v, ok := c.args[n]; ok {
			out[n] = v
		}
	}
	return out
}

// query is pick for a URL.
func (c *Call) query(names ...string) url.Values {
	q := url.Values{}
	for n, v := range c.pick(names...) {
		q.Set(n, fmt.Sprint(v))
	}
	return q
}

// need fails unless the connection holds one more permission.
func (c *Call) need(scope string) error {
	if !access.Has(c.sess.grant.Scopes, scope) {
		return &access.ErrScope{Scope: scope}
	}
	return nil
}

// reason is why a change was made, for the history people read. It says that
// an agent made it.
func (c *Call) reason() string {
	why := c.str("reason")
	if why == "" {
		why = "Changed by an agent"
	}
	return why + " (through " + c.sess.full.Name + ")"
}

// api runs a request of the HTTP API as the person, held to the grant. An
// address that starts with "/" is relative to the call's project.
func (c *Call) api(method, path string, q url.Values, body any) (map[string]any, error) {
	target := "/api" + path
	if c.project != nil {
		target = "/api/projects/" + c.project.ID + path
	}
	return c.request(method, target, q, body)
}

// org runs a request about the organization.
func (c *Call) org(method, path string, body any) (map[string]any, error) {
	return c.request(method, "/api/orgs/"+c.sess.org.ID+path, nil, body)
}

func (c *Call) request(method, target string, q url.Values, body any) (map[string]any, error) {
	if len(q) > 0 {
		target += "?" + q.Encode()
	}
	var raw []byte
	if body != nil {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			return nil, err
		}
	}
	status, answer := c.srv.Dispatch(access.WithGrant(c.ctx, c.sess.grant), c.sess.user, method, target, raw)
	var out map[string]any
	dec := json.NewDecoder(bytes.NewReader(answer))
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		if c.ctx.Err() != nil {
			return nil, fail("timeout", "this took too long", "Ask for less: a shorter range, a filter or a lower limit.")
		}
		return nil, fmt.Errorf("%s %s answered %d with no JSON", method, target, status)
	}
	if status < 400 {
		return out, nil
	}
	msg, _ := out["error"].(string)
	if scope, ok := out["missing_scope"].(string); ok {
		return nil, &access.ErrScope{Scope: scope}
	}
	switch status {
	case http.StatusNotFound:
		return nil, fail("not_found", msg, "Take the id from the list tool of the same kind, in the same project.")
	case http.StatusForbidden:
		return nil, fail("role_too_low", msg, "The person of this connection is "+c.sess.role+" in "+c.sess.org.Name+". Someone with a higher role has to do it, or raise theirs.")
	case http.StatusConflict:
		return nil, fail("already_exists", msg, "Use another key or name, or change the one that exists.")
	case http.StatusInternalServerError:
		if c.ctx.Err() != nil {
			return nil, fail("timeout", "this took too long", "Ask for less: a shorter range, a filter or a lower limit.")
		}
		return nil, fail("internal", "Traction could not do it", "Try once more. If it fails again, tell the person.")
	}
	return nil, fail("invalid", msg, "")
}

func seg(id string) string { return url.PathEscape(id) }

// allowed says if a connection can use a tool: its permission, the person's
// role, and what the tool reaches.
func (s *Server) allowed(sess *session, t *Tool) error {
	if t.Scope != "" && !access.Has(sess.grant.Scopes, t.Scope) && (t.Or == "" || !access.Has(sess.grant.Scopes, t.Or)) {
		return &access.ErrScope{Scope: t.Scope}
	}
	if store.RoleRank(sess.role) < store.RoleRank(t.Role) {
		return fail("role_too_low", t.Name+" needs the "+t.Role+" role, and the person of this connection is "+sess.role+" in "+sess.org.Name, "Ask someone with that role to do it.")
	}
	if t.Reach == onOrg && !access.OrgWide(sess.grant) {
		return fail("project_only", t.Name+" is about the whole organization, and this connection reaches only some projects", "The person can connect again with all projects.")
	}
	return nil
}

func (s *Server) visible(sess *session, t *Tool) bool {
	return s.allowed(sess, t) == nil && sess.offers(t)
}

// offers says if a tool is among the ones the client asked for.
func (sess *session) offers(t *Tool) bool {
	if len(sess.toolsets) == 0 && len(sess.names) == 0 {
		return true
	}
	return t.Scope == "" || slices.Contains(sess.toolsets, t.Toolset()) || slices.Contains(sess.names, t.Name)
}

func (t *Tool) definition(sess *session) object {
	title := t.Title
	input := t.Input
	props := object{}
	for k, v := range input["properties"].(object) {
		props[k] = v
	}
	if t.Reach == onProject {
		desc := "Project id or name."
		switch len(sess.projects) {
		case 0:
		case 1:
			desc += " Optional: this connection reaches one project, " + sess.projects[0].Name + "."
		default:
			desc += " Needed when the connection reaches several; list_projects gives them."
		}
		props["project"] = str(desc)
	}
	if t.Access == accessDestructive {
		props["confirmation"] = str("Leave it out at first. The answer says what will happen and gives a value to repeat here after the person agrees.")
	}
	in := object{"type": "object", "properties": props, "additionalProperties": false}
	if r, ok := input["required"]; ok {
		in["required"] = r
	}
	return object{
		"name": t.Name, "title": title, "description": t.Description, "inputSchema": in,
		"annotations": object{
			"title": title, "readOnlyHint": t.Access == accessRead, "destructiveHint": t.Access == accessDestructive,
			"idempotentHint": t.Idempotent || t.Access == accessRead, "openWorldHint": t.OpenWorld,
		},
	}
}

func (s *Server) listTools(sess *session) []object {
	out := []object{}
	for _, t := range s.tools {
		if s.visible(sess, t) && (!sess.compact || t.Scope == "") {
			out = append(out, t.definition(sess))
		}
	}
	if sess.compact {
		out = append(out, compactTools(sess)...)
	}
	return out
}

type callParams struct {
	Name           string                     `json:"name"`
	Arguments      map[string]any             `json:"arguments"`
	InputResponses map[string]json.RawMessage `json:"inputResponses"`
	RequestState   string                     `json:"requestState"`
}

func (s *Server) callTool(ctx context.Context, sess *session, raw json.RawMessage) (object, *rpcError) {
	var p callParams
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&p); err != nil {
		return nil, rpcErr(http.StatusBadRequest, codeInvalidParams, "tools/call needs a name and arguments")
	}
	if p.Arguments == nil {
		p.Arguments = map[string]any{}
	}
	if sess.compact {
		if out, done := s.unwrap(sess, &p); done {
			return out, nil
		}
	}
	t := s.byName[p.Name]
	if t == nil || !sess.offers(t) {
		return nil, rpcErr(http.StatusOK, codeInvalidParams, "there is no tool "+p.Name)
	}
	for k, v := range p.Arguments { // null means "not given"
		if v == nil {
			delete(p.Arguments, k)
		}
	}

	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	started := time.Now()
	c := &Call{ctx: ctx, srv: s, sess: sess, tool: t, args: p.Arguments}
	out, status, err := s.run(c, &p)
	message := ""
	if err != nil {
		message = err.Error()
	}
	s.record(c, status, message, time.Since(started))
	if err == nil {
		return out, nil
	}

	if scope, ok := access.MissingScope(err); ok {
		if rerr := s.stepUp(sess, scope); rerr != nil {
			return nil, rerr
		}
		err = scopeError(sess, scope)
	}
	var te *ToolError
	if !errors.As(err, &te) {
		slog.Error("mcp tool failed", "tool", t.Name, "err", err)
		te = fail("internal", "Traction could not do it", "Try once more. If it fails again, tell the person.")
	}
	return object{"content": text(encode(object{"error": te})), "isError": true}, nil
}

// stepUp asks an app connected through the browser to get one more
// permission, when that is all that is missing. It asks once: an app that comes
// back with the same permissions only renewed its token, and its agent is
// better served by an answer it can read.
func (s *Server) stepUp(sess *session, scope string) *rpcError {
	if sess.full.Kind != store.GrantOAuth || access.Has(sess.full.Scopes, scope) || sess.readOnly || !s.asked.first(sess.full.ID+" "+scope) {
		return nil
	}
	e := rpcErr(http.StatusForbidden, codeInvalidRequest, "this needs the "+scope+" permission: "+access.Describe(scope))
	e.header = map[string]string{"WWW-Authenticate": `Bearer error="insufficient_scope", scope="` + strings.Join(access.Union(sess.full.Scopes, []string{scope}), " ") +
		`", resource_metadata="` + s.MetadataURL + `", error_description="` + e.Message + `"`}
	return e
}

func scopeError(sess *session, scope string) *ToolError {
	message := "this needs the " + scope + " permission: " + access.Describe(scope)
	if access.Has(sess.full.Scopes, scope) {
		if sess.policy == access.PolicyReadOnly {
			return fail("read_only", message, sess.org.Name+" lets agents read only. An admin can change it in Traction, under Settings, AI agents.")
		}
		return fail("read_only", message, "This connection was opened read only. Remove readonly from its address or headers to allow changes.")
	}
	if sess.full.Kind == store.GrantOAuth {
		return fail("missing_permission", message, "Tell the person. They can connect Traction again in their app and allow it.")
	}
	return fail("missing_permission", message, "The person can create a token with this permission in Traction, under Settings, AI agents.")
}

// run takes a call through every check, in the order that tells an agent the
// most: may it, is it well written, which project, and does a person agree.
func (s *Server) run(c *Call, p *callParams) (object, string, error) {
	t := c.tool
	if err := s.allowed(c.sess, t); err != nil {
		return nil, "denied", err
	}
	confirmation := ""
	if t.Access == accessDestructive {
		confirmation = c.str("confirmation")
		delete(c.args, "confirmation")
	}
	project := ""
	if t.Reach == onProject {
		v, given := c.args["project"]
		if s, ok := v.(string); ok {
			project = s
		} else if given {
			return nil, "error", fail("invalid", "project must be a string", "")
		}
		delete(c.args, "project")
	}
	if err := check("", c.args, t.Input); err != nil {
		return nil, "error", fail("invalid_arguments", err.Error(), "Correct the arguments and call again.")
	}
	if t.Reach == onProject {
		var terr *ToolError
		if c.project, terr = chooseProject(c.sess.projects, project); terr != nil {
			return nil, "error", terr
		}
	}

	if t.Access == accessDestructive {
		out, status, err := s.agree(c, p, confirmation)
		if out != nil || err != nil {
			return out, status, err
		}
	}
	answer, err := t.Run(c)
	if err != nil {
		status := "error"
		var te *ToolError
		if errors.Is(err, store.ErrForbidden) || (errors.As(err, &te) && te.Code == "role_too_low") {
			status = "denied"
		}
		return nil, status, err
	}
	body := object{}
	if c.project != nil {
		body["project"] = object{"id": c.project.ID, "name": c.project.Name}
	}
	if m, ok := answer.(map[string]any); ok {
		for k, v := range m {
			body[k] = v
		}
	} else if answer != nil {
		body["result"] = answer
	}
	fit, err := shrink(tidy(body))
	if err != nil {
		return nil, "error", err
	}
	return object{"content": text(fit)}, "ok", nil
}

// agree gets a person's yes before a destructive call. An app that can ask
// the person shows them the question itself. With any other, the agent gets
// the question and a ticket, and has to come back with it.
func (s *Server) agree(c *Call, p *callParams, confirmation string) (object, string, error) {
	projectID := ""
	if c.project != nil {
		projectID = c.project.ID
	}
	redeem := func(ticket string) error {
		return s.confirm.redeem(ticket, c.sess.full.ID, c.tool.Name, projectID, c.args)
	}
	retry := "Call again without a confirmation to get a new one, and ask the person again."

	if c.sess.elicits && p.RequestState != "" {
		var r struct {
			Action string `json:"action"`
		}
		_ = json.Unmarshal(p.InputResponses["confirm"], &r)
		if r.Action != "accept" {
			message := "The question was closed without an answer, so nothing was changed. Ask the person before you try again."
			if r.Action == "decline" {
				message = "The person said no. Nothing was changed."
			}
			return object{"content": text(encode(object{"status": "declined", "message": message}))}, "declined", nil
		}
		if err := redeem(p.RequestState); err != nil {
			return nil, "error", fail("confirmation_invalid", err.Error(), retry)
		}
		return nil, "", nil
	}
	if confirmation != "" && !c.sess.elicits {
		if err := redeem(confirmation); err != nil {
			return nil, "error", fail("confirmation_invalid", err.Error(), retry)
		}
		return nil, "", nil
	}

	question, err := c.tool.Confirm(c)
	if err != nil {
		return nil, "error", err
	}
	ticket := s.confirm.issue(c.sess.full.ID, c.tool.Name, projectID, c.args)
	if c.sess.elicits {
		return object{
			"resultType": "input_required", "requestState": ticket,
			"inputRequests": object{"confirm": object{"method": "elicitation/create", "params": object{
				"mode": "form", "message": question, "requestedSchema": object{"type": "object", "properties": object{}},
			}}},
		}, "waiting", nil
	}
	return object{"content": text(encode(object{
		"status": "confirmation_required", "message": question, "confirmation": ticket,
		"next": "Nothing was changed yet. Show this message to the person and wait for a clear yes. Then call " + c.tool.Name + " again with the same arguments and this confirmation. It is good for 10 minutes, once.",
	}))}, "waiting", nil
}

func chooseProject(projects []store.Project, ref string) (*store.Project, *ToolError) {
	if strings.TrimSpace(ref) != "" {
		return findProject(projects, ref)
	}
	switch len(projects) {
	case 0:
		return nil, fail("no_project", "this connection reaches no project", "Create one, or connect again with a project.")
	case 1:
		return &projects[0], nil
	}
	return nil, fail("which_project", "this connection reaches several projects", "Pass project. "+projectNames(projects))
}

func findProject(projects []store.Project, ref string) (*store.Project, *ToolError) {
	ref = strings.TrimSpace(ref)
	var found *store.Project
	for i := range projects {
		if projects[i].ID == ref {
			return &projects[i], nil
		}
		if strings.EqualFold(projects[i].Name, ref) {
			if found != nil {
				return nil, fail("which_project", "two projects are named "+ref, "Use the id. "+projectNames(projects))
			}
			found = &projects[i]
		}
	}
	if found == nil {
		return nil, fail("not_found", "this connection reaches no project "+ref, projectNames(projects))
	}
	return found, nil
}

func projectNames(projects []store.Project) string {
	var b strings.Builder
	b.WriteString("There are:")
	for i, p := range projects {
		if i == 20 {
			b.WriteString(" and more, in list_projects")
			break
		}
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, " %s (%s)", p.Name, p.ID)
	}
	return b.String()
}

// --- Answers ---

func text(s string) []object { return []object{{"type": "text", "text": s}} }

func encode(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "{}"
	}
	return strings.TrimSpace(b.String())
}

// theirs are fields that hold what a customer's app sent or a person wrote:
// they are passed on as they are.
var theirs = map[string]bool{"properties": true, "query_config": true, "context": true, "answers": true, "active_flags": true, "rows": true, "value": true, "payload": true, "points": true}

// tidy makes the API's answers fit an agent: no secret keys, no repeated
// project ids, and stored JSON as JSON.
func tidy(v any) any {
	switch v := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, val := range v {
			switch {
			case k == "project_id" || k == "organization_id" || k == "secret_api_key" || k == "stripe_customer_id" || k == "stripe_subscription_id":
			case k == "secret": // of an alert: it signs what is sent
				out["has_secret"] = val != nil && val != ""
			case k == "properties_json" || k == "snapshot_json":
				raw, _ := val.(string)
				var parsed any
				dec := json.NewDecoder(strings.NewReader(raw))
				dec.UseNumber()
				if dec.Decode(&parsed) == nil {
					if k == "snapshot_json" {
						parsed = tidy(parsed)
					}
					out[strings.TrimSuffix(k, "_json")] = parsed
				}
			case strings.HasSuffix(k, "_bps"):
				out[strings.TrimSuffix(k, "_bps")+"_percent"] = toPercent(val)
			case k == "weights" || k == "default_weights" || k == "allocations":
				out[k+"_percent"] = toPercent(val)
			case theirs[k]:
				out[k] = val
			default:
				out[k] = tidy(val)
			}
		}
		return out
	case []any:
		for i := range v {
			v[i] = tidy(v[i])
		}
		return v
	case []map[string]any:
		out := make([]any, len(v))
		for i := range v {
			out[i] = tidy(v[i])
		}
		return out
	}
	return v
}

// toPercent turns basis points, the unit of the API, into the percentages
// people and the tools use.
func toPercent(v any) any {
	switch v := v.(type) {
	case json.Number:
		f, _ := v.Float64()
		return f / 100
	case float64:
		return v / 100
	case map[string]any:
		out := map[string]any{}
		for k, val := range v {
			out[k] = toPercent(val)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i := range v {
			out[i] = toPercent(v[i])
		}
		return out
	}
	return v
}

// compactRows drops the empty fields of a list of rows: an event has a dozen
// columns, most of them empty.
func compactRows(v any) any {
	rows, _ := v.([]any)
	for _, r := range rows {
		if m, ok := r.(map[string]any); ok {
			for k, val := range m {
				if val == nil || val == "" {
					delete(m, k)
				}
			}
		}
	}
	return v
}

const maxAnswer = 60_000 // about 20 thousand tokens

// shrink cuts an answer that would flood an agent's context: it shortens the
// longest list until the rest fits, and says so.
func shrink(v any) (string, error) {
	s := encode(v)
	if len(s) <= maxAnswer {
		return s, nil
	}
	// Work on a plain copy, so every list has the same type.
	var root map[string]any
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	if err := dec.Decode(&root); err != nil {
		return "", fail("answer_too_large", "the answer is too large", "Ask for less: a shorter range, a filter or a lower limit.")
	}
	cut := map[string]object{}
	for i := 0; i < 200; i++ {
		var best *place
		biggest(root, "", &best)
		if best == nil {
			break
		}
		if best.list != nil {
			n := len(best.list)
			keep := n / 2
			if c, seen := cut[best.path]; seen {
				c["shown"] = keep
			} else {
				cut[best.path] = object{"shown": keep, "of": n}
			}
			best.set(best.list[:keep:keep])
		} else {
			best.set(clip(best.str, 2000) + "… (cut)")
		}
		root["_cut"] = object{"lists": cut, "note": "The answer was too large, so it was cut. Ask for less, or for the next part, to see the rest."}
		if s = encode(root); len(s) <= maxAnswer {
			return s, nil
		}
	}
	return "", fail("answer_too_large", "the answer is too large", "Ask for less: a shorter range, a filter or a lower limit.")
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

type place struct {
	path string
	size int
	list []any
	str  string
	set  func(any)
}

// biggest finds the heaviest list or text to cut. Among nested lists it takes
// the outermost with more than one item.
func biggest(v any, path string, best **place) {
	take := func(p place) {
		if *best == nil || p.size > (*best).size {
			*best = &p
		}
	}
	visit := func(name string, child any, set func(any)) {
		switch child := child.(type) {
		case []any:
			if len(child) > 1 {
				take(place{path: name, size: len(encode(child)), list: child, set: set})
				return
			}
			biggest(child, name, best)
		case string:
			if len(child) > 2100 {
				take(place{path: name, size: len(child), str: child, set: set})
			}
		default:
			biggest(child, name, best)
		}
	}
	switch v := v.(type) {
	case map[string]any:
		for k, child := range v {
			if k != "_cut" {
				visit(strings.TrimPrefix(path+"."+k, "."), child, func(n any) { v[k] = n })
			}
		}
	case []any:
		for i, child := range v {
			visit(path+"["+strconv.Itoa(i)+"]", child, func(n any) { v[i] = n })
		}
	}
}

// --- Activity ---

var hiddenArgs = []string{"secret", "content", "confirmation"}

func (s *Server) record(c *Call, status, message string, took time.Duration) {
	args := map[string]any{}
	for k, v := range c.args {
		if slices.Contains(hiddenArgs, k) {
			v = "(hidden)"
		}
		args[k] = v
	}
	a := &store.AgentActivity{
		ID: auth.NewID("aga"), OrganizationID: c.sess.org.ID, GrantID: c.sess.full.ID, GrantName: c.sess.full.Name,
		UserID: c.sess.user.ID, UserEmail: c.sess.user.Email, Tool: c.tool.Name, Access: c.tool.Access,
		Arguments: clip(encode(args), 4000), Status: status, Message: clip(message, 500), DurationMs: took.Milliseconds(), CreatedAt: time.Now().UTC(),
	}
	if c.project != nil {
		a.ProjectID, a.ProjectName = c.project.ID, c.project.Name
	}
	if a.Access != accessRead {
		// A change is written before the agent hears about it.
		s.save(a)
		return
	}
	select {
	case s.activity <- a:
	default:
		s.save(a)
	}
}

func (s *Server) save(a *store.AgentActivity) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Access.RecordAgentActivity(ctx, a); err != nil {
		slog.Error("agent activity not recorded", "tool", a.Tool, "grant", a.GrantID, "err", err)
	}
}

func (s *Server) writeActivity() {
	defer close(s.done)
	for a := range s.activity {
		s.save(a)
	}
}

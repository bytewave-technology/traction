// Package mcp is Traction's MCP server: every feature of the product as a tool
// for AI agents, on one address (/mcp).
//
// It speaks the stateless 2026-07-28 revision of the protocol and, on the same
// address, the ones before it that start with "initialize". Tools call the
// same HTTP handlers the dashboard calls, in process, so a rule written once
// holds for both.
package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/access"
	"github.com/traction-analytics/traction/internal/auth"
	"github.com/traction-analytics/traction/internal/store"
)

const (
	modernVersion = "2026-07-28"
	serverVersion = "1.0.0"
	maxBody       = 12 << 20 // a source map is up to 10 MiB
	callTimeout   = 25 * time.Second

	metaVersion      = "io.modelcontextprotocol/protocolVersion"
	metaCapabilities = "io.modelcontextprotocol/clientCapabilities"
	metaServerInfo   = "io.modelcontextprotocol/serverInfo"

	// PersonalPrefix starts the tokens people make by hand.
	PersonalPrefix = "trpat"
)

var legacyVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26"}
var supportedVersions = append([]string{modernVersion}, legacyVersions...)

// JSON-RPC errors.
const (
	codeParse          = -32700
	codeInvalidRequest = -32600
	codeNoMethod       = -32601
	codeInvalidParams  = -32602
	codeInternal       = -32603
	codeHeaderMismatch = -32020
	codeBadVersion     = -32022
)

// Dispatch runs one request of the HTTP API as the person of a context.
type Dispatch func(ctx context.Context, user *store.User, method, target string, body []byte) (status int, answer []byte)

// Options is what the server needs from the rest of Traction.
type Options struct {
	AppURL      string // public address, no trailing slash
	Meta        store.MetadataStore
	Flags       store.FlagStore
	Access      store.AccessStore
	Dispatch    Dispatch
	MetadataURL string // where a client learns how to get a token
}

type Server struct {
	Options
	tools    []*Tool
	byName   map[string]*Tool
	limiter  *auth.RateLimiter
	failures *auth.RateLimiter
	confirm  *confirmer
	asked    *once
	activity chan *store.AgentActivity
	done     chan struct{}
}

func NewServer(o Options) *Server {
	s := &Server{
		Options: o, byName: map[string]*Tool{},
		limiter: auth.NewRateLimiter(300, 60), failures: auth.NewRateLimiter(30, 30), confirm: newConfirmer(), asked: &once{seen: map[string]time.Time{}},
		activity: make(chan *store.AgentActivity, 256), done: make(chan struct{}),
	}
	s.tools = allTools()
	for _, t := range s.tools {
		if s.byName[t.Name] != nil {
			panic("mcp: two tools named " + t.Name)
		}
		s.byName[t.Name] = t
	}
	go s.writeActivity()
	return s
}

// Close waits for the activity already seen to be written.
func (s *Server) Close() {
	close(s.activity)
	<-s.done
	s.limiter.Close()
	s.failures.Close()
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`

	status int               // HTTP status of the answer
	header map[string]string // headers of the answer
}

func rpcErr(status, code int, message string) *rpcError {
	return &rpcError{Code: code, Message: message, status: status}
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// session is who a request comes from and what it may do.
type session struct {
	user     *store.User
	org      *store.Organization
	role     string
	grant    *store.AccessGrant // after the policy and the request's own limits
	full     *store.AccessGrant // as the person gave it
	policy   string
	readOnly bool
	projects []store.Project // the ones it reaches
	pinned   *store.Project
	toolsets []string
	names    []string
	compact  bool

	modern  bool
	elicits bool
}

func (s *Server) allowedOrigin(origin string) bool {
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	h := u.Hostname()
	return strings.EqualFold(origin, s.AppURL) || h == "localhost" || h == "127.0.0.1" || h == "::1"
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	if !s.allowedOrigin(origin) {
		http.Error(w, `{"error":"this origin may not call the MCP server"}`, http.StatusForbidden)
		return
	}
	if origin != "" {
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", origin)
		h.Add("Vary", "Origin")
		h.Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Accept, MCP-Protocol-Version, Mcp-Method, Mcp-Name, Mcp-Session-Id, X-Traction-Read-Only, X-Traction-Project, X-Traction-Toolsets, X-Traction-Tools, X-Traction-Mode")
		h.Set("Access-Control-Expose-Headers", "WWW-Authenticate, Retry-After")
	}
	switch r.Method {
	case http.MethodPost:
	case http.MethodOptions:
		w.WriteHeader(http.StatusNoContent)
		return
	default:
		w.Header().Set("Allow", "POST, OPTIONS")
		http.Error(w, `{"error":"the MCP server answers POST only"}`, http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Cache-Control", "no-store")

	sess, rerr := s.authenticate(r)
	if rerr != nil {
		s.write(w, nil, nil, rerr)
		return
	}

	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		s.write(w, nil, nil, rpcErr(http.StatusRequestEntityTooLarge, codeInvalidRequest, "the request is too large"))
		return
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) > 0 && raw[0] == '[' {
		s.serveBatch(w, r, sess, raw)
		return
	}
	var req rpcRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		s.write(w, nil, nil, rpcErr(http.StatusBadRequest, codeParse, "the body is not JSON"))
		return
	}
	res, rerr := s.handle(r, sess, &req)
	if len(req.ID) == 0 && rerr == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	s.write(w, req.ID, res, rerr)
}

// serveBatch answers a list of requests, which only the 2025-03-26 revision
// has.
func (s *Server) serveBatch(w http.ResponseWriter, r *http.Request, sess *session, raw []byte) {
	var reqs []rpcRequest
	if err := json.Unmarshal(raw, &reqs); err != nil || len(reqs) == 0 || len(reqs) > 20 || r.Header.Get("MCP-Protocol-Version") == modernVersion {
		s.write(w, nil, nil, rpcErr(http.StatusBadRequest, codeInvalidRequest, "send one request at a time"))
		return
	}
	out := []rpcResponse{}
	for i := range reqs {
		each := *sess
		res, rerr := s.handle(r, &each, &reqs[i])
		if len(reqs[i].ID) > 0 {
			out = append(out, rpcResponse{JSONRPC: "2.0", ID: reqs[i].ID, Result: res, Error: rerr})
		}
	}
	if len(out) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func (s *Server) write(w http.ResponseWriter, id json.RawMessage, result any, rerr *rpcError) {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	w.Header().Set("Content-Type", "application/json")
	status := http.StatusOK
	if rerr != nil {
		for k, v := range rerr.header {
			w.Header().Set(k, v)
		}
		if rerr.status != 0 {
			status = rerr.status
		}
	}
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(rpcResponse{JSONRPC: "2.0", ID: id, Result: result, Error: rerr}); err != nil {
		slog.Debug("mcp answer not delivered", "err", err)
	}
}

func (s *Server) unauthorized(message string) *rpcError {
	e := rpcErr(http.StatusUnauthorized, codeInvalidRequest, message)
	challenge := `Bearer resource_metadata="` + s.MetadataURL + `", scope="` + strings.Join(access.PresetScopes(access.PresetBuild), " ") + `"`
	if message != noToken {
		challenge += `, error="invalid_token", error_description="` + message + `"`
	}
	e.header = map[string]string{"WWW-Authenticate": challenge}
	return e
}

const noToken = "connect Traction in your app to sign in, or send a token as Authorization: Bearer"

// authenticate finds the grant of the token and what is left of it after the
// organization's policy and the limits the request sets itself. All of it is
// read again on every request: a change of role or a revoked token counts at
// once.
func (s *Server) authenticate(r *http.Request) (*session, *rpcError) {
	ctx := r.Context()
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	token = strings.TrimSpace(token)
	if !strings.EqualFold(scheme, "Bearer") || token == "" {
		return nil, s.unauthorized(noToken)
	}
	now := time.Now().UTC()
	g, err := s.Access.GetGrantByToken(ctx, auth.HashToken(token), now, store.TokenAccess, store.TokenPersonal)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			slog.Error("mcp token lookup", "err", err)
			return nil, rpcErr(http.StatusInternalServerError, codeInternal, "could not check the token")
		}
		if !s.failures.Allow(auth.ClientIP(r)) {
			return nil, tooMany()
		}
		return nil, s.unauthorized("this token is wrong, expired or revoked")
	}
	if !s.limiter.Allow(g.ID) {
		return nil, tooMany()
	}
	user, err := s.Meta.GetUserByID(ctx, g.UserID)
	if err != nil {
		return nil, s.unauthorized("the person of this token no longer exists")
	}
	org, err := s.Meta.GetOrganization(ctx, g.OrganizationID)
	if err != nil {
		return nil, s.unauthorized("the organization of this token no longer exists")
	}
	role, err := s.Meta.GetMemberRole(ctx, g.OrganizationID, g.UserID)
	if err != nil {
		return nil, s.unauthorized("the person of this token left the organization")
	}
	policy, err := s.Access.AgentPolicy(ctx, g.OrganizationID)
	if err != nil {
		return nil, rpcErr(http.StatusInternalServerError, codeInternal, "could not read the organization's policy")
	}
	if policy == access.PolicyOff {
		return nil, rpcErr(http.StatusForbidden, codeInvalidRequest, org.Name+" does not allow connected agents. An admin can change this in Traction, under Settings, AI agents.")
	}
	if g.LastUsedAt == nil || now.Sub(*g.LastUsedAt) > time.Minute {
		_ = s.Access.TouchGrant(ctx, g.ID, now)
	}

	sess := &session{user: user, org: org, role: role, full: g, policy: policy}
	sess.readOnly = policy == access.PolicyReadOnly || truthy(setting(r, "X-Traction-Read-Only", "readonly"))
	sess.toolsets = list(setting(r, "X-Traction-Toolsets", "toolsets"))
	sess.names = list(setting(r, "X-Traction-Tools", "tools"))
	sess.compact = setting(r, "X-Traction-Mode", "mode") == "compact"
	for _, name := range sess.toolsets {
		if !slices.Contains(toolsetNames(), name) {
			return nil, rpcErr(http.StatusBadRequest, codeInvalidRequest, "there is no toolset "+name+"; there are "+strings.Join(toolsetNames(), ", "))
		}
	}

	all, err := s.Meta.ListProjects(ctx, org.ID)
	if err != nil {
		return nil, rpcErr(http.StatusInternalServerError, codeInternal, "could not read the projects")
	}
	for _, p := range all {
		if access.AllowsProject(g, p.ID) {
			sess.projects = append(sess.projects, p)
		}
	}
	pin := setting(r, "X-Traction-Project", "project")
	if pin != "" {
		p, terr := findProject(sess.projects, pin)
		if terr != nil {
			return nil, rpcErr(http.StatusBadRequest, codeInvalidRequest, terr.Message+". "+terr.Fix)
		}
		sess.pinned, sess.projects, pin = p, []store.Project{*p}, p.ID
	}
	if sess.grant, err = access.Narrow(g, sess.readOnly, pin); err != nil {
		return nil, rpcErr(http.StatusForbidden, codeInvalidRequest, err.Error())
	}
	return sess, nil
}

func tooMany() *rpcError {
	e := rpcErr(http.StatusTooManyRequests, codeInvalidRequest, "too many calls; wait a few seconds and try again")
	e.header = map[string]string{"Retry-After": "5"}
	return e
}

// setting reads a limit a client sets for itself, from a header or, for
// clients that only take an address, from the URL. The header wins.
func setting(r *http.Request, header, param string) string {
	if v := strings.TrimSpace(r.Header.Get(header)); v != "" {
		return v
	}
	return strings.TrimSpace(r.URL.Query().Get(param))
}

func truthy(v string) bool { return v == "1" || strings.EqualFold(v, "true") }

func list(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// negotiate tells the two eras of the protocol apart and checks what each asks
// of a request.
func (s *Server) negotiate(r *http.Request, sess *session, req *rpcRequest) *rpcError {
	var p struct {
		Name string                     `json:"name"`
		URI  string                     `json:"uri"`
		Meta map[string]json.RawMessage `json:"_meta"`
	}
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return rpcErr(http.StatusBadRequest, codeInvalidParams, "params must be an object")
		}
	}
	header := r.Header.Get("MCP-Protocol-Version")
	var version string
	_ = json.Unmarshal(p.Meta[metaVersion], &version)
	if version == "" && header != modernVersion {
		if header != "" && !slices.Contains(legacyVersions, header) && req.Method != "initialize" {
			return badVersion(header)
		}
		return nil
	}
	if version == "" {
		return rpcErr(http.StatusBadRequest, codeInvalidParams, "_meta needs "+metaVersion)
	}
	if version != modernVersion {
		return badVersion(version)
	}
	if header != version {
		return rpcErr(http.StatusBadRequest, codeHeaderMismatch, "the MCP-Protocol-Version header must be "+version)
	}
	if len(req.ID) > 0 {
		var caps map[string]json.RawMessage
		if err := json.Unmarshal(p.Meta[metaCapabilities], &caps); err != nil || caps == nil {
			return rpcErr(http.StatusBadRequest, codeInvalidParams, "_meta needs "+metaCapabilities)
		}
		if raw, ok := caps["elicitation"]; ok {
			var modes map[string]json.RawMessage
			_ = json.Unmarshal(raw, &modes)
			_, form := modes["form"]
			sess.elicits = form || len(modes) == 0
		}
	}
	if decodeHeader(r.Header.Get("Mcp-Method")) != req.Method {
		return rpcErr(http.StatusBadRequest, codeHeaderMismatch, "the Mcp-Method header must be "+req.Method)
	}
	name := p.Name
	switch req.Method {
	case "resources/read":
		name = p.URI
		fallthrough
	case "tools/call", "prompts/get":
		if decodeHeader(r.Header.Get("Mcp-Name")) != name {
			return rpcErr(http.StatusBadRequest, codeHeaderMismatch, "the Mcp-Name header must be the name in the request")
		}
	}
	sess.modern = true
	return nil
}

func badVersion(v string) *rpcError {
	e := rpcErr(http.StatusBadRequest, codeBadVersion, "this protocol version is not supported")
	e.Data = map[string]any{"supported": supportedVersions, "requested": v}
	return e
}

func decodeHeader(v string) string {
	if b64, ok := strings.CutPrefix(v, "=?base64?"); ok {
		if b, err := base64.StdEncoding.DecodeString(strings.TrimSuffix(b64, "?=")); err == nil {
			return string(b)
		}
	}
	return v
}

type object = map[string]any

func serverInfo(appURL string) object {
	return object{"name": "traction", "title": "Traction", "version": serverVersion, "websiteUrl": appURL}
}

func capabilities() object {
	return object{"tools": object{}, "resources": object{}, "prompts": object{}}
}

func (s *Server) handle(r *http.Request, sess *session, req *rpcRequest) (result any, rerr *rpcError) {
	defer func() {
		if p := recover(); p != nil {
			slog.Error("mcp panic", "method", req.Method, "panic", p)
			result, rerr = nil, rpcErr(http.StatusInternalServerError, codeInternal, "something went wrong on our side")
		}
	}()
	if req.JSONRPC != "2.0" || req.Method == "" {
		return nil, rpcErr(http.StatusBadRequest, codeInvalidRequest, "this is not a JSON-RPC 2.0 request")
	}
	if rerr := s.negotiate(r, sess, req); rerr != nil {
		return nil, rerr
	}
	if len(req.ID) == 0 { // a notification: nothing here needs one
		return nil, nil
	}

	var out object
	switch req.Method {
	case "server/discover":
		out = cacheable(object{"supportedVersions": supportedVersions, "capabilities": capabilities(), "instructions": s.instructions(sess)}, "private")
	case "initialize":
		if sess.modern {
			break
		}
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		version := legacyVersions[0]
		if slices.Contains(legacyVersions, p.ProtocolVersion) {
			version = p.ProtocolVersion
		}
		return object{"protocolVersion": version, "capabilities": capabilities(), "serverInfo": serverInfo(s.AppURL), "instructions": s.instructions(sess)}, nil
	case "ping":
		if !sess.modern {
			return object{}, nil
		}
	case "tools/list":
		out = cacheable(object{"tools": s.listTools(sess)}, "private")
	case "tools/call":
		out, rerr = s.callTool(r.Context(), sess, req.Params)
	case "resources/list":
		out = cacheable(object{"resources": listGuideResources()}, "public")
	case "resources/templates/list":
		out = cacheable(object{"resourceTemplates": []any{}}, "public")
	case "resources/read":
		out, rerr = s.readGuideResource(req.Params)
	case "prompts/list":
		out = cacheable(object{"prompts": listGuidePrompts()}, "public")
	case "prompts/get":
		out, rerr = s.getGuidePrompt(req.Params)
	}
	if rerr != nil {
		return nil, rerr
	}
	if out == nil {
		status := http.StatusOK
		if sess.modern {
			status = http.StatusNotFound
		}
		return nil, rpcErr(status, codeNoMethod, "there is no method "+req.Method)
	}
	if sess.modern {
		if out["resultType"] == nil {
			out["resultType"] = "complete"
		}
		out["_meta"] = object{metaServerInfo: serverInfo(s.AppURL)}
	} else {
		delete(out, "ttlMs")
		delete(out, "cacheScope")
	}
	return out, nil
}

// cacheable marks an answer a client may keep. What it sees depends on the
// grant, which can change, so not for long.
func cacheable(o object, scope string) object {
	o["ttlMs"], o["cacheScope"] = 60_000, scope
	return o
}

// Package oauth is the authorization server of Traction's MCP endpoint: an app
// asks for access, a signed-in person chooses what to give it, and the app
// gets short-lived tokens. It follows OAuth 2.1 with PKCE, for public clients
// only, as the MCP authorization specification asks.
package oauth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/access"
	"github.com/traction-analytics/traction/internal/auth"
	"github.com/traction-analytics/traction/internal/store"
)

const (
	accessTTL  = time.Hour
	refreshTTL = 60 * 24 * time.Hour
	codeTTL    = 2 * time.Minute
	requestTTL = time.Hour
	// refreshGrace forgives an app that lost the answer to a refresh, or whose
	// windows refreshed at the same moment.
	refreshGrace = 60 * time.Second

	accessPrefix  = "troat"
	refreshPrefix = "trort"
	codePrefix    = "troac"
	clientPrefix  = "client"
)

// Server is the authorization server. Issuer is the public address of this
// Traction, with no trailing slash.
type Server struct {
	store    store.AccessStore
	issuer   string
	key      []byte // signs a request between /oauth/authorize and its approval
	clients  *metadataClients
	limiter  *auth.RateLimiter
	nowFn    func() time.Time
	Resource string // the MCP endpoint, the only thing tokens are for
}

func NewServer(st store.AccessStore, issuer string) *Server {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	return &Server{
		store: st, issuer: issuer, key: key, clients: newMetadataClients(), Resource: issuer + "/mcp",
		limiter: auth.NewRateLimiter(60, 30), nowFn: func() time.Time { return time.Now().UTC() },
	}
}

func (s *Server) Close() { s.limiter.Close() }

// ResourceMetadataURL is where a client without a token learns how to get one.
func (s *Server) ResourceMetadataURL() string {
	return s.issuer + "/.well-known/oauth-protected-resource/mcp"
}

func (s *Server) Register(mux *http.ServeMux) {
	for _, p := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp"} {
		mux.HandleFunc("GET "+p, s.handleResourceMetadata)
		mux.HandleFunc("OPTIONS "+p, preflight)
	}
	// The second address is for clients that append the endpoint's path.
	for _, p := range []string{"/.well-known/oauth-authorization-server", "/.well-known/oauth-authorization-server/mcp"} {
		mux.HandleFunc("GET "+p, s.handleServerMetadata)
		mux.HandleFunc("OPTIONS "+p, preflight)
	}
	mux.HandleFunc("GET /oauth/authorize", s.limited(s.handleAuthorize))
	for p, h := range map[string]http.HandlerFunc{
		"/oauth/token": s.handleToken, "/oauth/register": s.handleRegister, "/oauth/revoke": s.handleRevoke,
	} {
		mux.HandleFunc("POST "+p, s.limited(h))
		mux.HandleFunc("OPTIONS "+p, preflight)
	}
}

func (s *Server) limited(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.limiter.Allow(auth.ClientIP(r)) {
			w.Header().Set("Retry-After", "10")
			writeErr(w, http.StatusTooManyRequests, "temporarily_unavailable", "too many requests; try again in a moment")
			return
		}
		next(w, r)
	}
}

// Apps in a browser call these endpoints from their own address. None of them
// reads a cookie, so any address may.
func cors(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, MCP-Protocol-Version")
}

func preflight(w http.ResponseWriter, _ *http.Request) {
	cors(w)
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	cors(w)
	w.Header().Set("Content-Type", "application/json")
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", "no-store")
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeErr(w http.ResponseWriter, status int, code, description string) {
	writeJSON(w, status, map[string]string{"error": code, "error_description": description})
}

func (s *Server) handleResourceMetadata(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=300")
	writeJSON(w, http.StatusOK, map[string]any{
		"resource":                 s.Resource,
		"resource_name":            "Traction",
		"authorization_servers":    []string{s.issuer},
		"scopes_supported":         access.PresetScopes(access.PresetBuild),
		"bearer_methods_supported": []string{"header"},
	})
}

func (s *Server) handleServerMetadata(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=300")
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                         s.issuer,
		"authorization_endpoint":                         s.issuer + "/oauth/authorize",
		"token_endpoint":                                 s.issuer + "/oauth/token",
		"registration_endpoint":                          s.issuer + "/oauth/register",
		"revocation_endpoint":                            s.issuer + "/oauth/revoke",
		"response_types_supported":                       []string{"code"},
		"response_modes_supported":                       []string{"query"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"revocation_endpoint_auth_methods_supported":     []string{"none"},
		"code_challenge_methods_supported":               []string{"S256"},
		"scopes_supported":                               access.AllScopes(),
		"client_id_metadata_document_supported":          true,
		"authorization_response_iss_parameter_supported": true,
	})
}

// --- Clients ---

var schemeRe = regexp.MustCompile(`^[a-z][a-z0-9+.-]*$`)

// validRedirect refuses addresses that would run something, or send the code
// in the clear over a network.
func validRedirect(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || len(raw) > 2000 {
		return errors.New("a redirect address is not a valid URL")
	}
	if u.Fragment != "" || strings.Contains(raw, "#") {
		return errors.New("a redirect address cannot have a fragment")
	}
	if u.User != nil {
		return errors.New("a redirect address cannot have credentials")
	}
	switch scheme := strings.ToLower(u.Scheme); scheme {
	case "https":
		if u.Hostname() == "" {
			return errors.New("a redirect address needs a host")
		}
	case "http":
		if !isLoopback(u.Hostname()) {
			return errors.New("a redirect address must use https, except on this computer")
		}
	case "javascript", "data", "vbscript", "file", "blob", "about", "view-source", "ws", "wss", "ftp":
		return errors.New("this kind of redirect address is not allowed")
	default:
		if !schemeRe.MatchString(scheme) {
			return errors.New("a redirect address is not a valid URL")
		}
	}
	return nil
}

func isLoopback(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// redirectMatches compares exactly, except for the port of an address on the
// person's own computer: an app there takes whichever port is free (RFC 8252).
func redirectMatches(registered []string, asked string) bool {
	if slices.Contains(registered, asked) {
		return true
	}
	a, err := url.Parse(asked)
	if err != nil || a.Scheme != "http" || !isLoopback(a.Hostname()) || validRedirect(asked) != nil {
		return false
	}
	for _, raw := range registered {
		if r, err := url.Parse(raw); err == nil && r.Scheme == "http" && r.Hostname() == a.Hostname() && r.Path == a.Path && r.RawQuery == a.RawQuery {
			return true
		}
	}
	return false
}

func cleanName(name string) string {
	name = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || (r >= 0x200B && r <= 0x200F) || (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) {
			return ' '
		}
		return r
	}, name)), " ")
	if r := []rune(name); len(r) > 80 {
		name = string(r[:80])
	}
	return name
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name         string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_client_metadata", "the body must be JSON")
		return
	}
	if len(req.RedirectURIs) == 0 || len(req.RedirectURIs) > 20 {
		writeErr(w, http.StatusBadRequest, "invalid_redirect_uri", "register 1 to 20 redirect_uris")
		return
	}
	for _, u := range req.RedirectURIs {
		if err := validRedirect(u); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid_redirect_uri", err.Error())
			return
		}
	}
	c := &store.OAuthClient{ID: auth.NewID(clientPrefix), Name: cleanName(req.Name), RedirectURIs: req.RedirectURIs, CreatedAt: s.nowFn()}
	if c.Name == "" {
		c.Name = "MCP client"
	}
	if err := s.store.CreateOAuthClient(r.Context(), c); err != nil {
		slog.Error("register oauth client", "err", err)
		writeErr(w, http.StatusInternalServerError, "server_error", "could not register the client")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"client_id": c.ID, "client_id_issued_at": c.CreatedAt.Unix(), "client_name": c.Name, "redirect_uris": c.RedirectURIs,
		"grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"}, "token_endpoint_auth_method": "none",
	})
}

func (s *Server) client(ctx context.Context, id string) (*store.OAuthClient, error) {
	if strings.HasPrefix(id, "https://") {
		return s.clients.get(ctx, id)
	}
	return s.store.GetOAuthClient(ctx, id)
}

// --- Authorization ---

// Request is what an app asks for. It travels signed through the browser, so
// nothing is stored until a person says yes.
type Request struct {
	ClientID    string   `json:"c"`
	ClientName  string   `json:"n"`
	RedirectURI string   `json:"r"`
	State       string   `json:"s"`
	Challenge   string   `json:"h"`
	Scopes      []string `json:"p"`
	Expires     int64    `json:"e"`
}

func (s *Server) sign(body string) string {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(body))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *Server) seal(req Request) string {
	b, _ := json.Marshal(req)
	body := base64.RawURLEncoding.EncodeToString(b)
	return body + "." + s.sign(body)
}

// Open reads a signed request back.
func (s *Server) Open(sealed string) (*Request, error) {
	body, sig, ok := strings.Cut(sealed, ".")
	if !ok || !hmac.Equal([]byte(sig), []byte(s.sign(body))) {
		return nil, fmt.Errorf("%w: this request is not valid; start again from your app", store.ErrInvalid)
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return nil, store.ErrInvalid
	}
	var req Request
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, store.ErrInvalid
	}
	if s.nowFn().Unix() > req.Expires {
		return nil, fmt.Errorf("%w: this request expired; start again from your app", store.ErrInvalid)
	}
	return &req, nil
}

// Destination says where the answer goes, for a person to recognize: a host,
// or the app on their computer.
func (req *Request) Destination() (where string, local bool) {
	u, err := url.Parse(req.RedirectURI)
	if err != nil {
		return "", false
	}
	if u.Scheme == "http" || u.Scheme == "https" {
		return u.Hostname(), isLoopback(u.Hostname())
	}
	return u.Scheme + "://", true
}

func (s *Server) handleAuthorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	c, err := s.client(r.Context(), q.Get("client_id"))
	if err != nil {
		slog.Warn("oauth client refused", "client_id", q.Get("client_id"), "err", err)
		errorPage(w, "This app is not registered", "Traction does not know the app that sent you here. Remove Traction from the app and connect it again.")
		return
	}
	redirect := q.Get("redirect_uri")
	if redirect == "" && len(c.RedirectURIs) == 1 {
		redirect = c.RedirectURIs[0]
	}
	if !redirectMatches(c.RedirectURIs, redirect) {
		errorPage(w, "This app gave a wrong return address", "The address to go back to is not one the app registered, so Traction stopped here. Remove Traction from the app and connect it again.")
		return
	}
	// From here on, errors go back to the app.
	fail := func(code, description string) {
		http.Redirect(w, r, s.answer(redirect, url.Values{"error": {code}, "error_description": {description}, "state": {q.Get("state")}}), http.StatusFound)
	}
	switch {
	case q.Get("response_type") != "code":
		fail("unsupported_response_type", "response_type must be code")
		return
	case q.Get("code_challenge") == "" || q.Get("code_challenge_method") != "S256":
		fail("invalid_request", "PKCE with S256 is required")
		return
	case len(q.Get("state")) > 2000 || len(q.Get("code_challenge")) != 43:
		fail("invalid_request", "state or code_challenge has a wrong length")
		return
	}
	for _, res := range q["resource"] {
		if !s.isResource(res) {
			fail("invalid_target", "this server only gives access to "+s.Resource)
			return
		}
	}
	scopes := access.Normalize(strings.Fields(q.Get("scope")))
	if len(scopes) == 0 {
		scopes = access.PresetScopes(access.PresetBuild)
	}
	sealed := s.seal(Request{
		ClientID: c.ID, ClientName: c.Name, RedirectURI: redirect, State: q.Get("state"), Challenge: q.Get("code_challenge"),
		Scopes: scopes, Expires: s.nowFn().Add(requestTTL).Unix(),
	})
	http.Redirect(w, r, "/app/connect?request="+url.QueryEscape(sealed), http.StatusFound)
}

func (s *Server) isResource(raw string) bool {
	raw = strings.TrimSuffix(raw, "/")
	return strings.EqualFold(raw, s.Resource) || strings.EqualFold(raw, s.issuer)
}

// answer is the app's return address with the result, and with the issuer so
// the app can tell this server from another.
func (s *Server) answer(redirect string, params url.Values) string {
	u, _ := url.Parse(redirect)
	q := u.Query()
	for k, vals := range params {
		if vals[0] != "" {
			q.Set(k, vals[0])
		}
	}
	q.Set("iss", s.issuer)
	u.RawQuery = q.Encode()
	return u.String()
}

// Approve turns a person's choice into the address that takes the app back
// with a code. The caller has checked that the person may give this grant.
func (s *Server) Approve(ctx context.Context, req *Request, g store.AccessGrant) (string, error) {
	code := auth.NewAPIKey(codePrefix)
	err := s.store.SaveOAuthCode(ctx, &store.OAuthCode{
		Hash: auth.HashToken(code), ClientID: req.ClientID, RedirectURI: req.RedirectURI, Challenge: req.Challenge,
		Grant: g, ExpiresAt: s.nowFn().Add(codeTTL),
	})
	if err != nil {
		return "", err
	}
	return s.answer(req.RedirectURI, url.Values{"code": {code}, "state": {req.State}}), nil
}

// Deny is the address that takes the app back with a no.
func (s *Server) Deny(req *Request) string {
	return s.answer(req.RedirectURI, url.Values{"error": {"access_denied"}, "error_description": {"the person said no"}, "state": {req.State}})
}

func errorPage(w http.ResponseWriter, title, text string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	w.WriteHeader(http.StatusBadRequest)
	fmt.Fprintf(w, `<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>%[1]s</title>
<style>:root{color-scheme:light dark}body{font:16px/1.5 system-ui,sans-serif;max-width:28rem;margin:20vh auto;padding:0 1.5rem}h1{font-size:1.25rem}</style>
<h1>%[1]s</h1><p>%[2]s</p></html>`, html.EscapeString(title), html.EscapeString(text))
}

// --- Tokens ---

func (s *Server) newTokens() (pair []store.AccessToken, accessToken, refreshToken string) {
	now := s.nowFn()
	accessToken, refreshToken = auth.NewAPIKey(accessPrefix), auth.NewAPIKey(refreshPrefix)
	return []store.AccessToken{
		{Hash: auth.HashToken(accessToken), Kind: store.TokenAccess, ExpiresAt: now.Add(accessTTL)},
		{Hash: auth.HashToken(refreshToken), Kind: store.TokenRefresh, ExpiresAt: now.Add(refreshTTL)},
	}, accessToken, refreshToken
}

func (s *Server) handleToken(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_request", "the body must be a form")
		return
	}
	f := r.PostForm
	for _, res := range f["resource"] {
		if !s.isResource(res) {
			writeErr(w, http.StatusBadRequest, "invalid_target", "this server only gives access to "+s.Resource)
			return
		}
	}
	tokens, accessToken, refreshToken := s.newTokens()
	now := s.nowFn()
	expires := now.Add(refreshTTL)
	var g *store.AccessGrant

	switch f.Get("grant_type") {
	case "authorization_code":
		hash := auth.HashToken(f.Get("code"))
		c, err := s.store.GetOAuthCode(r.Context(), hash)
		if err != nil || c.ClientID != f.Get("client_id") || (f.Get("redirect_uri") != "" && c.RedirectURI != f.Get("redirect_uri")) {
			writeErr(w, http.StatusBadRequest, "invalid_grant", "the code is not valid for this client")
			return
		}
		sum := sha256.Sum256([]byte(f.Get("code_verifier")))
		if subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(c.Challenge)) != 1 {
			writeErr(w, http.StatusBadRequest, "invalid_grant", "the code_verifier does not match")
			return
		}
		g = &c.Grant
		g.ID, g.Kind, g.CreatedAt, g.ExpiresAt = auth.NewID("grt"), store.GrantOAuth, now, &expires
		if err := s.store.SpendOAuthCode(r.Context(), hash, now, g, tokens...); err != nil {
			s.tokenErr(w, err)
			return
		}
	case "refresh_token":
		var err error
		g, err = s.store.RotateRefreshToken(r.Context(), auth.HashToken(f.Get("refresh_token")), f.Get("client_id"), now, refreshGrace, expires, tokens...)
		if err != nil {
			s.tokenErr(w, err)
			return
		}
	default:
		writeErr(w, http.StatusBadRequest, "unsupported_grant_type", "use authorization_code or refresh_token")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": accessToken, "token_type": "Bearer", "expires_in": int(accessTTL.Seconds()),
		"refresh_token": refreshToken, "scope": strings.Join(g.Scopes, " "),
	})
}

func (s *Server) tokenErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrTokenReused):
		slog.Warn("oauth secret used twice; connection revoked")
		writeErr(w, http.StatusBadRequest, "invalid_grant", "this was used before, so the connection was revoked; connect again")
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, http.StatusBadRequest, "invalid_grant", "expired or revoked; connect again")
	default:
		slog.Error("oauth token", "err", err)
		writeErr(w, http.StatusInternalServerError, "server_error", "could not issue tokens")
	}
}

// handleRevoke ends the whole connection of a token. An unknown token is no
// error (RFC 7009).
func (s *Server) handleRevoke(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_request", "the body must be a form")
		return
	}
	now := s.nowFn()
	if g, err := s.store.GetGrantByToken(r.Context(), auth.HashToken(r.PostForm.Get("token")), now, store.TokenAccess, store.TokenRefresh); err == nil {
		if err := s.store.RevokeGrant(r.Context(), g.ID, now); err != nil && !errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusInternalServerError, "server_error", "could not revoke")
			return
		}
	}
	cors(w)
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "")
}

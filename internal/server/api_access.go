package server

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/access"
	"github.com/traction-analytics/traction/internal/auth"
	"github.com/traction-analytics/traction/internal/mcp"
	"github.com/traction-analytics/traction/internal/store"
)

func (s *Server) registerAccessRoutes() {
	s.mux.Handle("/mcp", s.mcp)
	s.oauth.Register(s.mux)
	// Clients try these addresses before the right ones: they must read "no",
	// not the dashboard's page.
	s.mux.HandleFunc("/.well-known/", http.NotFound)
	s.mux.HandleFunc("/oauth/", http.NotFound)

	s.mux.HandleFunc("GET /api/connect", s.requireAuth(s.personOnly(s.handleConnectInfo)))
	s.mux.HandleFunc("POST /api/connect", s.requireAuth(s.personOnly(s.handleConnectAnswer)))
	s.mux.HandleFunc("GET /api/orgs/{orgId}/agents", s.requireAuth(s.personOnly(s.handleListAgents)))
	s.mux.HandleFunc("POST /api/orgs/{orgId}/agents/tokens", s.requireAuth(s.personOnly(s.handleCreateAgentToken)))
	s.mux.HandleFunc("PUT /api/orgs/{orgId}/agents/policy", s.requireAuth(s.personOnly(s.handleSetAgentPolicy)))
	s.mux.HandleFunc("GET /api/orgs/{orgId}/agents/activity", s.requireAuth(s.personOnly(s.handleAgentActivity)))
	s.mux.HandleFunc("DELETE /api/orgs/{orgId}/agents/{grantId}", s.requireAuth(s.personOnly(s.handleRevokeAgent)))
}

// personOnly keeps agents away from what decides their own access.
func (s *Server) personOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if access.GrantFrom(r.Context()) != nil {
			writeError(w, http.StatusForbidden, "only a person can do this")
			return
		}
		next(w, r)
	}
}

// dispatch runs an API request for the MCP server, as a person and under a
// grant. It goes straight to the routes: no cookie, no token, no network.
func (s *Server) dispatch(ctx context.Context, user *store.User, method, target string, body []byte) (int, []byte) {
	r, err := http.NewRequestWithContext(context.WithValue(ctx, userCtxKey, user), method, target, bytes.NewReader(body))
	if err != nil {
		return http.StatusBadRequest, []byte(`{"error":"invalid request"}`)
	}
	r.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, r)
	return rec.Code, rec.Body.Bytes()
}

func (s *Server) startAccessCleanup() {
	stop := s.stopBg
	go func() {
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case now := <-ticker.C:
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				if err := s.bundle.Access.PruneAccess(ctx, now, now.AddDate(0, 0, -90)); err != nil {
					slog.Warn("access cleanup", "err", err)
				}
				cancel()
			case <-stop:
				return
			}
		}
	}()
}

// grantRequest is what a person chose to give an agent.
type grantRequest struct {
	OrganizationID string   `json:"organization_id"`
	Name           string   `json:"name"`
	Scopes         []string `json:"scopes"`
	ProjectIDs     []string `json:"project_ids"`
	ExpiresInDays  int      `json:"expires_in_days"`
}

// checkGrant makes sure that the person can give what they chose. The answer
// is only as good as today's role: each call checks the role again.
func (s *Server) checkGrant(r *http.Request, req *grantRequest) error {
	role, err := s.requireOrgRole(r, req.OrganizationID, store.RoleViewer)
	if err != nil {
		return err
	}
	policy, err := s.bundle.Access.AgentPolicy(r.Context(), req.OrganizationID)
	if err != nil {
		return err
	}
	if policy == access.PolicyOff {
		return fmt.Errorf("%w: this organization does not allow AI agents", store.ErrInvalid)
	}
	for _, sc := range req.Scopes {
		if !access.Known(sc) {
			return fmt.Errorf("%w: there is no permission %q", store.ErrInvalid, sc)
		}
		if store.RoleRank(role) < store.RoleRank(access.RoleFor(sc)) {
			return fmt.Errorf("%w: your role, %s, cannot give %s", store.ErrInvalid, role, sc)
		}
	}
	if req.Scopes = access.Normalize(req.Scopes); len(req.Scopes) == 0 {
		return fmt.Errorf("%w: choose at least one permission", store.ErrInvalid)
	}
	projects, err := s.bundle.Meta.ListProjects(r.Context(), req.OrganizationID)
	if err != nil {
		return err
	}
	for _, id := range req.ProjectIDs {
		found := false
		for _, p := range projects {
			found = found || p.ID == id
		}
		if !found {
			return fmt.Errorf("%w: project %s is not in this organization", store.ErrInvalid, id)
		}
	}
	return nil
}

// --- Connecting an app ---

func (s *Server) handleConnectInfo(w http.ResponseWriter, r *http.Request) {
	req, err := s.oauth.Open(r.URL.Query().Get("request"))
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	orgs, err := s.bundle.Meta.ListUserOrganizations(r.Context(), currentUser(r).ID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	type orgInfo struct {
		ID       string           `json:"id"`
		Name     string           `json:"name"`
		Role     string           `json:"role"`
		Policy   string           `json:"policy"`
		Projects []map[string]any `json:"projects"`
	}
	list := []orgInfo{}
	for _, o := range orgs {
		info := orgInfo{ID: o.ID, Name: o.Name, Projects: []map[string]any{}}
		if info.Role, err = s.bundle.Meta.GetMemberRole(r.Context(), o.ID, currentUser(r).ID); err != nil {
			handleStoreErr(w, err)
			return
		}
		if info.Policy, err = s.bundle.Access.AgentPolicy(r.Context(), o.ID); err != nil {
			handleStoreErr(w, err)
			return
		}
		projects, err := s.bundle.Meta.ListProjects(r.Context(), o.ID)
		if err != nil {
			handleStoreErr(w, err)
			return
		}
		for _, p := range projects {
			info.Projects = append(info.Projects, map[string]any{"id": p.ID, "name": p.Name})
		}
		list = append(list, info)
	}
	where, local := req.Destination()
	clientHost := ""
	if u, err := url.Parse(req.ClientID); err == nil && u.Scheme == "https" {
		clientHost = u.Hostname()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"client":        map[string]any{"name": req.ClientName, "verified_host": clientHost, "returns_to": where, "on_this_computer": local},
		"scopes":        req.Scopes,
		"organizations": list,
		"resources":     access.Resources,
		"presets":       access.Presets(),
	})
}

func (s *Server) handleConnectAnswer(w http.ResponseWriter, r *http.Request) {
	// Only the page a person is looking at may answer for them.
	if o := r.Header.Get("Origin"); o != "" {
		if u, err := url.Parse(o); err != nil || (u.Host != r.Host && !strings.EqualFold(o, s.cfg.AppURL)) {
			writeError(w, http.StatusForbidden, "this request came from another site")
			return
		}
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		writeError(w, http.StatusForbidden, "this request came from another site")
		return
	}
	var body struct {
		grantRequest
		Request string `json:"request"`
		Allow   bool   `json:"allow"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	req, err := s.oauth.Open(body.Request)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	if !body.Allow {
		writeJSON(w, http.StatusOK, map[string]any{"redirect_to": s.oauth.Deny(req)})
		return
	}
	if err := s.checkGrant(r, &body.grantRequest); err != nil {
		handleStoreErr(w, err)
		return
	}
	to, err := s.oauth.Approve(r.Context(), req, store.AccessGrant{
		UserID: currentUser(r).ID, OrganizationID: body.OrganizationID, Name: req.ClientName, Scopes: body.Scopes, ProjectIDs: body.ProjectIDs,
	})
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"redirect_to": to})
}

// --- Managing agents ---

// agentsOf says whose agents a person sees: everyone's for an admin, their own
// for the others.
func (s *Server) agentsOf(r *http.Request, orgID string) (userID, role string, err error) {
	role, err = s.requireOrgRole(r, orgID, store.RoleViewer)
	if err != nil {
		return "", "", err
	}
	if store.RoleRank(role) >= store.RoleRank(store.RoleAdmin) {
		return "", role, nil
	}
	return currentUser(r).ID, role, nil
}

func (s *Server) handleListAgents(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgId")
	userID, role, err := s.agentsOf(r, orgID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	list, err := s.bundle.Access.ListGrants(r.Context(), orgID, userID, time.Now())
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	policy, err := s.bundle.Access.AgentPolicy(r.Context(), orgID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"agents": list, "policy": policy, "role": role, "url": s.cfg.AppURL + "/mcp", "resources": access.Resources, "presets": access.Presets(),
	})
}

func (s *Server) handleCreateAgentToken(w http.ResponseWriter, r *http.Request) {
	var req grantRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	req.OrganizationID = r.PathValue("orgId")
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len(req.Name) > 80 {
		writeError(w, http.StatusBadRequest, "give the token a name of up to 80 characters")
		return
	}
	if req.ExpiresInDays < 0 || req.ExpiresInDays > 3650 {
		writeError(w, http.StatusBadRequest, "expires_in_days must be between 0 and 3650")
		return
	}
	if err := s.checkGrant(r, &req); err != nil {
		handleStoreErr(w, err)
		return
	}
	now := time.Now().UTC()
	token := auth.NewAPIKey(mcp.PersonalPrefix)
	u := currentUser(r)
	g := &store.AccessGrant{
		ID: auth.NewID("grt"), UserID: u.ID, UserEmail: u.Email, UserName: u.Name, OrganizationID: req.OrganizationID, Kind: store.GrantPersonal, Name: req.Name,
		Scopes: req.Scopes, ProjectIDs: req.ProjectIDs, TokenHint: token[len(token)-4:], CreatedAt: now,
	}
	if req.ExpiresInDays > 0 {
		at := now.AddDate(0, 0, req.ExpiresInDays)
		g.ExpiresAt = &at
	}
	if err := s.bundle.Access.CreateGrant(r.Context(), g, store.AccessToken{Hash: auth.HashToken(token), Kind: store.TokenPersonal}); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"token": token, "agent": g})
}

func (s *Server) handleRevokeAgent(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgId")
	userID, _, err := s.agentsOf(r, orgID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	g, err := s.bundle.Access.GetGrant(r.Context(), r.PathValue("grantId"))
	if err == nil && (g.OrganizationID != orgID || (userID != "" && g.UserID != userID)) {
		err = store.ErrNotFound
	}
	if err == nil {
		err = s.bundle.Access.RevokeGrant(r.Context(), g.ID, time.Now())
	}
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSetAgentPolicy(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgId")
	if _, err := s.requireOrgRole(r, orgID, store.RoleAdmin); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req struct {
		Policy string `json:"policy"`
	}
	if err := decodeJSON(w, r, &req); err != nil || !access.ValidPolicy(req.Policy) {
		writeError(w, http.StatusBadRequest, "policy must be full, read_only or off")
		return
	}
	if err := s.bundle.Access.SetAgentPolicy(r.Context(), orgID, req.Policy); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"policy": req.Policy})
}

func (s *Server) handleAgentActivity(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgId")
	userID, _, err := s.agentsOf(r, orgID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	q := r.URL.Query()
	aq := store.ActivityQuery{OrganizationID: orgID, UserID: userID, GrantID: q.Get("agent"), ChangesOnly: q.Get("changes") == "true"}
	aq.Limit, _ = strconv.Atoi(q.Get("limit"))
	if b := q.Get("before"); b != "" {
		if aq.Before, err = time.Parse(time.RFC3339Nano, b); err != nil {
			writeError(w, http.StatusBadRequest, "before must be a date")
			return
		}
	}
	list, err := s.bundle.Access.ListAgentActivity(r.Context(), aq)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"activity": list})
}

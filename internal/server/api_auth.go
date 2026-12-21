package server

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/auth"
	"github.com/traction-analytics/traction/internal/store"
)

var slugCleanRe = regexp.MustCompile(`[^a-z0-9-]+`)

type signupRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	Name        string `json:"name"`
	OrgName     string `json:"org_name"`
	ProjectName string `json:"project_name"`
}

func (s *Server) handleSignup(w http.ResponseWriter, r *http.Request) {
	var req signupRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	name := strings.TrimSpace(req.Name)
	if email == "" || !strings.Contains(email, "@") {
		writeError(w, http.StatusBadRequest, "valid email address is required")
		return
	}
	if len(req.Password) < 8 {
		writeError(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}
	if name == "" {
		name = strings.Split(email, "@")[0]
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to hash password")
		return
	}

	now := time.Now().UTC()
	user := &store.User{
		ID:           auth.NewID("usr"),
		Email:        email,
		Name:         name,
		PasswordHash: hash,
		CreatedAt:    now,
	}
	if err := s.bundle.Meta.CreateUser(r.Context(), user); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "an account with this email already exists")
			return
		}
		handleStoreErr(w, err)
		return
	}

	// Automatically create the first Organization and first Project
	orgName := strings.TrimSpace(req.OrgName)
	if orgName == "" {
		orgName = name + "'s Workspace"
	}
	limits := store.LimitsForPlan(store.PlanFree)
	org := &store.Organization{
		ID:                 auth.NewID("org"),
		Name:               orgName,
		Slug:               makeUniqueSlug(orgName),
		OwnerID:            user.ID,
		PlanTier:           limits.Tier,
		MonthlyEventLimit:  limits.EventLimit,
		MonthlyReplayLimit: limits.ReplayLimit,
		SubscriptionStatus: "active",
		CreatedAt:          now,
		Role:               store.RoleOwner,
	}
	if err := s.bundle.Meta.CreateOrganization(r.Context(), org); err != nil {
		handleStoreErr(w, err)
		return
	}

	projName := strings.TrimSpace(req.ProjectName)
	if projName == "" {
		projName = "Production"
	}
	proj := &store.Project{
		ID:             auth.NewID("prj"),
		OrganizationID: org.ID,
		Name:           projName,
		PublicWriteKey: auth.NewAPIKey("pk"),
		SecretAPIKey:   auth.NewAPIKey("sk"),
		ReplayEnabled:  true,
		AllowedDomains: "",
		CreatedAt:      now,
	}
	if err := s.bundle.Meta.CreateProject(r.Context(), proj); err != nil {
		handleStoreErr(w, err)
		return
	}

	rawToken := auth.GenerateToken()
	sess := &store.Session{
		ID:        auth.HashToken(rawToken),
		UserID:    user.ID,
		ExpiresAt: now.Add(auth.SessionTTL),
		CreatedAt: now,
	}
	if err := s.bundle.Meta.CreateSession(r.Context(), sess); err != nil {
		handleStoreErr(w, err)
		return
	}

	auth.SetSessionCookie(w, rawToken, s.cfg.IsProduction())
	writeJSON(w, http.StatusCreated, map[string]any{
		"user":              user,
		"organizations":     []store.Organization{*org},
		"default_project":   proj,
		"self_hosted":       s.cfg.SelfHosted,
		"stripe_configured": s.billingSvc.IsConfigured(),
	})
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	u, err := s.bundle.Meta.GetUserByEmail(r.Context(), req.Email)
	if err != nil || !auth.CheckPassword(u.PasswordHash, req.Password) {
		writeError(w, http.StatusUnauthorized, "invalid email or password")
		return
	}

	now := time.Now().UTC()
	rawToken := auth.GenerateToken()
	sess := &store.Session{
		ID:        auth.HashToken(rawToken),
		UserID:    u.ID,
		ExpiresAt: now.Add(auth.SessionTTL),
		CreatedAt: now,
	}
	if err := s.bundle.Meta.CreateSession(r.Context(), sess); err != nil {
		handleStoreErr(w, err)
		return
	}

	orgs, err := s.bundle.Meta.ListUserOrganizations(r.Context(), u.ID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}

	auth.SetSessionCookie(w, rawToken, s.cfg.IsProduction())
	writeJSON(w, http.StatusOK, map[string]any{
		"user":              u,
		"organizations":     orgs,
		"self_hosted":       s.cfg.SelfHosted,
		"stripe_configured": s.billingSvc.IsConfigured(),
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if token := auth.ReadSessionToken(r); token != "" {
		_ = s.bundle.Meta.DeleteSession(r.Context(), auth.HashToken(token))
	}
	auth.ClearSessionCookie(w, s.cfg.IsProduction())
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	orgs, err := s.bundle.Meta.ListUserOrganizations(r.Context(), u.ID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user":              u,
		"organizations":     orgs,
		"self_hosted":       s.cfg.SelfHosted,
		"stripe_configured": s.billingSvc.IsConfigured(),
	})
}

func makeUniqueSlug(name string) string {
	base := strings.ToLower(strings.TrimSpace(name))
	base = strings.ReplaceAll(base, " ", "-")
	base = slugCleanRe.ReplaceAllString(base, "")
	base = strings.Trim(base, "-")
	if base == "" {
		base = "workspace"
	}
	if len(base) > 28 {
		base = base[:28]
	}
	return base + "-" + auth.NewID("s")[2:8]
}

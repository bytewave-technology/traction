package server

import (
	"context"
	"net/http"
	"time"

	"github.com/traction-analytics/traction/internal/auth"
	"github.com/traction-analytics/traction/internal/demo"
	"github.com/traction-analytics/traction/internal/store"
)

// handleCreateDemoProject adds a project filled with sample data, so the
// product can be explored before the first real event. An organization has one
// at most: asking again replaces it with data up to now.
func (s *Server) handleCreateDemoProject(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgId")
	if _, err := s.requireOrgRole(r, orgID, store.RoleAdmin); err != nil {
		handleStoreErr(w, err)
		return
	}
	s.demoMu.Lock()
	defer s.demoMu.Unlock()

	existing, err := s.bundle.Meta.ListProjects(r.Context(), orgID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	proj, err := s.createDemoProject(r.Context(), orgID, currentUser(r).ID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	for _, p := range existing {
		if p.IsDemo {
			if err := s.bundle.Meta.DeleteProject(r.Context(), p.ID); err != nil {
				handleStoreErr(w, err)
				return
			}
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{"project": proj})
}

func (s *Server) createDemoProject(ctx context.Context, orgID, userID string) (*store.Project, error) {
	proj := &store.Project{
		ID:             auth.NewID("prj"),
		OrganizationID: orgID,
		Name:           demo.ProjectName,
		PublicWriteKey: auth.NewAPIKey("pk"),
		SecretAPIKey:   auth.NewAPIKey("sk"),
		ReplayEnabled:  true,
		IsDemo:         true,
		CreatedAt:      time.Now().UTC(),
	}
	if err := s.bundle.Meta.CreateProject(ctx, proj); err != nil {
		return nil, err
	}
	if err := demo.Seed(ctx, s.bundle, proj.ID, userID); err != nil {
		_ = s.bundle.Meta.DeleteProject(context.WithoutCancel(ctx), proj.ID)
		return nil, err
	}
	return proj, nil
}

// EnableDemoLogin prepares `traction demo`: one user with one sample project,
// signed in by opening /demo. Never call it on a server that holds real data.
func (s *Server) EnableDemoLogin(ctx context.Context) error {
	now := time.Now().UTC()
	hash, err := auth.HashPassword(auth.GenerateToken()[:32]) // nobody signs in with it
	if err != nil {
		return err
	}
	user := &store.User{ID: auth.NewID("usr"), Email: "demo@traction.local", Name: "Demo", PasswordHash: hash, CreatedAt: now}
	if err := s.bundle.Meta.CreateUser(ctx, user); err != nil {
		return err
	}
	limits := store.LimitsForPlan(store.PlanFree)
	org := &store.Organization{
		ID: auth.NewID("org"), Name: "Fieldnote", Slug: makeUniqueSlug("fieldnote"), OwnerID: user.ID,
		PlanTier: limits.Tier, MonthlyEventLimit: limits.EventLimit, MonthlyReplayLimit: limits.ReplayLimit,
		SubscriptionStatus: "active", CreatedAt: now, Role: store.RoleOwner,
	}
	if err := s.bundle.Meta.CreateOrganization(ctx, org); err != nil {
		return err
	}
	if _, err := s.createDemoProject(ctx, org.ID, user.ID); err != nil {
		return err
	}
	s.mux.HandleFunc("GET /demo", func(w http.ResponseWriter, r *http.Request) {
		token := auth.GenerateToken()
		if err := s.bundle.Meta.CreateSession(r.Context(), &store.Session{
			ID: auth.HashToken(token), UserID: user.ID, ExpiresAt: time.Now().UTC().Add(auth.SessionTTL), CreatedAt: time.Now().UTC(),
		}); err != nil {
			handleStoreErr(w, err)
			return
		}
		auth.SetSessionCookie(w, token, s.cfg.IsProduction())
		http.Redirect(w, r, "/app", http.StatusSeeOther)
	})
	return nil
}

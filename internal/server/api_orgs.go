package server

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/auth"
	"github.com/traction-analytics/traction/internal/billing"
	"github.com/traction-analytics/traction/internal/metering"
	"github.com/traction-analytics/traction/internal/store"
)

func (s *Server) handleListOrgs(w http.ResponseWriter, r *http.Request) {
	orgs, err := s.bundle.Meta.ListUserOrganizations(r.Context(), currentUser(r).ID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"organizations": orgs})
}

func (s *Server) handleCreateOrg(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeError(w, http.StatusBadRequest, "organization name is required")
		return
	}

	u := currentUser(r)
	now := time.Now().UTC()
	limits := store.LimitsForPlan(store.PlanFree)
	org := &store.Organization{
		ID:                 auth.NewID("org"),
		Name:               name,
		Slug:               makeUniqueSlug(name),
		OwnerID:            u.ID,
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

	proj := &store.Project{
		ID:             auth.NewID("prj"),
		OrganizationID: org.ID,
		Name:           "Production",
		PublicWriteKey: auth.NewAPIKey("pk"),
		SecretAPIKey:   auth.NewAPIKey("sk"),
		ReplayEnabled:  true,
		CreatedAt:      now,
	}
	if err := s.bundle.Meta.CreateProject(r.Context(), proj); err != nil {
		handleStoreErr(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"organization": org,
		"project":      proj,
	})
}

func (s *Server) handleGetOrgUsage(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgId")
	if _, err := s.requireOrgRole(r, orgID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	org, err := s.bundle.Meta.GetOrganization(r.Context(), orgID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	usage, err := s.meter.GetUsage(r.Context(), orgID, metering.CurrentYearMonth())
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	projCount, err := s.bundle.Meta.CountProjects(r.Context(), orgID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	limits := store.LimitsForPlan(org.PlanTier)
	writeJSON(w, http.StatusOK, map[string]any{
		"organization":      org,
		"usage":             usage,
		"project_count":     projCount,
		"project_limit":     limits.ProjectLimit,
		"retention_days":    limits.RetentionDay,
		"self_hosted":       s.cfg.SelfHosted,
		"stripe_configured": s.billingSvc.IsConfigured(),
	})
}

func (s *Server) handleListMembers(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgId")
	if _, err := s.requireOrgRole(r, orgID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	members, err := s.bundle.Meta.ListOrganizationMembers(r.Context(), orgID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": members})
}

func (s *Server) handleAddMember(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgId")
	callerRole, err := s.requireOrgRole(r, orgID, store.RoleAdmin)
	if err != nil {
		handleStoreErr(w, err)
		return
	}

	var req struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	role := strings.ToLower(strings.TrimSpace(req.Role))
	if store.RoleRank(role) == 0 {
		writeError(w, http.StatusBadRequest, "role must be owner, admin, member, or viewer")
		return
	}
	if role == store.RoleOwner && callerRole != store.RoleOwner {
		writeError(w, http.StatusForbidden, "only organization owners can assign the owner role")
		return
	}

	targetUser, err := s.bundle.Meta.GetUserByEmail(r.Context(), req.Email)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "no Traction user found with that email; ask them to sign up first")
			return
		}
		handleStoreErr(w, err)
		return
	}

	current, err := s.bundle.Meta.GetMemberRole(r.Context(), orgID, targetUser.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) && !errors.Is(err, store.ErrForbidden) {
		handleStoreErr(w, err)
		return
	}
	if current == store.RoleOwner && callerRole != store.RoleOwner {
		writeError(w, http.StatusForbidden, "only an owner can change an owner's role")
		return
	}

	if err := s.bundle.Meta.UpsertOrganizationMember(r.Context(), orgID, targetUser.ID, role); err != nil {
		handleStoreErr(w, err)
		return
	}
	members, _ := s.bundle.Meta.ListOrganizationMembers(r.Context(), orgID)
	writeJSON(w, http.StatusOK, map[string]any{"members": members})
}

func (s *Server) handleRemoveMember(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgId")
	targetUserID := r.PathValue("userId")
	if _, err := s.requireOrgRole(r, orgID, store.RoleAdmin); err != nil {
		handleStoreErr(w, err)
		return
	}
	org, err := s.bundle.Meta.GetOrganization(r.Context(), orgID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	if org.OwnerID == targetUserID {
		writeError(w, http.StatusBadRequest, "cannot remove the organization owner")
		return
	}
	if err := s.bundle.Meta.RemoveOrganizationMember(r.Context(), orgID, targetUserID); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListPlans(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"plans":             billing.PlanCatalog(),
		"self_hosted":       s.cfg.SelfHosted,
		"stripe_configured": s.billingSvc.IsConfigured(),
	})
}

func (s *Server) handleBillingCheckout(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OrgID    string `json:"org_id"`
		Plan     string `json:"plan"`
		Interval string `json:"interval"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if _, err := s.requireOrgRole(r, req.OrgID, store.RoleAdmin); err != nil {
		handleStoreErr(w, err)
		return
	}
	org, err := s.bundle.Meta.GetOrganization(r.Context(), req.OrgID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	url, err := s.billingSvc.CreateCheckoutSession(r.Context(), org, currentUser(r).Email, req.Plan, req.Interval)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"url": url})
}

func (s *Server) handleBillingPortal(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OrgID string `json:"org_id"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if _, err := s.requireOrgRole(r, req.OrgID, store.RoleAdmin); err != nil {
		handleStoreErr(w, err)
		return
	}
	org, err := s.bundle.Meta.GetOrganization(r.Context(), req.OrgID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	url, err := s.billingSvc.CreatePortalSession(r.Context(), org)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"url": url})
}

package server

import (
	"net/http"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/auth"
	"github.com/traction-analytics/traction/internal/ingest"
	"github.com/traction-analytics/traction/internal/store"
)

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgId")
	if _, err := s.requireOrgRole(r, orgID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	projects, err := s.bundle.Meta.ListProjects(r.Context(), orgID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": projects})
}

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgId")
	if _, err := s.requireOrgRole(r, orgID, store.RoleAdmin); err != nil {
		handleStoreErr(w, err)
		return
	}

	var req struct {
		Name           string `json:"name"`
		ReplayEnabled  *bool  `json:"replay_enabled"`
		AllowedDomains string `json:"allowed_domains"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeError(w, http.StatusBadRequest, "project name is required")
		return
	}

	org, err := s.bundle.Meta.GetOrganization(r.Context(), orgID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	limits := store.LimitsForPlan(org.PlanTier)
	if !s.cfg.SelfHosted && limits.ProjectLimit > 0 {
		count, err := s.bundle.Meta.CountProjects(r.Context(), orgID)
		if err != nil {
			handleStoreErr(w, err)
			return
		}
		if count >= limits.ProjectLimit {
			writeError(w, http.StatusForbidden, "project limit reached for your current plan; upgrade to add more projects")
			return
		}
	}

	replayEnabled := true
	if req.ReplayEnabled != nil {
		replayEnabled = *req.ReplayEnabled
	}

	proj := &store.Project{
		ID:             auth.NewID("prj"),
		OrganizationID: orgID,
		Name:           name,
		PublicWriteKey: auth.NewAPIKey("pk"),
		SecretAPIKey:   auth.NewAPIKey("sk"),
		ReplayEnabled:  replayEnabled,
		AllowedDomains: strings.TrimSpace(req.AllowedDomains),
		CreatedAt:      time.Now().UTC(),
	}
	if err := s.bundle.Meta.CreateProject(r.Context(), proj); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"project": proj})
}

func (s *Server) handleUpdateProject(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	proj, _, err := s.requireProjectRole(r, projectID, store.RoleAdmin)
	if err != nil {
		handleStoreErr(w, err)
		return
	}

	var req struct {
		Name           *string `json:"name"`
		ReplayEnabled  *bool   `json:"replay_enabled"`
		AllowedDomains *string `json:"allowed_domains"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		proj.Name = strings.TrimSpace(*req.Name)
	}
	if req.ReplayEnabled != nil {
		proj.ReplayEnabled = *req.ReplayEnabled
	}
	if req.AllowedDomains != nil {
		proj.AllowedDomains = strings.TrimSpace(*req.AllowedDomains)
	}

	if err := s.bundle.Meta.UpdateProject(r.Context(), proj); err != nil {
		handleStoreErr(w, err)
		return
	}
	// The key cache holds the project too (allowed domains, replay).
	s.ingestH.ClearKeyCache()
	writeJSON(w, http.StatusOK, map[string]any{"project": proj})
}

func (s *Server) handleRotateProjectKeys(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	proj, _, err := s.requireProjectRole(r, projectID, store.RoleAdmin)
	if err != nil {
		handleStoreErr(w, err)
		return
	}

	newPub := auth.NewAPIKey("pk")
	newSec := auth.NewAPIKey("sk")
	if err := s.bundle.Meta.RotateProjectKeys(r.Context(), proj.ID, newPub, newSec); err != nil {
		handleStoreErr(w, err)
		return
	}
	// The key cache holds the project too (allowed domains, replay).
	s.ingestH.ClearKeyCache()
	proj.PublicWriteKey = newPub
	proj.SecretAPIKey = newSec
	writeJSON(w, http.StatusOK, map[string]any{"project": proj})
}

func (s *Server) handleDeleteProject(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	proj, _, err := s.requireProjectRole(r, projectID, store.RoleOwner)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	if err := s.bundle.Meta.DeleteProject(r.Context(), proj.ID); err != nil {
		handleStoreErr(w, err)
		return
	}
	// The key cache holds the project too (allowed domains, replay).
	s.ingestH.ClearKeyCache()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleSendTestEvent records an immediate verification event so onboarding users can verify ingestion right away.
func (s *Server) handleSendTestEvent(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	proj, _, err := s.requireProjectRole(r, projectID, store.RoleMember)
	if err != nil {
		handleStoreErr(w, err)
		return
	}

	org, err := s.bundle.Meta.GetOrganization(r.Context(), proj.OrganizationID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	allowed, _, _, err := s.meter.CheckAndRecordEvents(r.Context(), org, 2)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	if !allowed {
		writeError(w, http.StatusTooManyRequests, "monthly event quota exceeded")
		return
	}

	u := currentUser(r)
	uaInfo := ingest.ParseUserAgent(r.UserAgent())
	now := time.Now().UTC()
	sid := auth.NewID("ses")

	events := []store.Event{
		{
			ID:             auth.NewID("ev"),
			ProjectID:      proj.ID,
			EventName:      "$pageview",
			DistinctID:     u.Email,
			SessionID:      sid,
			URL:            s.cfg.AppURL + "/onboarding",
			Pathname:       "/onboarding",
			Referrer:       "traction.dev",
			UTMSource:      "onboarding",
			UTMMedium:      "setup",
			DeviceType:     uaInfo.DeviceType,
			Browser:        uaInfo.Browser,
			OS:             uaInfo.OS,
			Country:        "US",
			PropertiesJSON: `{"source":"test_button","$title":"Onboarding Verification"}`,
			Timestamp:      now.Add(-2 * time.Second),
		},
		{
			ID:             auth.NewID("ev"),
			ProjectID:      proj.ID,
			EventName:      "test_event_verified",
			DistinctID:     u.Email,
			SessionID:      sid,
			URL:            s.cfg.AppURL + "/onboarding",
			Pathname:       "/onboarding",
			Referrer:       "traction.dev",
			UTMSource:      "onboarding",
			UTMMedium:      "setup",
			DeviceType:     uaInfo.DeviceType,
			Browser:        uaInfo.Browser,
			OS:             uaInfo.OS,
			Country:        "US",
			PropertiesJSON: `{"sdk":"traction-js","verified":true,"triggered_by":"` + u.Email + `"}`,
			Timestamp:      now,
		},
	}

	if err := s.bundle.Events.InsertEventsBatch(r.Context(), events); err != nil {
		handleStoreErr(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"events": events,
	})
}

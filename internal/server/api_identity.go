package server

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/auth"
	"github.com/traction-analytics/traction/internal/flags"
	"github.com/traction-analytics/traction/internal/store"
)

// --- Persons ---

func (s *Server) handleListPersons(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	list, total, err := s.bundle.Identity.ListPersons(r.Context(), projectID, q.Get("search"), limit, offset)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"persons": list, "total": total})
}

func (s *Server) handleGetPerson(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	personID := r.PathValue("personId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	p, err := s.bundle.Identity.GetPerson(r.Context(), projectID, personID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}

	// Fetch recent events across all linked distinct IDs.
	events := make([]store.Event, 0)
	start := time.Now().UTC().AddDate(0, 0, -90)
	end := time.Now().UTC()
	for _, did := range p.DistinctIDs {
		if res, err := s.bundle.Events.QueryEvents(r.Context(), store.EventQuery{
			ProjectID: projectID, Start: start, End: end, DistinctID: did, Limit: 30,
		}); err == nil {
			events = append(events, res.Events...)
		}
		if len(events) >= 60 {
			break
		}
	}

	// Evaluate flags for this person in the default environment.
	evaluated := map[string]flags.EvaluationResult{}
	if envs, err := s.bundle.Flags.ListEnvironments(r.Context(), projectID); err == nil && len(envs) > 0 {
		if bundle, err := s.evaluator.LoadEnvBundle(r.Context(), envs[0].ID); err == nil {
			did := p.ID
			if len(p.DistinctIDs) > 0 {
				did = p.DistinctIDs[len(p.DistinctIDs)-1]
			}
			evaluated = flags.EvaluateAll(bundle, flags.EvalContext{DistinctID: did, Properties: p.Properties}, false)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"person": p, "events": events, "flags": evaluated})
}

// --- Groups ---

func (s *Server) handleListGroups(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	list, total, err := s.bundle.Identity.ListGroups(r.Context(), projectID, q.Get("group_type"), q.Get("search"), limit, offset)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": list, "total": total})
}

func (s *Server) handleListGroupTypes(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	types, err := s.bundle.Identity.ListGroupTypes(r.Context(), projectID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"group_types": types})
}

func (s *Server) handleUpsertGroup(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req struct {
		GroupType  string         `json:"group_type"`
		GroupKey   string         `json:"group_key"`
		Properties map[string]any `json:"properties"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.GroupType) == "" || strings.TrimSpace(req.GroupKey) == "" {
		writeError(w, http.StatusBadRequest, "group_type and group_key are required")
		return
	}
	g := &store.Group{
		ProjectID:  projectID,
		GroupType:  strings.ToLower(strings.TrimSpace(req.GroupType)),
		GroupKey:   strings.TrimSpace(req.GroupKey),
		Properties: req.Properties,
		UpdatedAt:  time.Now().UTC(),
	}
	if err := s.bundle.Identity.UpsertGroup(r.Context(), g); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"group": g})
}

// --- Cohorts ---

func (s *Server) handleListCohorts(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	list, err := s.bundle.Identity.ListCohorts(r.Context(), projectID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cohorts": list})
}

func (s *Server) handleCreateCohort(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req struct {
		Name        string                 `json:"name"`
		Description string                 `json:"description"`
		Definition  store.CohortDefinition `json:"definition"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "cohort name is required")
		return
	}
	now := time.Now().UTC()
	c := &store.Cohort{
		ID:          auth.NewID("coh"),
		ProjectID:   projectID,
		Name:        strings.TrimSpace(req.Name),
		Description: strings.TrimSpace(req.Description),
		Definition:  req.Definition,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.bundle.Identity.CreateCohort(r.Context(), c); err != nil {
		handleStoreErr(w, err)
		return
	}
	if members, err := s.bundle.Identity.EvaluateCohortMembers(r.Context(), projectID, c.Definition); err == nil {
		c.MemberCount = int64(len(members))
	}
	s.ingestH.InvalidateCohorts(projectID)
	s.streamHub.PublishAll("cohort_updated")
	writeJSON(w, http.StatusCreated, map[string]any{"cohort": c})
}

func (s *Server) handleUpdateCohort(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	cohortID := r.PathValue("cohortId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	existing, err := s.bundle.Identity.GetCohort(r.Context(), projectID, cohortID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	var req struct {
		Name        *string                 `json:"name"`
		Description *string                 `json:"description"`
		Definition  *store.CohortDefinition `json:"definition"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		existing.Name = strings.TrimSpace(*req.Name)
	}
	if req.Description != nil {
		existing.Description = strings.TrimSpace(*req.Description)
	}
	if req.Definition != nil {
		existing.Definition = *req.Definition
	}
	existing.UpdatedAt = time.Now().UTC()
	if err := s.bundle.Identity.UpdateCohort(r.Context(), existing); err != nil {
		handleStoreErr(w, err)
		return
	}
	s.ingestH.InvalidateCohorts(projectID)
	s.streamHub.PublishAll("cohort_updated")
	writeJSON(w, http.StatusOK, map[string]any{"cohort": existing})
}

func (s *Server) handleDeleteCohort(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	cohortID := r.PathValue("cohortId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	if err := s.bundle.Identity.DeleteCohort(r.Context(), projectID, cohortID); err != nil {
		handleStoreErr(w, err)
		return
	}
	s.ingestH.InvalidateCohorts(projectID)
	s.streamHub.PublishAll("cohort_updated")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// --- Project Settings (Persistence, Autocapture, Replay Scrubbing, Retention, Ignored IPs) ---

func (s *Server) handleGetProjectSettings(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	ps, err := s.bundle.Identity.GetProjectSettings(r.Context(), projectID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": ps})
}

func (s *Server) handleUpdateProjectSettings(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleAdmin); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req store.ProjectSettings
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	req.ProjectID = projectID
	if err := s.bundle.Identity.UpsertProjectSettings(r.Context(), &req); err != nil {
		handleStoreErr(w, err)
		return
	}
	s.ingestH.InvalidateProjectSettings(projectID)
	writeJSON(w, http.StatusOK, map[string]any{"settings": req})
}

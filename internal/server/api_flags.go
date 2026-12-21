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

var flagKeyRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)

func (s *Server) handleListFlags(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	flags, err := s.bundle.Meta.ListFeatureFlags(r.Context(), projectID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"flags": flags})
}

type flagPayload struct {
	Key               *string          `json:"key"`
	Description       *string          `json:"description"`
	Enabled           *bool            `json:"enabled"`
	RolloutPercentage *int             `json:"rollout_percentage"`
	Rules             []store.FlagRule `json:"rules"`
}

func (s *Server) handleCreateFlag(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req flagPayload
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	key := ""
	if req.Key != nil {
		key = strings.TrimSpace(*req.Key)
	}
	if !flagKeyRe.MatchString(key) {
		writeError(w, http.StatusBadRequest, "flag key must be 1-64 alphanumeric characters, dots, dashes, or underscores")
		return
	}
	desc := ""
	if req.Description != nil {
		desc = strings.TrimSpace(*req.Description)
	}
	rollout := 100
	if req.RolloutPercentage != nil {
		rollout = clampInt(*req.RolloutPercentage, 0, 100)
	}
	enabled := false
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	rules := sanitizeFlagRules(req.Rules)

	now := time.Now().UTC()
	flag := &store.FeatureFlag{
		ID:                auth.NewID("flg"),
		ProjectID:         projectID,
		Key:               key,
		Description:       desc,
		Enabled:           enabled,
		RolloutPercentage: rollout,
		Rules:             rules,
		UpdatedAt:         now,
		CreatedAt:         now,
	}
	if err := s.bundle.Meta.CreateFeatureFlag(r.Context(), flag); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "a feature flag with this key already exists in this project")
			return
		}
		handleStoreErr(w, err)
		return
	}
	s.evaluator.InvalidateFlags(projectID)
	writeJSON(w, http.StatusCreated, map[string]any{"flag": flag})
}

func (s *Server) handleUpdateFlag(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	flagID := r.PathValue("flagId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	existing, err := s.bundle.Meta.GetFeatureFlag(r.Context(), projectID, flagID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}

	var req flagPayload
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	if req.Key != nil && strings.TrimSpace(*req.Key) != "" {
		k := strings.TrimSpace(*req.Key)
		if !flagKeyRe.MatchString(k) {
			writeError(w, http.StatusBadRequest, "invalid flag key format")
			return
		}
		existing.Key = k
	}
	if req.Description != nil {
		existing.Description = strings.TrimSpace(*req.Description)
	}
	if req.Enabled != nil {
		existing.Enabled = *req.Enabled
	}
	if req.RolloutPercentage != nil {
		existing.RolloutPercentage = clampInt(*req.RolloutPercentage, 0, 100)
	}
	if req.Rules != nil {
		existing.Rules = sanitizeFlagRules(req.Rules)
		existing.RulesJSON = ""
	}
	existing.UpdatedAt = time.Now().UTC()

	if err := s.bundle.Meta.UpdateFeatureFlag(r.Context(), existing); err != nil {
		handleStoreErr(w, err)
		return
	}
	s.evaluator.InvalidateFlags(projectID)
	writeJSON(w, http.StatusOK, map[string]any{"flag": existing})
}

func (s *Server) handleDeleteFlag(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	flagID := r.PathValue("flagId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	if err := s.bundle.Meta.DeleteFeatureFlag(r.Context(), projectID, flagID); err != nil {
		handleStoreErr(w, err)
		return
	}
	s.evaluator.InvalidateFlags(projectID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func sanitizeFlagRules(in []store.FlagRule) []store.FlagRule {
	out := make([]store.FlagRule, 0, len(in))
	for _, r := range in {
		prop := strings.TrimSpace(r.Property)
		op := strings.ToLower(strings.TrimSpace(r.Operator))
		if prop == "" {
			continue
		}
		if op != "equals" && op != "contains" && op != "ends_with" {
			op = "equals"
		}
		out = append(out, store.FlagRule{
			Property: prop,
			Operator: op,
			Value:    r.Value,
		})
	}
	return out
}

func clampInt(v, min, max int) int {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

package server

import (
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/auth"
	"github.com/traction-analytics/traction/internal/flags"
	"github.com/traction-analytics/traction/internal/store"
)

// --- Environments ---

var flagKeyRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)

func (s *Server) handleListEnvironments(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	envs, err := s.bundle.Flags.ListEnvironments(r.Context(), projectID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"environments": envs})
}

func (s *Server) handleCreateEnvironment(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleAdmin); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req struct {
		Key  string `json:"key"`
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	key := strings.ToLower(strings.TrimSpace(req.Key))
	if !flagKeyRe.MatchString(key) {
		writeError(w, http.StatusBadRequest, "environment key must be alphanumeric/dashes")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = key
	}
	existing, _ := s.bundle.Flags.ListEnvironments(r.Context(), projectID)
	env := &store.Environment{
		ID:             auth.NewID("env"),
		ProjectID:      projectID,
		Key:            key,
		Name:           name,
		PublicWriteKey: auth.NewAPIKey("pk_" + key[:minInt(len(key), 4)]),
		SecretAPIKey:   auth.NewAPIKey("sk_" + key[:minInt(len(key), 4)]),
		SortOrder:      len(existing),
		CreatedAt:      time.Now().UTC(),
	}
	if err := s.bundle.Flags.CreateEnvironment(r.Context(), env); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"environment": env})
}

func (s *Server) handleRotateEnvKeys(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	envID := r.PathValue("envId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleAdmin); err != nil {
		handleStoreErr(w, err)
		return
	}
	env, err := s.bundle.Flags.RotateEnvironmentKeys(r.Context(), projectID, envID, auth.NewAPIKey("pk"), auth.NewAPIKey("sk"))
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	s.ingestH.ClearKeyCache()
	writeJSON(w, http.StatusOK, map[string]any{"environment": env})
}

// --- Feature Flags ---

func (s *Server) handleListFlags(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	envID := r.URL.Query().Get("env_id")
	includeArchived := r.URL.Query().Get("archived") == "true"
	list, err := s.bundle.Flags.ListFlags(r.Context(), projectID, envID, includeArchived)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"flags": list})
}

func (s *Server) handleCreateFlag(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req struct {
		Key           string              `json:"key"`
		Name          string              `json:"name"`
		Description   string              `json:"description"`
		Type          string              `json:"type"`
		Tags          []string            `json:"tags"`
		Owner         string              `json:"owner"`
		IsKillSwitch  bool                `json:"is_kill_switch"`
		Temporary     bool                `json:"temporary"`
		ExpiresAt     *time.Time          `json:"expires_at"`
		HashAttribute string              `json:"hash_attribute"`
		NamespaceID   string              `json:"namespace_id"`
		Variants      []store.FlagVariant `json:"variants"`
		Config        *store.FlagConfig   `json:"config"`
		Reason        string              `json:"reason"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	key := strings.TrimSpace(req.Key)
	if !flagKeyRe.MatchString(key) {
		writeError(w, http.StatusBadRequest, "invalid flag key format")
		return
	}
	flagType := strings.ToLower(strings.TrimSpace(req.Type))
	if flagType != store.FlagTypeString && flagType != store.FlagTypeNumber && flagType != store.FlagTypeJSON {
		flagType = store.FlagTypeBoolean
	}
	u := currentUser(r)
	actorID := ""
	if u != nil {
		actorID = u.ID
	}
	now := time.Now().UTC()
	f := &store.FeatureFlag{
		ID:            auth.NewID("flg"),
		ProjectID:     projectID,
		Key:           key,
		Name:          firstNonEmptyStr(req.Name, key),
		Description:   strings.TrimSpace(req.Description),
		Type:          flagType,
		Tags:          req.Tags,
		Owner:         strings.TrimSpace(req.Owner),
		IsKillSwitch:  req.IsKillSwitch,
		Temporary:     req.Temporary,
		ExpiresAt:     req.ExpiresAt,
		HashAttribute: firstNonEmptyStr(req.HashAttribute, "distinct_id"),
		NamespaceID:   strings.TrimSpace(req.NamespaceID),
		Variants:      req.Variants,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := s.bundle.Flags.CreateFlag(r.Context(), f, req.Config, actorID, req.Reason); err != nil {
		handleStoreErr(w, err)
		return
	}
	s.streamHub.PublishAll("flag_created")
	s.webhooks.Emit(projectID, "flag.created", fmt.Sprintf("Flag `%s` created", f.Key), map[string]any{"flag_key": f.Key, "type": f.Type})
	envID := ""
	if req.Config != nil {
		envID = req.Config.EnvironmentID
	}
	created, _ := s.bundle.Flags.GetFlag(r.Context(), projectID, f.ID, envID)
	writeJSON(w, http.StatusCreated, map[string]any{"flag": created})
}

func (s *Server) handleUpdateFlagMeta(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	flagID := r.PathValue("flagId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	f, err := s.bundle.Flags.GetFlag(r.Context(), projectID, flagID, "")
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	var req struct {
		Name          *string             `json:"name"`
		Description   *string             `json:"description"`
		Tags          []string            `json:"tags"`
		Owner         *string             `json:"owner"`
		IsKillSwitch  *bool               `json:"is_kill_switch"`
		Temporary     *bool               `json:"temporary"`
		ExpiresAt     *time.Time          `json:"expires_at"`
		HashAttribute *string             `json:"hash_attribute"`
		NamespaceID   *string             `json:"namespace_id"`
		Salt          *string             `json:"salt"`
		Variants      []store.FlagVariant `json:"variants"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if req.Name != nil {
		f.Name = strings.TrimSpace(*req.Name)
	}
	if req.Description != nil {
		f.Description = strings.TrimSpace(*req.Description)
	}
	if req.Tags != nil {
		f.Tags = req.Tags
	}
	if req.Owner != nil {
		f.Owner = strings.TrimSpace(*req.Owner)
	}
	if req.IsKillSwitch != nil {
		f.IsKillSwitch = *req.IsKillSwitch
	}
	if req.Temporary != nil {
		f.Temporary = *req.Temporary
	}
	if req.ExpiresAt != nil {
		f.ExpiresAt = req.ExpiresAt
	}
	if req.HashAttribute != nil && strings.TrimSpace(*req.HashAttribute) != "" {
		f.HashAttribute = strings.TrimSpace(*req.HashAttribute)
	}
	if req.NamespaceID != nil {
		f.NamespaceID = strings.TrimSpace(*req.NamespaceID)
	}
	if req.Salt != nil && strings.TrimSpace(*req.Salt) != "" {
		f.Salt = strings.TrimSpace(*req.Salt)
	}
	if len(req.Variants) > 0 {
		f.Variants = req.Variants
	}
	if err := s.bundle.Flags.UpdateFlagMeta(r.Context(), f); err != nil {
		handleStoreErr(w, err)
		return
	}
	s.streamHub.PublishAll("flag_meta_updated")
	writeJSON(w, http.StatusOK, map[string]any{"flag": f})
}

func (s *Server) handleUpdateFlagConfig(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	flagID := r.PathValue("flagId")
	envID := r.PathValue("envId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req struct {
		Config store.FlagConfig `json:"config"`
		Reason string           `json:"reason"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	u := currentUser(r)
	actorID := ""
	if u != nil {
		actorID = u.ID
	}
	cfg, err := s.bundle.Flags.UpdateFlagConfig(r.Context(), projectID, flagID, envID, &req.Config, actorID, req.Reason)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	s.streamHub.Publish(envID, flagID, firstNonEmptyStr(req.Reason, "config_updated"))
	f, _ := s.bundle.Flags.GetFlag(r.Context(), projectID, flagID, envID)
	env, _ := s.bundle.Flags.GetEnvironment(r.Context(), projectID, envID)
	flagKey := flagID
	if f != nil {
		flagKey = f.Key
	}
	envKey := envID
	if env != nil {
		envKey = env.Key
	}
	stateStr := "OFF"
	if cfg.Enabled {
		stateStr = "ON"
	}
	s.webhooks.Emit(projectID, "flag.updated",
		fmt.Sprintf("Flag `%s` set to %s in %s (v%d)%s", flagKey, stateStr, envKey, cfg.Version, reasonSuffix(req.Reason)),
		map[string]any{"flag_key": flagKey, "environment": envKey, "enabled": cfg.Enabled, "version": cfg.Version, "reason": req.Reason},
	)
	writeJSON(w, http.StatusOK, map[string]any{"config": cfg, "flag": f})
}

func (s *Server) handleCopyFlagConfig(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	flagID := r.PathValue("flagId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req struct {
		FromEnvID string `json:"from_env_id"`
		ToEnvID   string `json:"to_env_id"`
		Reason    string `json:"reason"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	u := currentUser(r)
	actorID := ""
	if u != nil {
		actorID = u.ID
	}
	cfg, err := s.bundle.Flags.CopyFlagConfig(r.Context(), projectID, flagID, req.FromEnvID, req.ToEnvID, actorID, req.Reason)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	s.streamHub.Publish(req.ToEnvID, flagID, "config_copied")
	writeJSON(w, http.StatusOK, map[string]any{"config": cfg})
}

func (s *Server) handleArchiveFlag(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	flagID := r.PathValue("flagId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req struct {
		Archived bool `json:"archived"`
	}
	_ = decodeJSON(w, r, &req)
	if err := s.bundle.Flags.ArchiveFlag(r.Context(), projectID, flagID, req.Archived); err != nil {
		handleStoreErr(w, err)
		return
	}
	s.streamHub.PublishAll("flag_archived")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDeleteFlag(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	flagID := r.PathValue("flagId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	if err := s.bundle.Flags.DeleteFlag(r.Context(), projectID, flagID); err != nil {
		handleStoreErr(w, err)
		return
	}
	s.streamHub.PublishAll("flag_deleted")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListFlagRevisions(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	flagID := r.PathValue("flagId")
	envID := r.PathValue("envId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	if _, err := s.bundle.Flags.GetFlag(r.Context(), projectID, flagID, ""); err != nil {
		handleStoreErr(w, err)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	revs, err := s.bundle.Flags.ListFlagRevisions(r.Context(), flagID, envID, limit)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"revisions": revs})
}

func (s *Server) handleRollbackFlagConfig(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	flagID := r.PathValue("flagId")
	envID := r.PathValue("envId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req struct {
		Version int    `json:"version"`
		Reason  string `json:"reason"`
	}
	if err := decodeJSON(w, r, &req); err != nil || req.Version <= 0 {
		writeError(w, http.StatusBadRequest, "valid target version is required")
		return
	}
	u := currentUser(r)
	actorID := ""
	if u != nil {
		actorID = u.ID
	}
	cfg, err := s.bundle.Flags.RollbackFlagConfig(r.Context(), projectID, flagID, envID, req.Version, actorID, req.Reason)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	s.streamHub.Publish(envID, flagID, "rollback")
	s.webhooks.Emit(projectID, "flag.updated", fmt.Sprintf("Flag rolled back to v%d in %s", req.Version, envID), map[string]any{"flag_id": flagID, "target_version": req.Version})
	writeJSON(w, http.StatusOK, map[string]any{"config": cfg})
}

// handleFlagPlayground evaluates one or all flags with full step-by-step trace for debugging.
func (s *Server) handleFlagPlayground(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req struct {
		EnvironmentID string                    `json:"environment_id"`
		FlagKey       string                    `json:"flag_key"`
		DistinctID    string                    `json:"distinct_id"`
		Properties    map[string]any            `json:"properties"`
		Groups        map[string]map[string]any `json:"groups"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	envID := req.EnvironmentID
	if envID == "" {
		if envs, err := s.bundle.Flags.ListEnvironments(r.Context(), projectID); err == nil && len(envs) > 0 {
			envID = envs[0].ID
		}
	} else if _, err := s.bundle.Flags.GetEnvironment(r.Context(), projectID, envID); err != nil {
		handleStoreErr(w, err)
		return
	}
	bundle, err := s.evaluator.LoadEnvBundle(r.Context(), envID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}

	// Merge stored person properties if the distinct_id exists in persons.
	props := map[string]any{}
	if p, err := s.bundle.Identity.GetPersonByDistinctID(r.Context(), projectID, req.DistinctID); err == nil {
		for k, v := range p.Properties {
			props[k] = v
		}
	}
	for k, v := range req.Properties {
		props[k] = v
	}

	// Pre-resolve cohort memberships for this distinct_id.
	cohortIDs := map[string]bool{}
	for cid, coh := range bundle.Cohorts {
		if members, err := s.bundle.Identity.EvaluateCohortMembers(r.Context(), projectID, coh.Definition); err == nil && members[req.DistinctID] {
			cohortIDs[cid] = true
		}
	}

	ec := flags.EvalContext{
		DistinctID: req.DistinctID,
		Properties: props,
		Groups:     req.Groups,
		CohortIDs:  cohortIDs,
	}

	if req.FlagKey != "" {
		flagMap := map[string]store.FeatureFlag{}
		for _, f := range bundle.Flags {
			flagMap[f.Key] = f
		}
		target, ok := flagMap[req.FlagKey]
		if !ok {
			writeError(w, http.StatusNotFound, "flag not found")
			return
		}
		res := flags.EvaluateFlag(target, flagMap, bundle.Segments, ec, nil, true)
		writeJSON(w, http.StatusOK, map[string]any{"result": res})
		return
	}
	all := flags.EvaluateAll(bundle, ec, true)
	writeJSON(w, http.StatusOK, map[string]any{"results": all})
}

// --- Segments ---

func (s *Server) handleListSegments(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	segs, err := s.bundle.Flags.ListSegments(r.Context(), projectID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"segments": segs})
}

func (s *Server) handleCreateSegment(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req store.FlagSegment
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	req.Key = strings.TrimSpace(req.Key)
	if !flagKeyRe.MatchString(req.Key) {
		writeError(w, http.StatusBadRequest, "invalid segment key format")
		return
	}
	now := time.Now().UTC()
	req.ID = auth.NewID("seg")
	req.ProjectID = projectID
	req.Name = firstNonEmptyStr(req.Name, req.Key)
	req.CreatedAt = now
	req.UpdatedAt = now
	if err := s.bundle.Flags.CreateSegment(r.Context(), &req); err != nil {
		handleStoreErr(w, err)
		return
	}
	s.streamHub.PublishAll("segment_created")
	writeJSON(w, http.StatusCreated, map[string]any{"segment": req})
}

func (s *Server) handleUpdateSegment(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	segID := r.PathValue("segmentId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	existing, err := s.bundle.Flags.GetSegment(r.Context(), projectID, segID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	var req store.FlagSegment
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.Key) != "" {
		existing.Key = strings.TrimSpace(req.Key)
	}
	if strings.TrimSpace(req.Name) != "" {
		existing.Name = strings.TrimSpace(req.Name)
	}
	existing.Description = strings.TrimSpace(req.Description)
	if req.Conditions != nil {
		existing.Conditions = req.Conditions
	}
	if req.OrGroups != nil {
		existing.OrGroups = req.OrGroups
	}
	if req.IncludedIDs != nil {
		existing.IncludedIDs = req.IncludedIDs
	}
	if req.ExcludedIDs != nil {
		existing.ExcludedIDs = req.ExcludedIDs
	}
	existing.UpdatedAt = time.Now().UTC()
	if err := s.bundle.Flags.UpdateSegment(r.Context(), existing); err != nil {
		handleStoreErr(w, err)
		return
	}
	s.streamHub.PublishAll("segment_updated")
	writeJSON(w, http.StatusOK, map[string]any{"segment": existing})
}

func (s *Server) handleDeleteSegment(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	segID := r.PathValue("segmentId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	if err := s.bundle.Flags.DeleteSegment(r.Context(), projectID, segID); err != nil {
		handleStoreErr(w, err)
		return
	}
	s.streamHub.PublishAll("segment_deleted")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func firstNonEmptyStr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func reasonSuffix(reason string) string {
	r := strings.TrimSpace(reason)
	if r == "" {
		return ""
	}
	return " — " + r
}

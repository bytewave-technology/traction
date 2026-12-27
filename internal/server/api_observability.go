package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/auth"
	"github.com/traction-analytics/traction/internal/store"
)

// --- Error Tracking ---

func (s *Server) handleListErrorIssues(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	issues, err := s.bundle.Observability.ListErrorIssues(r.Context(), projectID, q.Get("status"), q.Get("search"), limit)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"issues": issues})
}

func (s *Server) handleGetErrorIssue(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	issueID := r.PathValue("issueId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	issue, events, err := s.bundle.Observability.GetErrorIssue(r.Context(), projectID, issueID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"issue": issue, "events": events})
}

func (s *Server) handleUpdateErrorIssueStatus(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	issueID := r.PathValue("issueId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req struct {
		Status string `json:"status"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if err := s.bundle.Observability.UpdateErrorIssueStatus(r.Context(), projectID, issueID, req.Status); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleUploadSourceMap(w http.ResponseWriter, r *http.Request) {
	// Authenticated by sk_... key (for CI/CD builds) OR session cookie.
	key := strings.TrimSpace(r.Header.Get("X-Traction-Key"))
	if key == "" {
		if authz := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(authz, "Bearer ") {
			key = strings.TrimSpace(strings.TrimPrefix(authz, "Bearer "))
		}
	}
	var projectID string
	if key != "" {
		akc, err := s.bundle.Flags.ResolveAPIKey(r.Context(), key)
		if err != nil || !akc.IsSecret {
			writeError(w, http.StatusUnauthorized, "secret API key (sk_...) required to upload source maps")
			return
		}
		projectID = akc.Project.ID
	} else {
		projectID = r.PathValue("projectId")
		if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
			handleStoreErr(w, err)
			return
		}
	}

	var req struct {
		Release  string `json:"release"`
		Filename string `json:"filename"`
		Content  string `json:"content"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 12<<20) // a 10 MiB map, escaped as JSON
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Release == "" || req.Filename == "" || req.Content == "" {
		writeError(w, http.StatusBadRequest, "release, filename, and content are required")
		return
	}
	sm := &store.SourceMapRecord{
		ID:        auth.NewID("map"),
		ProjectID: projectID,
		Release:   strings.TrimSpace(req.Release),
		Filename:  strings.TrimSpace(req.Filename),
		CreatedAt: time.Now().UTC(),
	}
	if err := s.bundle.Observability.SaveSourceMap(r.Context(), sm, []byte(req.Content)); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"source_map": sm})
}

func (s *Server) handleListSourceMaps(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	list, err := s.bundle.Observability.ListSourceMaps(r.Context(), projectID, r.URL.Query().Get("release"))
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"source_maps": list})
}

// --- Session Replay Timeline (Events + Flags active during session) ---

func (s *Server) handleReplayTimeline(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	replayID := r.PathValue("replayId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	rep, err := s.bundle.Replays.GetReplay(r.Context(), projectID, replayID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	timeline, err := s.bundle.Observability.ListSessionTimeline(r.Context(), projectID, rep.SessionID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"timeline": timeline})
}

// --- Surveys ---

func (s *Server) handleListSurveys(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	list, err := s.bundle.Observability.ListSurveys(r.Context(), projectID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"surveys": list})
}

func (s *Server) handleCreateSurvey(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req store.Survey
	if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "survey name is required")
		return
	}
	now := time.Now().UTC()
	req.ID = auth.NewID("srv")
	req.ProjectID = projectID
	req.CreatedAt = now
	req.UpdatedAt = now
	if err := s.bundle.Observability.CreateSurvey(r.Context(), &req); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"survey": req})
}

func (s *Server) handleUpdateSurvey(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	surveyID := r.PathValue("surveyId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	existing, err := s.bundle.Observability.GetSurvey(r.Context(), projectID, surveyID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	var req store.Survey
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.Name) != "" {
		existing.Name = strings.TrimSpace(req.Name)
	}
	existing.Description = strings.TrimSpace(req.Description)
	existing.Active = req.Active
	if len(req.Questions) > 0 {
		existing.Questions = req.Questions
	}
	existing.Targeting = req.Targeting
	existing.UpdatedAt = time.Now().UTC()
	if err := s.bundle.Observability.UpdateSurvey(r.Context(), existing); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"survey": existing})
}

func (s *Server) handleDeleteSurvey(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	surveyID := r.PathValue("surveyId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	if err := s.bundle.Observability.DeleteSurvey(r.Context(), projectID, surveyID); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListSurveyResponses(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	surveyID := r.PathValue("surveyId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := s.bundle.Observability.ListSurveyResponses(r.Context(), projectID, surveyID, limit)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"responses": list})
}

// --- Webhooks ---

func (s *Server) handleListWebhooks(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	list, err := s.bundle.Observability.ListWebhooks(r.Context(), projectID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"webhooks": list})
}

func (s *Server) handleCreateWebhook(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleAdmin); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req store.Webhook
	if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.URL) == "" {
		writeError(w, http.StatusBadRequest, "webhook url is required")
		return
	}
	req.ID = auth.NewID("whk")
	req.ProjectID = projectID
	req.Name = firstNonEmptyStr(req.Name, req.URL)
	if req.Format == "" {
		req.Format = "json"
	}
	req.CreatedAt = time.Now().UTC()
	if err := s.bundle.Observability.CreateWebhook(r.Context(), &req); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"webhook": req})
}

func (s *Server) handleUpdateWebhook(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleAdmin); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req struct {
		Name    *string  `json:"name"`
		Events  []string `json:"events"`
		Enabled *bool    `json:"enabled"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	hooks, err := s.bundle.Observability.ListWebhooks(r.Context(), projectID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	for _, h := range hooks {
		if h.ID != r.PathValue("webhookId") {
			continue
		}
		if req.Name != nil {
			h.Name = firstNonEmptyStr(*req.Name, h.URL)
		}
		if req.Events != nil {
			h.Events = req.Events
		}
		if req.Enabled != nil {
			h.Enabled = *req.Enabled
		}
		if err := s.bundle.Observability.UpdateWebhook(r.Context(), &h); err != nil {
			handleStoreErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"webhook": h})
		return
	}
	handleStoreErr(w, store.ErrNotFound)
}

func (s *Server) handleDeleteWebhook(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	hookID := r.PathValue("webhookId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleAdmin); err != nil {
		handleStoreErr(w, err)
		return
	}
	if err := s.bundle.Observability.DeleteWebhook(r.Context(), projectID, hookID); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleTestWebhook(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	hookID := r.PathValue("webhookId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleAdmin); err != nil {
		handleStoreErr(w, err)
		return
	}
	hooks, err := s.bundle.Observability.ListWebhooks(r.Context(), projectID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	for _, h := range hooks {
		if h.ID == hookID {
			status, err := s.webhooks.Deliver(r.Context(), h, "webhook.test", "Test alert from Traction", map[string]any{"project_id": projectID})
			if err != nil {
				writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "status": status, "error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": status < 400, "status": status})
			return
		}
	}
	writeError(w, http.StatusNotFound, "webhook not found")
}

// --- Maintenance: Backup (VACUUM INTO) & Retention Prune ---

func (s *Server) handleBackupNow(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgId")
	if _, err := s.requireOrgRole(r, orgID, store.RoleOwner); err != nil {
		handleStoreErr(w, err)
		return
	}
	dir := s.cfg.BackupDir
	if dir == "" {
		dir = filepath.Join(filepath.Dir(s.cfg.DBPath), "backups")
	}
	name := fmt.Sprintf("traction-backup-%s.db", time.Now().UTC().Format("20060102-150405"))
	dest := filepath.Join(dir, name)
	if err := s.bundle.Observability.BackupDatabase(r.Context(), dest); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": dest})
}

func (s *Server) handlePruneNow(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgId")
	if _, err := s.requireOrgRole(r, orgID, store.RoleOwner); err != nil {
		handleStoreErr(w, err)
		return
	}
	evDel, repDel, err := s.bundle.Observability.PruneExpiredData(r.Context(), s.cfg.RetentionDays)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "events_deleted": evDel, "replays_deleted": repDel})
}

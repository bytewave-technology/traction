package ingest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/auth"
	"github.com/traction-analytics/traction/internal/store"
)

// HandleErrorIngest accepts structured exceptions from browser JS and server SDKs.
func (h *Handler) HandleErrorIngest(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		writePermissiveCORS(w, r, "")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if h.obs == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "error tracking unavailable"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req struct {
		APIKey      string             `json:"api_key"`
		Type        string             `json:"type"`
		Message     string             `json:"message"`
		StackTrace  string             `json:"stack_trace"`
		Frames      []store.ErrorFrame `json:"frames"`
		DistinctID  string             `json:"distinct_id"`
		SessionID   string             `json:"session_id"`
		URL         string             `json:"url"`
		Release     string             `json:"release"`
		ActiveFlags map[string]any     `json:"active_flags"`
		Context     map[string]any     `json:"context"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON payload"})
		return
	}
	akc, err := h.resolveKey(r, req.APIKey)
	if err != nil {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid API key"})
		return
	}
	if !checkAndWriteCORS(w, r, akc.Project.AllowedDomains) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "origin not allowed"})
		return
	}
	if strings.TrimSpace(req.Message) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "error message is required"})
		return
	}
	errType := strings.TrimSpace(req.Type)
	if errType == "" {
		errType = "Error"
	}
	culprit := ""
	if len(req.Frames) > 0 {
		f := req.Frames[0]
		culprit = fmt.Sprintf("%s:%d", f.Filename, f.Line)
	}
	fpRaw := errType + "|" + truncate(strings.TrimSpace(req.Message), 160) + "|" + culprit
	sum := sha256.Sum256([]byte(fpRaw))
	fingerprint := hex.EncodeToString(sum[:12])

	uaInfo := ParseUserAgent(r.UserAgent())
	ev := &store.ErrorEvent{
		ID:          auth.NewID("eev"),
		ProjectID:   akc.Project.ID,
		Message:     truncate(req.Message, 1024),
		StackTrace:  truncate(req.StackTrace, 16384),
		Frames:      req.Frames,
		DistinctID:  req.DistinctID,
		SessionID:   req.SessionID,
		URL:         truncate(req.URL, 1024),
		Browser:     uaInfo.Browser,
		OS:          uaInfo.OS,
		Release:     req.Release,
		ActiveFlags: req.ActiveFlags,
		Context:     req.Context,
		Timestamp:   time.Now().UTC(),
	}
	issue, isNew, err := h.obs.IngestErrorEvent(r.Context(), ev, errType, truncate(req.Message, 180), culprit, fingerprint)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed recording error"})
		return
	}
	if isNew && h.webhooks != nil {
		h.webhooks.Emit(akc.Project.ID, "error.created",
			fmt.Sprintf("New error `%s`: %s", errType, issue.Title),
			map[string]any{"issue_id": issue.ID, "type": errType, "title": issue.Title, "culprit": culprit, "release": req.Release, "active_flags": req.ActiveFlags},
		)
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "recorded", "issue_id": issue.ID, "is_new": isNew})
}

// HandleActiveSurveys returns active in-app surveys for a project public key.
func (h *Handler) HandleActiveSurveys(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		writePermissiveCORS(w, r, "")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	akc, err := h.resolveKey(r, "")
	if err != nil {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid API key"})
		return
	}
	if !checkAndWriteCORS(w, r, akc.Project.AllowedDomains) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "origin not allowed"})
		return
	}
	if h.obs == nil {
		writeJSON(w, http.StatusOK, map[string]any{"surveys": []any{}})
		return
	}
	surveys, err := h.obs.ListActiveSurveys(r.Context(), akc.Project.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed loading surveys"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"surveys": surveys})
}

// HandleSurveyResponse records an end-user answer to an in-app survey.
func (h *Handler) HandleSurveyResponse(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		writePermissiveCORS(w, r, "")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	var req struct {
		APIKey      string         `json:"api_key"`
		SurveyID    string         `json:"survey_id"`
		DistinctID  string         `json:"distinct_id"`
		SessionID   string         `json:"session_id"`
		Answers     map[string]any `json:"answers"`
		ActiveFlags map[string]any `json:"active_flags"`
		URL         string         `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.SurveyID == "" {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "survey_id and answers required"})
		return
	}
	akc, err := h.resolveKey(r, req.APIKey)
	if err != nil {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid API key"})
		return
	}
	if !checkAndWriteCORS(w, r, akc.Project.AllowedDomains) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "origin not allowed"})
		return
	}
	resp := &store.SurveyResponse{
		ID:          auth.NewID("srsp"),
		SurveyID:    req.SurveyID,
		ProjectID:   akc.Project.ID,
		DistinctID:  req.DistinctID,
		SessionID:   req.SessionID,
		Answers:     req.Answers,
		ActiveFlags: req.ActiveFlags,
		URL:         truncate(req.URL, 1024),
		CreatedAt:   time.Now().UTC(),
	}
	if err := h.obs.RecordSurveyResponse(r.Context(), resp); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed recording response"})
		return
	}
	if h.webhooks != nil {
		h.webhooks.Emit(akc.Project.ID, "survey.response",
			fmt.Sprintf("New survey response on `%s`", req.SurveyID),
			map[string]any{"survey_id": req.SurveyID, "answers": req.Answers, "distinct_id": req.DistinctID},
		)
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "recorded", "id": resp.ID})
}

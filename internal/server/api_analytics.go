package server

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/traction-analytics/traction/internal/store"
)

func (s *Server) handleWebAnalytics(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	start, end := parseTimeRange(r.URL.Query().Get("range"))
	report, err := s.bundle.Events.QueryWebAnalytics(r.Context(), projectID, start, end)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleListEvents(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	q := r.URL.Query()
	start, end := parseTimeRange(q.Get("range"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))

	res, err := s.bundle.Events.QueryEvents(r.Context(), store.EventQuery{
		ProjectID:  projectID,
		Start:      start,
		End:        end,
		EventName:  strings.TrimSpace(q.Get("event_name")),
		DistinctID: strings.TrimSpace(q.Get("distinct_id")),
		Search:     strings.TrimSpace(q.Get("search")),
		Limit:      limit,
		Offset:     offset,
	})
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleListEventNames(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	start, end := parseTimeRange(r.URL.Query().Get("range"))
	names, err := s.bundle.Events.ListEventNames(r.Context(), projectID, start, end)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"event_names": names})
}

func (s *Server) handleFunnel(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req struct {
		Steps []string `json:"steps"`
		Range string   `json:"range"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	cleaned := make([]string, 0, len(req.Steps))
	for _, st := range req.Steps {
		if trimmed := strings.TrimSpace(st); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	if len(cleaned) < 2 || len(cleaned) > 5 {
		writeError(w, http.StatusBadRequest, "funnel requires between 2 and 5 event steps")
		return
	}

	start, end := parseTimeRange(req.Range)
	report, err := s.bundle.Events.QueryFunnel(r.Context(), projectID, cleaned, start, end)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleRetention(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	q := r.URL.Query()
	rangeStr := q.Get("range")
	if rangeStr == "" {
		rangeStr = "90d"
	}
	start, end := parseTimeRange(rangeStr)
	weeks, _ := strconv.Atoi(q.Get("weeks"))
	if weeks <= 0 {
		weeks = 8
	}

	report, err := s.bundle.Events.QueryRetention(r.Context(), projectID, start, end, weeks)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

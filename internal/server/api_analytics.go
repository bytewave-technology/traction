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
	q := store.WebQuery{ProjectID: projectID}
	var err error
	if q.Start, q.End, err = s.timeRange(r.Context(), projectID, r.URL.Query().Get("range")); err != nil {
		handleStoreErr(w, err)
		return
	}
	// ?filter=page:/pricing&filter=country:BR
	for _, f := range r.URL.Query()["filter"] {
		field, value, ok := strings.Cut(f, ":")
		if !ok {
			writeError(w, http.StatusBadRequest, "filter is field:value")
			return
		}
		q.Filters = append(q.Filters, store.WebFilter{Field: field, Value: value})
	}
	report, err := s.bundle.Events.QueryWebAnalytics(r.Context(), q)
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
	start, end, err := s.timeRange(r.Context(), projectID, q.Get("range"))
	if err != nil {
		handleStoreErr(w, err)
		return
	}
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
	start, end, err := s.timeRange(r.Context(), projectID, r.URL.Query().Get("range"))
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	names, err := s.bundle.Events.ListEventNames(r.Context(), projectID, start, end)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"event_names": names})
}

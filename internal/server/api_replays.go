package server

import (
	"net/http"
	"strconv"

	"github.com/traction-analytics/traction/internal/store"
)

func (s *Server) handleListReplays(w http.ResponseWriter, r *http.Request) {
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
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	replays, err := s.bundle.Replays.ListReplays(r.Context(), projectID, start, end, limit)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"replays": replays})
}

func (s *Server) handleGetReplay(w http.ResponseWriter, r *http.Request) {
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
	events, err := s.bundle.Replays.ReadReplayEvents(r.Context(), rep)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"replay": rep,
		"events": events,
	})
}

package server

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/auth"
	"github.com/traction-analytics/traction/internal/store"
)

// --- Actions ---

func (s *Server) handleListActions(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	list, err := s.bundle.Analytics.ListActions(r.Context(), projectID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"actions": list})
}

func (s *Server) handleCreateAction(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req store.Action
	if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "valid action name is required")
		return
	}
	now := time.Now().UTC()
	req.ID = auth.NewID("act")
	req.ProjectID = projectID
	req.CreatedAt = now
	req.UpdatedAt = now
	if err := s.bundle.Analytics.CreateAction(r.Context(), &req); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"action": req})
}

func (s *Server) handleUpdateAction(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req struct {
		Name        *string            `json:"name"`
		Description *string            `json:"description"`
		Steps       []store.ActionStep `json:"steps"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	list, err := s.bundle.Analytics.ListActions(r.Context(), projectID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	for _, a := range list {
		if a.ID != r.PathValue("actionId") {
			continue
		}
		if req.Name != nil {
			if a.Name = strings.TrimSpace(*req.Name); a.Name == "" {
				writeError(w, http.StatusBadRequest, "action name is required")
				return
			}
		}
		if req.Description != nil {
			a.Description = strings.TrimSpace(*req.Description)
		}
		if req.Steps != nil {
			a.Steps = req.Steps
		}
		a.UpdatedAt = time.Now().UTC()
		if err := s.bundle.Analytics.UpdateAction(r.Context(), &a); err != nil {
			handleStoreErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"action": a})
		return
	}
	handleStoreErr(w, store.ErrNotFound)
}

func (s *Server) handleDeleteAction(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	actionID := r.PathValue("actionId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	if err := s.bundle.Analytics.DeleteAction(r.Context(), projectID, actionID); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// --- Event Dictionary / Metadata ---

func (s *Server) handleListEventMeta(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	list, err := s.bundle.Analytics.ListEventMeta(r.Context(), projectID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": list})
}

func (s *Server) handleUpsertEventMeta(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req store.EventMeta
	if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.EventName) == "" {
		writeError(w, http.StatusBadRequest, "event_name is required")
		return
	}
	req.ProjectID = projectID
	if err := s.bundle.Analytics.UpsertEventMeta(r.Context(), &req); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"event": req})
}

// --- Dashboards & Saved Insights ---

func (s *Server) handleListDashboards(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	list, err := s.bundle.Analytics.ListDashboards(r.Context(), projectID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"dashboards": list})
}

func (s *Server) handleGetDashboard(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	dashID := r.PathValue("dashboardId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	d, err := s.bundle.Analytics.GetDashboard(r.Context(), projectID, dashID)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"dashboard": d})
}

func (s *Server) handleCreateDashboard(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req store.Dashboard
	if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "dashboard name is required")
		return
	}
	now := time.Now().UTC()
	req.ID = auth.NewID("dsh")
	req.ProjectID = projectID
	req.CreatedAt = now
	req.UpdatedAt = now
	if err := s.bundle.Analytics.CreateDashboard(r.Context(), &req); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"dashboard": req})
}

func (s *Server) handleUpdateDashboard(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	d, err := s.bundle.Analytics.GetDashboard(r.Context(), projectID, r.PathValue("dashboardId"))
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	var req struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
		Pinned      *bool   `json:"pinned"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			writeError(w, http.StatusBadRequest, "dashboard name is required")
			return
		}
		d.Name = strings.TrimSpace(*req.Name)
	}
	if req.Description != nil {
		d.Description = *req.Description
	}
	if req.Pinned != nil {
		d.Pinned = *req.Pinned
	}
	d.UpdatedAt = time.Now().UTC()
	if err := s.bundle.Analytics.UpdateDashboard(r.Context(), d); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"dashboard": d})
}

func (s *Server) handleDeleteDashboard(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	dashID := r.PathValue("dashboardId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	if err := s.bundle.Analytics.DeleteDashboard(r.Context(), projectID, dashID); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListInsights(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	list, err := s.bundle.Analytics.ListInsights(r.Context(), projectID, r.URL.Query().Get("dashboard_id"))
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"insights": list})
}

func (s *Server) handleCreateInsight(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req store.Insight
	if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "insight name is required")
		return
	}
	now := time.Now().UTC()
	req.ID = auth.NewID("ins")
	req.ProjectID = projectID
	if req.Kind == "" {
		req.Kind = "trends"
	}
	if !insightKinds[req.Kind] {
		writeError(w, http.StatusBadRequest, "unknown insight kind")
		return
	}
	if req.DashboardID != "" {
		if _, err := s.bundle.Analytics.GetDashboard(r.Context(), projectID, req.DashboardID); err != nil {
			handleStoreErr(w, err)
			return
		}
	}
	if req.DashboardID != "" && req.SortOrder == 0 {
		// A new tile goes after the dashboard's others.
		existing, err := s.bundle.Analytics.ListInsights(r.Context(), projectID, req.DashboardID)
		if err != nil {
			handleStoreErr(w, err)
			return
		}
		req.SortOrder = len(existing)
	}
	req.CreatedAt = now
	req.UpdatedAt = now
	if err := s.bundle.Analytics.CreateInsight(r.Context(), &req); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"insight": req})
}

func (s *Server) handleUpdateInsight(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	ins, err := s.bundle.Analytics.GetInsight(r.Context(), projectID, r.PathValue("insightId"))
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	var req struct {
		Name        *string        `json:"name"`
		Description *string        `json:"description"`
		Kind        *string        `json:"kind"`
		QueryConfig map[string]any `json:"query_config"`
		DashboardID *string        `json:"dashboard_id"`
		ColSpan     *int           `json:"col_span"`
		SortOrder   *int           `json:"sort_order"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			writeError(w, http.StatusBadRequest, "insight name is required")
			return
		}
		ins.Name = strings.TrimSpace(*req.Name)
	}
	if req.Description != nil {
		ins.Description = *req.Description
	}
	if req.Kind != nil {
		if !insightKinds[*req.Kind] {
			writeError(w, http.StatusBadRequest, "unknown insight kind")
			return
		}
		ins.Kind = *req.Kind
	}
	if req.QueryConfig != nil {
		ins.QueryConfig = req.QueryConfig
	}
	if req.DashboardID != nil {
		if *req.DashboardID != "" {
			if _, err := s.bundle.Analytics.GetDashboard(r.Context(), projectID, *req.DashboardID); err != nil {
				handleStoreErr(w, err)
				return
			}
		}
		ins.DashboardID = *req.DashboardID
	}
	if req.ColSpan != nil {
		ins.ColSpan = 1
		if *req.ColSpan == 2 {
			ins.ColSpan = 2
		}
	}
	if req.SortOrder != nil {
		ins.SortOrder = *req.SortOrder
	}
	ins.UpdatedAt = time.Now().UTC()
	if err := s.bundle.Analytics.UpdateInsight(r.Context(), ins); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"insight": ins})
}

// handleRunInsight runs a saved insight. ?range= replaces its own range, so
// a dashboard can show every tile over the same period.
func (s *Server) handleRunInsight(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	ins, err := s.bundle.Analytics.GetInsight(r.Context(), projectID, r.PathValue("insightId"))
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	if _, _, err := s.requireProjectRole(r, projectID, queryRole(ins.Kind)); err != nil {
		handleStoreErr(w, err)
		return
	}
	cfg, _ := json.Marshal(ins.QueryConfig)
	res, err := s.runQuery(r.Context(), projectID, ins.Kind, cfg, strings.TrimSpace(r.URL.Query().Get("range")))
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"insight": ins, "result": res})
}

func (s *Server) handleDeleteInsight(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	insightID := r.PathValue("insightId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	if err := s.bundle.Analytics.DeleteInsight(r.Context(), projectID, insightID); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// --- Funnels, Retention, Trends, Paths, Stickiness, SQL Explorer ---

// serveQuery answers a query endpoint: the JSON body (or, for GET, the URL
// query turned into one) is the query's request.
func (s *Server) serveQuery(kind string, fromURL func(r *http.Request) any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		projectID := r.PathValue("projectId")
		if _, _, err := s.requireProjectRole(r, projectID, queryRole(kind)); err != nil {
			handleStoreErr(w, err)
			return
		}
		var cfg []byte
		if fromURL != nil {
			cfg, _ = json.Marshal(fromURL(r))
		} else {
			r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
			body, err := io.ReadAll(r.Body)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid JSON payload")
				return
			}
			cfg = body
		}
		res, err := s.runQuery(r.Context(), projectID, kind, cfg, "")
		if err != nil {
			handleStoreErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func retentionFromURL(r *http.Request) any {
	q := r.URL.Query()
	periods, _ := strconv.Atoi(q.Get("periods"))
	return retentionRequest{
		Range:              q.Get("range"),
		Granularity:        q.Get("granularity"),
		Periods:            periods,
		StartEvent:         q.Get("start_event"),
		ReturnEvent:        q.Get("return_event"),
		CohortID:           q.Get("cohort_id"),
		GroupType:          q.Get("group_type"),
		FilterTestAccounts: q.Get("filter_test_accounts") == "true",
	}
}

func pathsFromURL(r *http.Request) any {
	q := r.URL.Query()
	steps, _ := strconv.Atoi(q.Get("max_steps"))
	return pathsRequest{Range: q.Get("range"), Mode: q.Get("mode"), MaxSteps: steps}
}

func stickinessFromURL(r *http.Request) any {
	q := r.URL.Query()
	return stickinessRequest{Range: q.Get("range"), EventName: q.Get("event_name")}
}

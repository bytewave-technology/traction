package server

import (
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
	list, err := s.bundle.AnalyticsV2.ListActions(r.Context(), projectID)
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
	if err := s.bundle.AnalyticsV2.CreateAction(r.Context(), &req); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"action": req})
}

func (s *Server) handleDeleteAction(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	actionID := r.PathValue("actionId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	if err := s.bundle.AnalyticsV2.DeleteAction(r.Context(), projectID, actionID); err != nil {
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
	list, err := s.bundle.AnalyticsV2.ListEventMeta(r.Context(), projectID)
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
	if err := s.bundle.AnalyticsV2.UpsertEventMeta(r.Context(), &req); err != nil {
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
	list, err := s.bundle.AnalyticsV2.ListDashboards(r.Context(), projectID)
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
	d, err := s.bundle.AnalyticsV2.GetDashboard(r.Context(), projectID, dashID)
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
	if err := s.bundle.AnalyticsV2.CreateDashboard(r.Context(), &req); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"dashboard": req})
}

func (s *Server) handleDeleteDashboard(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	dashID := r.PathValue("dashboardId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	if err := s.bundle.AnalyticsV2.DeleteDashboard(r.Context(), projectID, dashID); err != nil {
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
	list, err := s.bundle.AnalyticsV2.ListInsights(r.Context(), projectID, r.URL.Query().Get("dashboard_id"))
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
	req.CreatedAt = now
	req.UpdatedAt = now
	if err := s.bundle.AnalyticsV2.CreateInsight(r.Context(), &req); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"insight": req})
}

func (s *Server) handleDeleteInsight(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	insightID := r.PathValue("insightId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	if err := s.bundle.AnalyticsV2.DeleteInsight(r.Context(), projectID, insightID); err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// --- Funnels v2, Retention v2, Trends, Paths, Stickiness, SQL Explorer ---

func (s *Server) handleFunnelV2(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req struct {
		Steps         []string             `json:"steps"`
		Range         string               `json:"range"`
		WindowSeconds int64                `json:"window_seconds"`
		OrderMode     string               `json:"order_mode"`
		Breakdown     string               `json:"breakdown"`
		Filters       []store.PropertyFilter `json:"filters"`
		CohortID      string               `json:"cohort_id"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	cleaned := make([]string, 0, len(req.Steps))
	for _, st := range req.Steps {
		if t := strings.TrimSpace(st); t != "" {
			cleaned = append(cleaned, t)
		}
	}
	if len(cleaned) < 2 || len(cleaned) > 8 {
		writeError(w, http.StatusBadRequest, "funnel requires 2 to 8 event steps")
		return
	}
	start, end := parseTimeRange(req.Range)
	report, err := s.bundle.AnalyticsV2.QueryFunnelV2(r.Context(), store.FunnelQueryV2{
		ProjectID:     projectID,
		Steps:         cleaned,
		Start:         start,
		End:           end,
		WindowSeconds: req.WindowSeconds,
		OrderMode:     req.OrderMode,
		Breakdown:     strings.TrimSpace(req.Breakdown),
		Filters:       req.Filters,
		CohortID:      req.CohortID,
	})
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleRetentionV2(w http.ResponseWriter, r *http.Request) {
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
	periods, _ := strconv.Atoi(q.Get("periods"))
	report, err := s.bundle.AnalyticsV2.QueryRetentionV2(r.Context(), store.RetentionQueryV2{
		ProjectID:   projectID,
		Start:       start,
		End:         end,
		Granularity: q.Get("granularity"),
		Periods:     periods,
		StartEvent:  strings.TrimSpace(q.Get("start_event")),
		ReturnEvent: strings.TrimSpace(q.Get("return_event")),
		CohortID:    strings.TrimSpace(q.Get("cohort_id")),
	})
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleTrends(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req struct {
		Range       string               `json:"range"`
		Interval    string               `json:"interval"`
		Aggregation string               `json:"aggregation"`
		Series      []string             `json:"series"`
		Property    string               `json:"property"`
		Breakdown   string               `json:"breakdown"`
		Filters     []store.PropertyFilter `json:"filters"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	start, end := parseTimeRange(req.Range)
	report, err := s.bundle.AnalyticsV2.QueryTrends(r.Context(), store.TrendsQuery{
		ProjectID:   projectID,
		Start:       start,
		End:         end,
		Interval:    req.Interval,
		Aggregation: req.Aggregation,
		Series:      req.Series,
		Property:    req.Property,
		Breakdown:   req.Breakdown,
		Filters:     req.Filters,
	})
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handlePaths(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	q := r.URL.Query()
	start, end := parseTimeRange(q.Get("range"))
	steps, _ := strconv.Atoi(q.Get("max_steps"))
	report, err := s.bundle.AnalyticsV2.QueryPaths(r.Context(), projectID, q.Get("mode"), start, end, steps)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleStickiness(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	q := r.URL.Query()
	start, end := parseTimeRange(q.Get("range"))
	report, err := s.bundle.AnalyticsV2.QueryStickiness(r.Context(), projectID, strings.TrimSpace(q.Get("event_name")), start, end)
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleSQLQuery(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleMember); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req struct {
		Query   string `json:"query"`
		MaxRows int    `json:"max_rows"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	res, err := s.bundle.AnalyticsV2.ExecuteReadOnlySQL(r.Context(), projectID, req.Query, req.MaxRows)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

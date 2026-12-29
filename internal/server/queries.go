package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/traction-analytics/traction/internal/access"
	"github.com/traction-analytics/traction/internal/store"
)

// Each kind of query has one request shape, used by its own endpoint and by
// saved insights (whose query_config is that request).

var insightKinds = map[string]bool{
	"trends": true, "funnel": true, "retention": true, "paths": true, "stickiness": true, "sql": true,
}

type trendsRequest struct {
	store.TrendsQuery
	Range string `json:"range"`
}

type funnelRequest struct {
	Steps              []string               `json:"steps"`
	Range              string                 `json:"range"`
	WindowSeconds      int64                  `json:"window_seconds"`
	OrderMode          string                 `json:"order_mode"`
	Breakdown          string                 `json:"breakdown"`
	Filters            []store.PropertyFilter `json:"filters"`
	CohortID           string                 `json:"cohort_id"`
	GroupType          string                 `json:"group_type"`
	FilterTestAccounts bool                   `json:"filter_test_accounts"`
}

type retentionRequest struct {
	Range              string                 `json:"range"`
	Granularity        string                 `json:"granularity"`
	Periods            int                    `json:"periods"`
	StartEvent         string                 `json:"start_event"`
	ReturnEvent        string                 `json:"return_event"`
	Filters            []store.PropertyFilter `json:"filters"`
	CohortID           string                 `json:"cohort_id"`
	GroupType          string                 `json:"group_type"`
	FilterTestAccounts bool                   `json:"filter_test_accounts"`
}

type pathsRequest struct {
	Range    string `json:"range"`
	Mode     string `json:"mode"`
	MaxSteps int    `json:"max_steps"`
}

type stickinessRequest struct {
	Range     string `json:"range"`
	EventName string `json:"event_name"`
}

type sqlRequest struct {
	Query   string `json:"query"`
	MaxRows int    `json:"max_rows"`
}

// runQuery runs a query of kind from its JSON request. rangeOverride, when
// set, replaces the request's range (a dashboard's date filter).
func (s *Server) runQuery(ctx context.Context, projectID, kind string, cfg []byte, rangeOverride string) (any, error) {
	if len(bytes.TrimSpace(cfg)) == 0 {
		cfg = []byte("{}")
	}
	decode := func(dst any) error {
		dec := json.NewDecoder(bytes.NewReader(cfg))
		if err := dec.Decode(dst); err != nil {
			return fmt.Errorf("%w: invalid %s query: %v", store.ErrInvalid, kind, err)
		}
		return nil
	}
	pickRange := func(r, def string) string {
		if rangeOverride != "" {
			return rangeOverride
		}
		if r == "" {
			return def
		}
		return r
	}

	// A saved insight can hold SQL, which reaches more than its own numbers.
	if kind == "sql" {
		if err := access.Require(ctx, "sql:read"); err != nil {
			return nil, err
		}
	}

	switch kind {
	case "trends":
		var req trendsRequest
		if err := decode(&req); err != nil {
			return nil, err
		}
		q := req.TrendsQuery
		q.ProjectID = projectID
		var err error
		if q.Start, q.End, err = s.timeRange(ctx, projectID, pickRange(req.Range, "30d")); err != nil {
			return nil, err
		}
		return s.bundle.Analytics.QueryTrends(ctx, q)

	case "funnel":
		var req funnelRequest
		if err := decode(&req); err != nil {
			return nil, err
		}
		steps := make([]string, 0, len(req.Steps))
		for _, st := range req.Steps {
			if t := strings.TrimSpace(st); t != "" {
				steps = append(steps, t)
			}
		}
		if len(steps) < 2 || len(steps) > 8 {
			return nil, fmt.Errorf("%w: funnel requires 2 to 8 event steps", store.ErrInvalid)
		}
		start, end, err := s.timeRange(ctx, projectID, pickRange(req.Range, "30d"))
		if err != nil {
			return nil, err
		}
		return s.bundle.Analytics.QueryFunnel(ctx, store.FunnelQuery{
			ProjectID:          projectID,
			Steps:              steps,
			Start:              start,
			End:                end,
			WindowSeconds:      req.WindowSeconds,
			OrderMode:          req.OrderMode,
			Breakdown:          strings.TrimSpace(req.Breakdown),
			Filters:            req.Filters,
			CohortID:           strings.TrimSpace(req.CohortID),
			GroupType:          strings.TrimSpace(req.GroupType),
			FilterTestAccounts: req.FilterTestAccounts,
		})

	case "retention":
		var req retentionRequest
		if err := decode(&req); err != nil {
			return nil, err
		}
		start, end, err := s.timeRange(ctx, projectID, pickRange(req.Range, "90d"))
		if err != nil {
			return nil, err
		}
		return s.bundle.Analytics.QueryRetention(ctx, store.RetentionQuery{
			ProjectID:          projectID,
			Start:              start,
			End:                end,
			Granularity:        req.Granularity,
			Periods:            req.Periods,
			StartEvent:         strings.TrimSpace(req.StartEvent),
			ReturnEvent:        strings.TrimSpace(req.ReturnEvent),
			Filters:            req.Filters,
			CohortID:           strings.TrimSpace(req.CohortID),
			GroupType:          strings.TrimSpace(req.GroupType),
			FilterTestAccounts: req.FilterTestAccounts,
		})

	case "paths":
		var req pathsRequest
		if err := decode(&req); err != nil {
			return nil, err
		}
		start, end, err := s.timeRange(ctx, projectID, pickRange(req.Range, "30d"))
		if err != nil {
			return nil, err
		}
		return s.bundle.Analytics.QueryPaths(ctx, projectID, req.Mode, start, end, req.MaxSteps)

	case "stickiness":
		var req stickinessRequest
		if err := decode(&req); err != nil {
			return nil, err
		}
		start, end, err := s.timeRange(ctx, projectID, pickRange(req.Range, "30d"))
		if err != nil {
			return nil, err
		}
		return s.bundle.Analytics.QueryStickiness(ctx, projectID, strings.TrimSpace(req.EventName), start, end)

	case "sql":
		var req sqlRequest
		if err := decode(&req); err != nil {
			return nil, err
		}
		res, err := s.bundle.Analytics.ExecuteReadOnlySQL(ctx, projectID, req.Query, req.MaxRows)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", store.ErrInvalid, err)
		}
		return res, nil
	}
	return nil, fmt.Errorf("%w: unknown insight kind %q", store.ErrInvalid, kind)
}

// queryRole is the role a query needs: the SQL explorer is for members.
func queryRole(kind string) string {
	if kind == "sql" {
		return store.RoleMember
	}
	return store.RoleViewer
}

// handleRunQuery runs a query of any kind without saving it.
func (s *Server) handleRunQuery(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if _, _, err := s.requireProjectRole(r, projectID, store.RoleViewer); err != nil {
		handleStoreErr(w, err)
		return
	}
	var req struct {
		Kind  string          `json:"kind"`
		Query json.RawMessage `json:"query"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if _, _, err := s.requireProjectRole(r, projectID, queryRole(req.Kind)); err != nil {
		handleStoreErr(w, err)
		return
	}
	res, err := s.runQuery(r.Context(), projectID, req.Kind, req.Query, "")
	if err != nil {
		handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

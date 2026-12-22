package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

// --- Namespaces (Mutual Exclusion Groups) ---

func (s *SQLiteStore) ListNamespaces(ctx context.Context, projectID string) ([]store.Namespace, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, key, name, description, created_at FROM experiment_namespaces WHERE project_id = ? ORDER BY created_at DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]store.Namespace, 0)
	for rows.Next() {
		var ns store.Namespace
		var createdMs int64
		if err := rows.Scan(&ns.ID, &ns.ProjectID, &ns.Key, &ns.Name, &ns.Description, &createdMs); err != nil {
			return nil, err
		}
		ns.CreatedAt = time.UnixMilli(createdMs).UTC()
		ns.Allocations = map[string][2]int{}
		list = append(list, ns)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Populate allocations from active experiments.
	eRows, err := s.db.QueryContext(ctx,
		`SELECT id, namespace_id, namespace_start_bps, namespace_end_bps FROM experiments WHERE project_id = ? AND namespace_id != '' AND status IN ('draft','running','paused')`,
		projectID,
	)
	if err == nil {
		allocs := map[string]map[string][2]int{}
		for eRows.Next() {
			var eid, nsid string
			var st, en int
			if err := eRows.Scan(&eid, &nsid, &st, &en); err == nil {
				if allocs[nsid] == nil {
					allocs[nsid] = map[string][2]int{}
				}
				allocs[nsid][eid] = [2]int{st, en}
			}
		}
		eRows.Close()
		for i := range list {
			if a, ok := allocs[list[i].ID]; ok {
				list[i].Allocations = a
			}
		}
	}
	return list, nil
}

func (s *SQLiteStore) CreateNamespace(ctx context.Context, ns *store.Namespace) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO experiment_namespaces (id, project_id, key, name, description, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		ns.ID, ns.ProjectID, strings.ToLower(strings.TrimSpace(ns.Key)), ns.Name, ns.Description, ns.CreatedAt.UTC().UnixMilli(),
	)
	if isUniqueConstraintErr(err) {
		return store.ErrConflict
	}
	return err
}

func (s *SQLiteStore) DeleteNamespace(ctx context.Context, projectID, nsID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM experiment_namespaces WHERE project_id = ? AND id = ?`, projectID, nsID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	return nil
}

// --- Metrics ---

func (s *SQLiteStore) ListMetrics(ctx context.Context, projectID string) ([]store.Metric, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, name, description, type, event_name, denominator_event, property_name,
		        funnel_steps_json, window_hours, direction, is_guardrail, created_at, updated_at
		 FROM metrics WHERE project_id = ? ORDER BY created_at DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]store.Metric, 0)
	for rows.Next() {
		var m store.Metric
		var stepsRaw string
		var guardInt int
		var createdMs, updatedMs int64
		if err := rows.Scan(&m.ID, &m.ProjectID, &m.Name, &m.Description, &m.Type, &m.EventName, &m.DenominatorEvent,
			&m.PropertyName, &stepsRaw, &m.WindowHours, &m.Direction, &guardInt, &createdMs, &updatedMs); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(stepsRaw), &m.FunnelSteps)
		m.IsGuardrail = guardInt != 0
		m.CreatedAt = time.UnixMilli(createdMs).UTC()
		m.UpdatedAt = time.UnixMilli(updatedMs).UTC()
		list = append(list, m)
	}
	return list, rows.Err()
}

func (s *SQLiteStore) GetMetric(ctx context.Context, projectID, metricID string) (*store.Metric, error) {
	var m store.Metric
	var stepsRaw string
	var guardInt int
	var createdMs, updatedMs int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, project_id, name, description, type, event_name, denominator_event, property_name,
		        funnel_steps_json, window_hours, direction, is_guardrail, created_at, updated_at
		 FROM metrics WHERE project_id = ? AND id = ?`,
		projectID, metricID,
	).Scan(&m.ID, &m.ProjectID, &m.Name, &m.Description, &m.Type, &m.EventName, &m.DenominatorEvent,
		&m.PropertyName, &stepsRaw, &m.WindowHours, &m.Direction, &guardInt, &createdMs, &updatedMs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(stepsRaw), &m.FunnelSteps)
	m.IsGuardrail = guardInt != 0
	m.CreatedAt = time.UnixMilli(createdMs).UTC()
	m.UpdatedAt = time.UnixMilli(updatedMs).UTC()
	return &m, nil
}

func (s *SQLiteStore) CreateMetric(ctx context.Context, m *store.Metric) error {
	if m.Direction == "" {
		m.Direction = store.MetricDirIncrease
	}
	if m.WindowHours <= 0 {
		m.WindowHours = 168
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO metrics
		 (id, project_id, name, description, type, event_name, denominator_event, property_name, funnel_steps_json, window_hours, direction, is_guardrail, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.ProjectID, m.Name, m.Description, m.Type, m.EventName, m.DenominatorEvent, m.PropertyName,
		marshalJSON(m.FunnelSteps, "[]"), m.WindowHours, m.Direction, boolToInt(m.IsGuardrail),
		m.CreatedAt.UTC().UnixMilli(), m.UpdatedAt.UTC().UnixMilli(),
	)
	return err
}

func (s *SQLiteStore) UpdateMetric(ctx context.Context, m *store.Metric) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE metrics
		 SET name = ?, description = ?, type = ?, event_name = ?, denominator_event = ?, property_name = ?,
		     funnel_steps_json = ?, window_hours = ?, direction = ?, is_guardrail = ?, updated_at = ?
		 WHERE project_id = ? AND id = ?`,
		m.Name, m.Description, m.Type, m.EventName, m.DenominatorEvent, m.PropertyName,
		marshalJSON(m.FunnelSteps, "[]"), m.WindowHours, m.Direction, boolToInt(m.IsGuardrail),
		m.UpdatedAt.UTC().UnixMilli(), m.ProjectID, m.ID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) DeleteMetric(ctx context.Context, projectID, metricID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM metrics WHERE project_id = ? AND id = ?`, projectID, metricID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	return nil
}

// --- Experiments ---

func (s *SQLiteStore) ListExperiments(ctx context.Context, projectID string) ([]store.Experiment, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT e.id, e.project_id, e.environment_id, e.flag_id, COALESCE(f.key, ''), e.name, e.hypothesis,
		        e.status, e.salt, e.hash_attribute, e.namespace_id, e.namespace_start_bps, e.namespace_end_bps,
		        e.traffic_allocation_bps, e.variants_json, e.metrics_json, e.min_sample_size, e.min_days,
		        e.significance_level, e.auto_stop_on_guardrail, e.winner_variant, e.started_at, e.ended_at,
		        e.created_at, e.updated_at
		 FROM experiments e
		 LEFT JOIN feature_flags f ON f.id = e.flag_id
		 WHERE e.project_id = ?
		 ORDER BY e.created_at DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]store.Experiment, 0)
	for rows.Next() {
		exp, err := scanExperimentRow(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, exp)
	}
	return list, rows.Err()
}

func (s *SQLiteStore) ListRunningGuardrailExperiments(ctx context.Context) ([]store.Experiment, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT e.id, e.project_id, e.environment_id, e.flag_id, COALESCE(f.key, ''), e.name, e.hypothesis,
		        e.status, e.salt, e.hash_attribute, e.namespace_id, e.namespace_start_bps, e.namespace_end_bps,
		        e.traffic_allocation_bps, e.variants_json, e.metrics_json, e.min_sample_size, e.min_days,
		        e.significance_level, e.auto_stop_on_guardrail, e.winner_variant, e.started_at, e.ended_at,
		        e.created_at, e.updated_at
		 FROM experiments e
		 LEFT JOIN feature_flags f ON f.id = e.flag_id
		 WHERE e.status = 'running' AND e.auto_stop_on_guardrail = 1`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]store.Experiment, 0)
	for rows.Next() {
		exp, err := scanExperimentRow(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, exp)
	}
	return list, rows.Err()
}

func (s *SQLiteStore) GetExperiment(ctx context.Context, projectID, expID string) (*store.Experiment, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT e.id, e.project_id, e.environment_id, e.flag_id, COALESCE(f.key, ''), e.name, e.hypothesis,
		        e.status, e.salt, e.hash_attribute, e.namespace_id, e.namespace_start_bps, e.namespace_end_bps,
		        e.traffic_allocation_bps, e.variants_json, e.metrics_json, e.min_sample_size, e.min_days,
		        e.significance_level, e.auto_stop_on_guardrail, e.winner_variant, e.started_at, e.ended_at,
		        e.created_at, e.updated_at
		 FROM experiments e
		 LEFT JOIN feature_flags f ON f.id = e.flag_id
		 WHERE e.project_id = ? AND e.id = ?`,
		projectID, expID,
	)
	exp, err := scanExperimentRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &exp, nil
}

func (s *SQLiteStore) CreateExperiment(ctx context.Context, exp *store.Experiment) error {
	if exp.Status == "" {
		exp.Status = store.ExperimentStatusDraft
	}
	if exp.Salt == "" {
		exp.Salt = randomHex(6)
	}
	if exp.HashAttribute == "" {
		exp.HashAttribute = "distinct_id"
	}
	if exp.SignificanceLevel <= 0 || exp.SignificanceLevel >= 1 {
		exp.SignificanceLevel = 0.05
	}
	if exp.TrafficAllocationBps <= 0 {
		exp.TrafficAllocationBps = 10000
	}
	if exp.NamespaceEndBps <= exp.NamespaceStartBps {
		exp.NamespaceStartBps = 0
		exp.NamespaceEndBps = 10000
	}
	var startMs, endMs int64
	if exp.StartedAt != nil {
		startMs = exp.StartedAt.UTC().UnixMilli()
	}
	if exp.EndedAt != nil {
		endMs = exp.EndedAt.UTC().UnixMilli()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO experiments
		 (id, project_id, environment_id, flag_id, name, hypothesis, status, salt, hash_attribute,
		  namespace_id, namespace_start_bps, namespace_end_bps, traffic_allocation_bps, variants_json, metrics_json,
		  min_sample_size, min_days, significance_level, auto_stop_on_guardrail, winner_variant, started_at, ended_at, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		exp.ID, exp.ProjectID, exp.EnvironmentID, exp.FlagID, exp.Name, exp.Hypothesis, exp.Status, exp.Salt, exp.HashAttribute,
		exp.NamespaceID, exp.NamespaceStartBps, exp.NamespaceEndBps, exp.TrafficAllocationBps,
		marshalJSON(exp.Variants, "[]"), marshalJSON(exp.Metrics, "[]"),
		exp.MinSampleSize, exp.MinDays, exp.SignificanceLevel, boolToInt(exp.AutoStopOnGuardrail), exp.WinnerVariant,
		startMs, endMs, exp.CreatedAt.UTC().UnixMilli(), exp.UpdatedAt.UTC().UnixMilli(),
	)
	return err
}

func (s *SQLiteStore) UpdateExperiment(ctx context.Context, exp *store.Experiment) error {
	var startMs, endMs int64
	if exp.StartedAt != nil {
		startMs = exp.StartedAt.UTC().UnixMilli()
	}
	if exp.EndedAt != nil {
		endMs = exp.EndedAt.UTC().UnixMilli()
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE experiments
		 SET name = ?, hypothesis = ?, status = ?, salt = ?, hash_attribute = ?,
		     namespace_id = ?, namespace_start_bps = ?, namespace_end_bps = ?, traffic_allocation_bps = ?,
		     variants_json = ?, metrics_json = ?, min_sample_size = ?, min_days = ?, significance_level = ?,
		     auto_stop_on_guardrail = ?, winner_variant = ?, started_at = ?, ended_at = ?, updated_at = ?
		 WHERE project_id = ? AND id = ?`,
		exp.Name, exp.Hypothesis, exp.Status, exp.Salt, exp.HashAttribute,
		exp.NamespaceID, exp.NamespaceStartBps, exp.NamespaceEndBps, exp.TrafficAllocationBps,
		marshalJSON(exp.Variants, "[]"), marshalJSON(exp.Metrics, "[]"),
		exp.MinSampleSize, exp.MinDays, exp.SignificanceLevel, boolToInt(exp.AutoStopOnGuardrail), exp.WinnerVariant,
		startMs, endMs, exp.UpdatedAt.UTC().UnixMilli(), exp.ProjectID, exp.ID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) DeleteExperiment(ctx context.Context, projectID, expID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM experiments WHERE project_id = ? AND id = ?`, projectID, expID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	return nil
}

// --- Exposure Attribution & Health Queries (Direct on SQLite — No Warehouse Needed!) ---

type exposureRecord struct {
	unitID      string
	variant     string
	firstTs     int64
	breakdown   string
	allVariants map[string]bool
}

func (s *SQLiteStore) loadExperimentExposures(ctx context.Context, exp *store.Experiment, flagKey, breakdown string) (map[string]*exposureRecord, int64, map[string]map[string]int64, error) {
	cal, err := s.calendar(ctx, exp.ProjectID)
	if err != nil {
		return nil, 0, nil, err
	}
	personMap := s.buildPersonMap(ctx, exp.ProjectID)
	startMs := int64(0)
	if exp.StartedAt != nil {
		startMs = exp.StartedAt.UTC().UnixMilli()
	}
	endMs := time.Now().UTC().UnixMilli()
	if exp.EndedAt != nil && exp.EndedAt.UnixMilli() > 0 {
		endMs = exp.EndedAt.UTC().UnixMilli()
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT distinct_id, properties_json, timestamp, device_type, country, utm_source
		 FROM events
		 WHERE project_id = ? AND event_name = '$feature_flag_called'
		   AND timestamp >= ? AND timestamp <= ?
		   AND json_extract(properties_json, '$.$feature_flag') = ?
		 ORDER BY timestamp ASC`,
		exp.ProjectID, startMs, endMs, flagKey,
	)
	if err != nil {
		return nil, 0, nil, err
	}
	defer rows.Close()

	exposures := map[string]*exposureRecord{}
	byDay := map[string]map[string]int64{}
	seenDayUser := map[string]bool{}

	for rows.Next() {
		var did, propsRaw, device, country, utm string
		var tsMs int64
		if err := rows.Scan(&did, &propsRaw, &tsMs, &device, &country, &utm); err != nil {
			continue
		}
		props := unmarshalMap(propsRaw)
		variantVal := fmt.Sprint(props["$feature_flag_response"])
		if variantVal == "" || variantVal == "<nil>" {
			continue
		}
		switch props["$feature_flag_reason"] {
		case "DISABLED", "PREREQUISITE_FAILED", "OVERRIDE", "NAMESPACE_EXCLUDED", "NOT_IN_ROLLOUT":
			continue // got a variant without taking part in the draw
		}
		unitID := resolvePersonID(personMap, did)
		dayStr := cal.Wall(time.UnixMilli(tsMs)).Format("2006-01-02")
		dayKey := dayStr + "|" + variantVal + "|" + unitID
		if !seenDayUser[dayKey] {
			seenDayUser[dayKey] = true
			if byDay[dayStr] == nil {
				byDay[dayStr] = map[string]int64{}
			}
			byDay[dayStr][variantVal]++
		}

		if rec, exists := exposures[unitID]; exists {
			rec.allVariants[variantVal] = true
			continue
		}

		bd := ""
		switch breakdown {
		case "device_type":
			bd = device
		case "country":
			bd = country
		case "utm_source":
			bd = utm
		default:
			if strings.HasPrefix(breakdown, "prop:") {
				pk := strings.TrimPrefix(breakdown, "prop:")
				if v, ok := props[pk]; ok && v != nil {
					bd = fmt.Sprint(v)
				}
			}
		}
		if bd == "" && breakdown != "" {
			bd = "(none)"
		}

		exposures[unitID] = &exposureRecord{
			unitID:      unitID,
			variant:     variantVal,
			firstTs:     tsMs,
			breakdown:   bd,
			allVariants: map[string]bool{variantVal: true},
		}
	}

	var multiExposed int64
	for _, rec := range exposures {
		if len(rec.allVariants) > 1 {
			multiExposed++
		}
	}
	return exposures, multiExposed, byDay, nil
}

func (s *SQLiteStore) QueryExperimentHealth(ctx context.Context, exp *store.Experiment, flagKey string) (*store.ExperimentHealthData, error) {
	exposures, multi, byDay, err := s.loadExperimentExposures(ctx, exp, flagKey, "")
	if err != nil {
		return nil, err
	}
	counts := map[string]int64{}
	for _, v := range exp.Variants {
		counts[v.Key] = 0
	}
	for _, rec := range exposures {
		counts[rec.variant]++
	}
	return &store.ExperimentHealthData{
		TotalUsers:       int64(len(exposures)),
		MultipleExposed:  multi,
		ExposuresByDay:   byDay,
		CountsByVariant:  counts,
		BreakdownOptions: []string{"device_type", "country", "utm_source"},
	}, nil
}

// QueryExperimentMetricData computes per-variant attribution ONLY for conversions occurring strictly AFTER first exposure.
func (s *SQLiteStore) QueryExperimentMetricData(
	ctx context.Context,
	exp *store.Experiment,
	flagKey string,
	metric *store.Metric,
	breakdown string,
) ([]store.ExperimentRawVariantData, map[string][]store.ExperimentRawVariantData, error) {
	exposures, _, _, err := s.loadExperimentExposures(ctx, exp, flagKey, breakdown)
	if err != nil {
		return nil, nil, err
	}

	personMap := s.buildPersonMap(ctx, exp.ProjectID)
	startMs := int64(0)
	if exp.StartedAt != nil {
		startMs = exp.StartedAt.UTC().UnixMilli()
	}
	endMs := time.Now().UTC().UnixMilli()
	if exp.EndedAt != nil && exp.EndedAt.UnixMilli() > 0 {
		endMs = exp.EndedAt.UTC().UnixMilli()
	}
	windowMs := int64(metric.WindowHours) * 3600 * 1000
	if windowMs <= 0 {
		windowMs = 168 * 3600 * 1000
	}

	// Collect per-unit metric values ONLY strictly after first exposure and within window.
	userMetricVal := map[string]float64{}
	userConverted := map[string]bool{}
	userDenom := map[string]float64{}

	if metric.Type == store.MetricTypeRetention {
		// Any event >= 24h after exposure within window counts as retained.
		eRows, err := s.db.QueryContext(ctx,
			`SELECT distinct_id, timestamp FROM events
			 WHERE project_id = ? AND timestamp >= ? AND timestamp <= ?
			   AND event_name != '$feature_flag_called'`,
			exp.ProjectID, startMs, endMs,
		)
		if err == nil {
			for eRows.Next() {
				var did string
				var tsMs int64
				if err := eRows.Scan(&did, &tsMs); err != nil {
					continue
				}
				uid := resolvePersonID(personMap, did)
				rec, ok := exposures[uid]
				if !ok || len(rec.allVariants) > 1 {
					continue
				}
				delta := tsMs - rec.firstTs
				if delta >= 24*3600*1000 && delta <= windowMs {
					userConverted[uid] = true
					userMetricVal[uid] = 1
				}
			}
			eRows.Close()
		}
	} else if metric.Type == store.MetricTypeFunnel && len(metric.FunnelSteps) >= 2 {
		// Sequential funnel completion strictly after first exposure and within windowMs.
		steps := metric.FunnelSteps
		ph := strings.TrimSuffix(strings.Repeat("?,", len(steps)), ",")
		args := []any{exp.ProjectID, startMs, endMs}
		for _, st := range steps {
			args = append(args, st)
		}
		eRows, err := s.db.QueryContext(ctx,
			`SELECT distinct_id, event_name, timestamp FROM events
			 WHERE project_id = ? AND timestamp >= ? AND timestamp <= ?
			   AND event_name IN (`+ph+`)
			 ORDER BY timestamp ASC`,
			args...,
		)
		if err == nil {
			progress := map[string]int{}
			for eRows.Next() {
				var did, evName string
				var tsMs int64
				if err := eRows.Scan(&did, &evName, &tsMs); err != nil {
					continue
				}
				uid := resolvePersonID(personMap, did)
				rec, ok := exposures[uid]
				if !ok || len(rec.allVariants) > 1 || userConverted[uid] {
					continue
				}
				if tsMs <= rec.firstTs || tsMs > rec.firstTs+windowMs {
					continue
				}
				idx := progress[uid]
				if idx < len(steps) && evName == steps[idx] {
					idx++
					progress[uid] = idx
					if idx == len(steps) {
						userConverted[uid] = true
						userMetricVal[uid] = 1
					}
				}
			}
			eRows.Close()
		}
	} else {
		eRows, err := s.db.QueryContext(ctx,
			`SELECT distinct_id, properties_json, timestamp FROM events
			 WHERE project_id = ? AND event_name = ? AND timestamp >= ? AND timestamp <= ?`,
			exp.ProjectID, metric.EventName, startMs, endMs,
		)
		if err == nil {
			for eRows.Next() {
				var did, propsRaw string
				var tsMs int64
				if err := eRows.Scan(&did, &propsRaw, &tsMs); err != nil {
					continue
				}
				uid := resolvePersonID(personMap, did)
				rec, ok := exposures[uid]
				if !ok || len(rec.allVariants) > 1 {
					continue
				}
				if tsMs <= rec.firstTs || tsMs > rec.firstTs+windowMs {
					continue
				}
				userConverted[uid] = true
				switch metric.Type {
				case store.MetricTypeBinomial, store.MetricTypeFunnel:
					userMetricVal[uid] = 1
				case store.MetricTypeCount:
					userMetricVal[uid] += 1
				case store.MetricTypeRevenue, store.MetricTypeContinuous, store.MetricTypeRatio:
					props := unmarshalMap(propsRaw)
					if metric.PropertyName != "" {
						if fv, err := toFloat(props[metric.PropertyName]); err == nil {
							userMetricVal[uid] += fv
						}
					} else {
						userMetricVal[uid] += 1
					}
				default:
					userMetricVal[uid] = 1
				}
			}
			eRows.Close()
		}
		if metric.Type == store.MetricTypeRatio && metric.DenominatorEvent != "" {
			dRows, err := s.db.QueryContext(ctx,
				`SELECT distinct_id, timestamp FROM events
				 WHERE project_id = ? AND event_name = ? AND timestamp >= ? AND timestamp <= ?`,
				exp.ProjectID, metric.DenominatorEvent, startMs, endMs,
			)
			if err == nil {
				for dRows.Next() {
					var did string
					var tsMs int64
					if err := dRows.Scan(&did, &tsMs); err == nil {
						uid := resolvePersonID(personMap, did)
						rec, ok := exposures[uid]
						if ok && len(rec.allVariants) == 1 && tsMs > rec.firstTs && tsMs <= rec.firstTs+windowMs {
							userDenom[uid] += 1
						}
					}
				}
				dRows.Close()
			}
		}
	}

	aggregate := func(filterBD string) []store.ExperimentRawVariantData {
		m := map[string]*store.ExperimentRawVariantData{}
		order := make([]string, 0, len(exp.Variants))
		for _, v := range exp.Variants {
			m[v.Key] = &store.ExperimentRawVariantData{VariantKey: v.Key}
			order = append(order, v.Key)
		}
		for uid, rec := range exposures {
			if len(rec.allVariants) > 1 {
				continue // exclude cross-variant contaminated users
			}
			if filterBD != "" && rec.breakdown != filterBD {
				continue
			}
			bucket, ok := m[rec.variant]
			if !ok {
				bucket = &store.ExperimentRawVariantData{VariantKey: rec.variant}
				m[rec.variant] = bucket
				order = append(order, rec.variant)
			}
			bucket.Users++
			if userConverted[uid] {
				bucket.Conversions++
			}
			val := userMetricVal[uid]
			den := userDenom[uid]
			bucket.Sum += val
			bucket.SumSquares += val * val
			bucket.DenomSum += den
			bucket.DenomSumSq += den * den
			bucket.CrossSum += val * den
		}
		out := make([]store.ExperimentRawVariantData, 0, len(order))
		for _, k := range order {
			out = append(out, *m[k])
		}
		return out
	}

	overall := aggregate("")
	var byBD map[string][]store.ExperimentRawVariantData
	if breakdown != "" {
		byBD = map[string][]store.ExperimentRawVariantData{}
		seen := map[string]bool{}
		for _, rec := range exposures {
			if rec.breakdown != "" && !seen[rec.breakdown] {
				seen[rec.breakdown] = true
				byBD[rec.breakdown] = aggregate(rec.breakdown)
			}
		}
	}
	return overall, byBD, nil
}

// QueryMetricBaseline estimates baseline conversion rate / mean / stddev over the last N days for the Power Calculator.
func (s *SQLiteStore) QueryMetricBaseline(ctx context.Context, projectID string, metric *store.Metric, days int) (float64, float64, float64, int64, error) {
	if days <= 0 {
		days = 30
	}
	sinceMs := time.Now().UTC().AddDate(0, 0, -days).UnixMilli()
	var totalUsers int64
	_ = s.db.QueryRowContext(ctx,
		`SELECT COUNT(DISTINCT distinct_id) FROM events WHERE project_id = ? AND timestamp >= ? AND event_name != '$feature_flag_called'`,
		projectID, sinceMs,
	).Scan(&totalUsers)
	if totalUsers == 0 {
		return 0, 0, 0, 0, nil
	}

	if metric.Type == store.MetricTypeBinomial || metric.Type == store.MetricTypeFunnel || metric.Type == store.MetricTypeRetention {
		var convUsers int64
		_ = s.db.QueryRowContext(ctx,
			`SELECT COUNT(DISTINCT distinct_id) FROM events WHERE project_id = ? AND event_name = ? AND timestamp >= ?`,
			projectID, metric.EventName, sinceMs,
		).Scan(&convUsers)
		rate := float64(convUsers) / float64(totalUsers)
		return rate, rate, math.Sqrt(rate * (1 - rate)), totalUsers, nil
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT distinct_id, properties_json FROM events WHERE project_id = ? AND event_name = ? AND timestamp >= ?`,
		projectID, metric.EventName, sinceMs,
	)
	if err != nil {
		return 0, 0, 0, totalUsers, err
	}
	defer rows.Close()

	perUser := map[string]float64{}
	for rows.Next() {
		var did, raw string
		if err := rows.Scan(&did, &raw); err == nil {
			if metric.Type == store.MetricTypeCount || metric.PropertyName == "" {
				perUser[did] += 1
			} else {
				p := unmarshalMap(raw)
				if fv, err := strconv.ParseFloat(fmt.Sprint(p[metric.PropertyName]), 64); err == nil {
					perUser[did] += fv
				}
			}
		}
	}
	sum := 0.0
	sumSq := 0.0
	for _, v := range perUser {
		sum += v
		sumSq += v * v
	}
	mean := sum / float64(totalUsers)
	variance := 0.0
	if totalUsers > 1 {
		variance = (sumSq - (sum*sum)/float64(totalUsers)) / float64(totalUsers-1)
		if variance < 0 {
			variance = 0
		}
	}
	return 0, mean, math.Sqrt(variance), totalUsers, nil
}

func scanExperimentRow(r rowScanner) (store.Experiment, error) {
	var e store.Experiment
	var variantsRaw, metricsRaw string
	var autoStopInt int
	var startMs, endMs, createdMs, updatedMs int64
	err := r.Scan(&e.ID, &e.ProjectID, &e.EnvironmentID, &e.FlagID, &e.FlagKey, &e.Name, &e.Hypothesis,
		&e.Status, &e.Salt, &e.HashAttribute, &e.NamespaceID, &e.NamespaceStartBps, &e.NamespaceEndBps,
		&e.TrafficAllocationBps, &variantsRaw, &metricsRaw, &e.MinSampleSize, &e.MinDays,
		&e.SignificanceLevel, &autoStopInt, &e.WinnerVariant, &startMs, &endMs, &createdMs, &updatedMs)
	if err != nil {
		return e, err
	}
	_ = json.Unmarshal([]byte(variantsRaw), &e.Variants)
	_ = json.Unmarshal([]byte(metricsRaw), &e.Metrics)
	e.AutoStopOnGuardrail = autoStopInt != 0
	if startMs > 0 {
		t := time.UnixMilli(startMs).UTC()
		e.StartedAt = &t
	}
	if endMs > 0 {
		t := time.UnixMilli(endMs).UTC()
		e.EndedAt = &t
	}
	e.CreatedAt = time.UnixMilli(createdMs).UTC()
	e.UpdatedAt = time.UnixMilli(updatedMs).UTC()
	return e, nil
}

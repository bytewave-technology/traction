package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

// --- Actions ---

func (s *SQLiteStore) ListActions(ctx context.Context, projectID string) ([]store.Action, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, name, description, steps_json, updated_at, created_at FROM actions WHERE project_id = ? ORDER BY created_at DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]store.Action, 0)
	for rows.Next() {
		var a store.Action
		var stepsRaw string
		var updMs, creMs int64
		if err := rows.Scan(&a.ID, &a.ProjectID, &a.Name, &a.Description, &stepsRaw, &updMs, &creMs); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(stepsRaw), &a.Steps)
		a.UpdatedAt = time.UnixMilli(updMs).UTC()
		a.CreatedAt = time.UnixMilli(creMs).UTC()
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) CreateAction(ctx context.Context, a *store.Action) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO actions (id, project_id, name, description, steps_json, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.ProjectID, a.Name, a.Description, marshalJSON(a.Steps, "[]"), a.UpdatedAt.UTC().UnixMilli(), a.CreatedAt.UTC().UnixMilli(),
	)
	return err
}

func (s *SQLiteStore) UpdateAction(ctx context.Context, a *store.Action) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE actions SET name = ?, description = ?, steps_json = ?, updated_at = ? WHERE project_id = ? AND id = ?`,
		a.Name, a.Description, marshalJSON(a.Steps, "[]"), a.UpdatedAt.UTC().UnixMilli(), a.ProjectID, a.ID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) DeleteAction(ctx context.Context, projectID, actionID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM actions WHERE project_id = ? AND id = ?`, projectID, actionID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	return nil
}

// --- Event Dictionary / Metadata ---

func (s *SQLiteStore) ListEventMeta(ctx context.Context, projectID string) ([]store.EventMeta, error) {
	sinceMs := time.Now().UTC().AddDate(0, 0, -30).UnixMilli()
	stats := map[string]struct {
		cnt  int64
		last int64
	}{}
	sRows, err := s.db.QueryContext(ctx,
		`SELECT event_name, COUNT(*), MAX(timestamp) FROM events WHERE project_id = ? AND timestamp >= ? GROUP BY event_name`,
		projectID, sinceMs,
	)
	if err == nil {
		for sRows.Next() {
			var name string
			var cnt, last int64
			if err := sRows.Scan(&name, &cnt, &last); err == nil {
				stats[name] = struct {
					cnt  int64
					last int64
				}{cnt, last}
			}
		}
		sRows.Close()
	}

	metaMap := map[string]store.EventMeta{}
	mRows, err := s.db.QueryContext(ctx,
		`SELECT project_id, event_name, description, tags_json, verified, hidden FROM event_metadata WHERE project_id = ?`,
		projectID,
	)
	if err == nil {
		for mRows.Next() {
			var m store.EventMeta
			var tagsRaw string
			var verInt, hidInt int
			if err := mRows.Scan(&m.ProjectID, &m.EventName, &m.Description, &tagsRaw, &verInt, &hidInt); err == nil {
				_ = json.Unmarshal([]byte(tagsRaw), &m.Tags)
				if m.Tags == nil {
					m.Tags = []string{}
				}
				m.Verified = verInt != 0
				m.Hidden = hidInt != 0
				metaMap[m.EventName] = m
			}
		}
		mRows.Close()
	}

	seen := map[string]bool{}
	out := make([]store.EventMeta, 0)
	for name, st := range stats {
		seen[name] = true
		m := metaMap[name]
		m.ProjectID = projectID
		m.EventName = name
		if m.Tags == nil {
			m.Tags = []string{}
		}
		m.Volume30d = st.cnt
		m.LastSeenAt = time.UnixMilli(st.last).UTC()
		out = append(out, m)
	}
	for name, m := range metaMap {
		if !seen[name] {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Volume30d > out[j].Volume30d
	})
	return out, nil
}

func (s *SQLiteStore) UpsertEventMeta(ctx context.Context, m *store.EventMeta) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO event_metadata (project_id, event_name, description, tags_json, verified, hidden)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(project_id, event_name) DO UPDATE SET
		   description = excluded.description,
		   tags_json = excluded.tags_json,
		   verified = excluded.verified,
		   hidden = excluded.hidden`,
		m.ProjectID, m.EventName, m.Description, marshalJSON(m.Tags, "[]"), boolToInt(m.Verified), boolToInt(m.Hidden),
	)
	return err
}

// --- Dashboards & Saved Insights ---

func (s *SQLiteStore) ListDashboards(ctx context.Context, projectID string) ([]store.Dashboard, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, name, description, pinned, created_at, updated_at
		 FROM dashboards WHERE project_id = ? ORDER BY pinned DESC, created_at DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]store.Dashboard, 0)
	for rows.Next() {
		var d store.Dashboard
		var pinInt int
		var creMs, updMs int64
		if err := rows.Scan(&d.ID, &d.ProjectID, &d.Name, &d.Description, &pinInt, &creMs, &updMs); err != nil {
			return nil, err
		}
		d.Pinned = pinInt != 0
		d.CreatedAt = time.UnixMilli(creMs).UTC()
		d.UpdatedAt = time.UnixMilli(updMs).UTC()
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) GetDashboard(ctx context.Context, projectID, dashID string) (*store.Dashboard, error) {
	var d store.Dashboard
	var pinInt int
	var creMs, updMs int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, project_id, name, description, pinned, created_at, updated_at
		 FROM dashboards WHERE project_id = ? AND id = ?`,
		projectID, dashID,
	).Scan(&d.ID, &d.ProjectID, &d.Name, &d.Description, &pinInt, &creMs, &updMs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	d.Pinned = pinInt != 0
	d.CreatedAt = time.UnixMilli(creMs).UTC()
	d.UpdatedAt = time.UnixMilli(updMs).UTC()
	d.Insights, _ = s.ListInsights(ctx, projectID, dashID)
	return &d, nil
}

func (s *SQLiteStore) CreateDashboard(ctx context.Context, d *store.Dashboard) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO dashboards (id, project_id, name, description, pinned, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		d.ID, d.ProjectID, d.Name, d.Description, boolToInt(d.Pinned), d.CreatedAt.UTC().UnixMilli(), d.UpdatedAt.UTC().UnixMilli(),
	)
	return err
}

func (s *SQLiteStore) UpdateDashboard(ctx context.Context, d *store.Dashboard) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE dashboards SET name = ?, description = ?, pinned = ?, updated_at = ? WHERE project_id = ? AND id = ?`,
		d.Name, d.Description, boolToInt(d.Pinned), d.UpdatedAt.UTC().UnixMilli(), d.ProjectID, d.ID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) DeleteDashboard(ctx context.Context, projectID, dashID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM dashboards WHERE project_id = ? AND id = ?`, projectID, dashID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) ListInsights(ctx context.Context, projectID, dashID string) ([]store.Insight, error) {
	query := `SELECT id, project_id, dashboard_id, name, description, kind, query_config_json, col_span, sort_order, created_at, updated_at
	          FROM insights WHERE project_id = ?`
	args := []any{projectID}
	if dashID != "" {
		query += ` AND dashboard_id = ?`
		args = append(args, dashID)
	}
	query += ` ORDER BY sort_order ASC, created_at DESC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]store.Insight, 0)
	for rows.Next() {
		var ins store.Insight
		var cfgRaw string
		var creMs, updMs int64
		if err := rows.Scan(&ins.ID, &ins.ProjectID, &ins.DashboardID, &ins.Name, &ins.Description, &ins.Kind, &cfgRaw, &ins.ColSpan, &ins.SortOrder, &creMs, &updMs); err != nil {
			return nil, err
		}
		ins.QueryConfig = unmarshalMap(cfgRaw)
		ins.CreatedAt = time.UnixMilli(creMs).UTC()
		ins.UpdatedAt = time.UnixMilli(updMs).UTC()
		out = append(out, ins)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) CreateInsight(ctx context.Context, ins *store.Insight) error {
	if ins.ColSpan != 2 {
		ins.ColSpan = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO insights (id, project_id, dashboard_id, name, description, kind, query_config_json, col_span, sort_order, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ins.ID, ins.ProjectID, ins.DashboardID, ins.Name, ins.Description, ins.Kind,
		marshalMap(ins.QueryConfig), ins.ColSpan, ins.SortOrder, ins.CreatedAt.UTC().UnixMilli(), ins.UpdatedAt.UTC().UnixMilli(),
	)
	return err
}

func (s *SQLiteStore) UpdateInsight(ctx context.Context, ins *store.Insight) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE insights SET dashboard_id = ?, name = ?, description = ?, kind = ?, query_config_json = ?, col_span = ?, sort_order = ?, updated_at = ?
		 WHERE project_id = ? AND id = ?`,
		ins.DashboardID, ins.Name, ins.Description, ins.Kind, marshalMap(ins.QueryConfig), ins.ColSpan, ins.SortOrder, ins.UpdatedAt.UTC().UnixMilli(), ins.ProjectID, ins.ID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) DeleteInsight(ctx context.Context, projectID, insightID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM insights WHERE project_id = ? AND id = ?`, projectID, insightID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	return nil
}

// --- Funnels v2 (Person-unified, conversion window, order mode, breakdowns, drop-off sessions) ---

func (s *SQLiteStore) QueryFunnelV2(ctx context.Context, q store.FunnelQueryV2) (*store.FunnelBreakdownReport, error) {
	if len(q.Steps) == 0 {
		return &store.FunnelBreakdownReport{Overall: &store.FunnelReport{Steps: []store.FunnelStepResult{}}}, nil
	}
	personMap := s.buildPersonMap(ctx, q.ProjectID)
	var cohortMembers map[string]bool
	if q.CohortID != "" {
		if coh, err := s.GetCohort(ctx, q.ProjectID, q.CohortID); err == nil {
			cohortMembers, _ = s.EvaluateCohortMembers(ctx, q.ProjectID, coh.Definition)
		}
	}

	placeholders := make([]string, len(q.Steps))
	args := []any{q.ProjectID, q.Start.UTC().UnixMilli(), q.End.UTC().UnixMilli()}
	for i, st := range q.Steps {
		placeholders[i] = "?"
		args = append(args, st)
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT distinct_id, session_id, event_name, timestamp, device_type, country, utm_source, properties_json
		 FROM events
		 WHERE project_id = ? AND timestamp >= ? AND timestamp <= ?
		   AND event_name IN (`+strings.Join(placeholders, ",")+`)
		 ORDER BY timestamp ASC`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type evRow struct {
		name      string
		ts        int64
		sessionID string
		bd        string
	}
	byPerson := map[string][]evRow{}
	personBD := map[string]string{}

	// If breakdown is flag:<key>, resolve each person's variant from $feature_flag_called.
	flagVariants := map[string]string{}
	if strings.HasPrefix(q.Breakdown, "flag:") {
		fk := strings.TrimPrefix(q.Breakdown, "flag:")
		fRows, err := s.db.QueryContext(ctx,
			`SELECT distinct_id, json_extract(properties_json, '$.$feature_flag_response')
			 FROM events WHERE project_id = ? AND event_name = '$feature_flag_called' AND timestamp >= ? AND timestamp <= ?
			   AND json_extract(properties_json, '$.$feature_flag') = ?`,
			q.ProjectID, q.Start.UTC().UnixMilli(), q.End.UTC().UnixMilli(), fk,
		)
		if err == nil {
			for fRows.Next() {
				var did string
				var resp sql.NullString
				if err := fRows.Scan(&did, &resp); err == nil && resp.Valid {
					flagVariants[resolvePersonID(personMap, did)] = resp.String
				}
			}
			fRows.Close()
		}
	}

	for rows.Next() {
		var did, sid, name, device, country, utm, propsRaw string
		var ts int64
		if err := rows.Scan(&did, &sid, &name, &ts, &device, &country, &utm, &propsRaw); err != nil {
			return nil, err
		}
		pid := resolvePersonID(personMap, did)
		if cohortMembers != nil && !cohortMembers[pid] && !cohortMembers[did] {
			continue
		}
		if len(q.Filters) > 0 {
			props := unmarshalMap(propsRaw)
			props["device_type"] = device
			props["country"] = country
			props["utm_source"] = utm
			if !matchFilters(props, q.Filters) {
				continue
			}
		}
		bd := ""
		switch {
		case q.Breakdown == "device_type":
			bd = device
		case q.Breakdown == "country":
			bd = country
		case q.Breakdown == "utm_source":
			bd = utm
		case strings.HasPrefix(q.Breakdown, "prop:"):
			pk := strings.TrimPrefix(q.Breakdown, "prop:")
			p := unmarshalMap(propsRaw)
			if v, ok := p[pk]; ok && v != nil {
				bd = fmt.Sprint(v)
			}
		case strings.HasPrefix(q.Breakdown, "flag:"):
			bd = flagVariants[pid]
		}
		if bd != "" {
			if _, exists := personBD[pid]; !exists {
				personBD[pid] = bd
			}
		}
		byPerson[pid] = append(byPerson[pid], evRow{name: name, ts: ts, sessionID: sid, bd: bd})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	windowMs := q.WindowSeconds * 1000
	compute := func(subset map[string][]evRow) (*store.FunnelReport, map[int][]string) {
		counts := make([]int64, len(q.Steps))
		durations := make([][]float64, len(q.Steps))
		dropOffs := map[int][]string{}

		for _, evs := range subset {
			if q.OrderMode == "any" {
				var firstTs int64
				found := make([]bool, len(q.Steps))
				for _, ev := range evs {
					for i, st := range q.Steps {
						if ev.name == st && !found[i] {
							if firstTs == 0 {
								firstTs = ev.ts
							} else if windowMs > 0 && ev.ts-firstTs > windowMs {
								continue
							}
							found[i] = true
						}
					}
				}
				if !found[0] {
					continue
				}
				counts[0]++
				for i := 1; i < len(q.Steps); i++ {
					if found[i] {
						counts[i]++
					} else {
						break
					}
				}
				continue
			}

			stepIdx := 0
			var firstTs, prevTs int64
			lastSess := ""
			for _, ev := range evs {
				if stepIdx >= len(q.Steps) {
					break
				}
				if ev.name == q.Steps[stepIdx] {
					if stepIdx == 0 {
						firstTs = ev.ts
					} else if windowMs > 0 && ev.ts-firstTs > windowMs {
						continue
					}
					counts[stepIdx]++
					if stepIdx > 0 {
						durations[stepIdx] = append(durations[stepIdx], float64(ev.ts-prevTs)/1000.0)
					}
					prevTs = ev.ts
					lastSess = ev.sessionID
					stepIdx++
				}
			}
			if stepIdx > 0 && stepIdx < len(q.Steps) && lastSess != "" && len(dropOffs[stepIdx]) < 20 {
				dropOffs[stepIdx] = append(dropOffs[stepIdx], lastSess)
			}
		}

		res := make([]store.FunnelStepResult, len(q.Steps))
		base := counts[0]
		for i, st := range q.Steps {
			var conv, stepConv, drop float64
			if base > 0 {
				conv = round1((float64(counts[i]) / float64(base)) * 100.0)
			}
			if i == 0 {
				if counts[0] > 0 {
					stepConv = 100
				}
			} else if counts[i-1] > 0 {
				stepConv = round1((float64(counts[i]) / float64(counts[i-1])) * 100.0)
				drop = round1(100 - stepConv)
			}
			res[i] = store.FunnelStepResult{
				StepIndex:         i,
				EventName:         st,
				UsersCount:        counts[i],
				ConversionRate:    conv,
				StepConversion:    stepConv,
				DropOffRate:       drop,
				MedianTimeSeconds: round1(median(durations[i])),
			}
		}
		overall := 0.0
		if base > 0 {
			overall = round1((float64(counts[len(q.Steps)-1]) / float64(base)) * 100.0)
		}
		return &store.FunnelReport{Steps: res, OverallConversion: overall}, dropOffs
	}

	overall, drops := compute(byPerson)
	report := &store.FunnelBreakdownReport{
		Overall:    overall,
		DropOffIDs: drops,
	}
	if q.Breakdown != "" {
		report.Breakdowns = map[string]*store.FunnelReport{}
		groups := map[string]map[string][]evRow{}
		for pid, evs := range byPerson {
			bd := personBD[pid]
			if bd == "" {
				bd = "(none)"
			}
			if groups[bd] == nil {
				groups[bd] = map[string][]evRow{}
			}
			groups[bd][pid] = evs
		}
		for bd, sub := range groups {
			rep, _ := compute(sub)
			report.Breakdowns[bd] = rep
		}
	}
	return report, nil
}

// --- Retention v2 (day / week / month + custom start/return events) ---

func (s *SQLiteStore) QueryRetentionV2(ctx context.Context, q store.RetentionQueryV2) (*store.RetentionReport, error) {
	gran := strings.ToLower(q.Granularity)
	if gran != "day" && gran != "month" {
		gran = "week"
	}
	periods := q.Periods
	if periods <= 0 || periods > 14 {
		periods = 8
	}

	personMap := s.buildPersonMap(ctx, q.ProjectID)
	var cohortMembers map[string]bool
	if q.CohortID != "" {
		if coh, err := s.GetCohort(ctx, q.ProjectID, q.CohortID); err == nil {
			cohortMembers, _ = s.EvaluateCohortMembers(ctx, q.ProjectID, coh.Definition)
		}
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT distinct_id, event_name, timestamp, device_type, country, utm_source, properties_json
		 FROM events
		 WHERE project_id = ? AND timestamp >= ? AND timestamp <= ?
		 ORDER BY timestamp ASC`,
		q.ProjectID, q.Start.UTC().UnixMilli(), q.End.UTC().UnixMilli(),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	bucketOf := func(t time.Time) time.Time {
		t = t.UTC()
		switch gran {
		case "day":
			return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
		case "month":
			return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
		default:
			return startOfISOWeek(t)
		}
	}
	advance := func(base time.Time, offset int) time.Time {
		switch gran {
		case "day":
			return base.AddDate(0, 0, offset)
		case "month":
			return base.AddDate(0, offset, 0)
		default:
			return base.AddDate(0, 0, offset*7)
		}
	}

	firstBucket := map[string]time.Time{}
	activeBuckets := map[string]map[time.Time]bool{}

	for rows.Next() {
		var did, name, device, country, utm, propsRaw string
		var tsMs int64
		if err := rows.Scan(&did, &name, &tsMs, &device, &country, &utm, &propsRaw); err != nil {
			return nil, err
		}
		pid := resolvePersonID(personMap, did)
		if cohortMembers != nil && !cohortMembers[pid] && !cohortMembers[did] {
			continue
		}
		if len(q.Filters) > 0 {
			props := unmarshalMap(propsRaw)
			props["device_type"] = device
			props["country"] = country
			props["utm_source"] = utm
			if !matchFilters(props, q.Filters) {
				continue
			}
		}
		b := bucketOf(time.UnixMilli(tsMs))
		if q.StartEvent == "" || name == q.StartEvent {
			if _, exists := firstBucket[pid]; !exists {
				firstBucket[pid] = b
			}
		}
		if q.ReturnEvent == "" || name == q.ReturnEvent {
			if activeBuckets[pid] == nil {
				activeBuckets[pid] = map[time.Time]bool{}
			}
			activeBuckets[pid][b] = true
		}
	}

	cohortUsers := map[time.Time][]string{}
	for pid, b := range firstBucket {
		cohortUsers[b] = append(cohortUsers[b], pid)
	}
	sorted := make([]time.Time, 0, len(cohortUsers))
	for b := range cohortUsers {
		sorted = append(sorted, b)
	}
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Before(sorted[j]) })
	if len(sorted) > periods {
		sorted = sorted[len(sorted)-periods:]
	}

	nowBucket := bucketOf(q.End)
	cohorts := make([]store.RetentionCohort, 0, len(sorted))
	for _, cb := range sorted {
		users := cohortUsers[cb]
		size := int64(len(users))
		counts := make([]int64, 0, periods+1)
		pcts := make([]float64, 0, periods+1)
		for offset := 0; offset <= periods; offset++ {
			target := advance(cb, offset)
			if target.After(nowBucket) {
				break
			}
			var retained int64
			for _, pid := range users {
				if offset == 0 || activeBuckets[pid][target] {
					retained++
				}
			}
			counts = append(counts, retained)
			pct := 0.0
			if size > 0 {
				pct = round1((float64(retained) / float64(size)) * 100.0)
			}
			pcts = append(pcts, pct)
		}
		cohorts = append(cohorts, store.RetentionCohort{
			CohortWeek: cb.Format("2006-01-02"),
			CohortSize: size,
			Counts:     counts,
			Retention:  pcts,
		})
	}
	return &store.RetentionReport{Weeks: periods, Cohorts: cohorts}, nil
}

// --- Trends ---

func (s *SQLiteStore) QueryTrends(ctx context.Context, q store.TrendsQuery) (*store.TrendsReport, error) {
	if len(q.Series) == 0 {
		q.Series = []string{"$pageview"}
	}
	interval := strings.ToLower(q.Interval)
	if interval != "hour" && interval != "week" {
		interval = "day"
	}
	agg := strings.ToLower(q.Aggregation)
	if agg != "unique_users" && agg != "sum" && agg != "avg" {
		agg = "total"
	}
	personMap := s.buildPersonMap(ctx, q.ProjectID)

	bucketFn := func(t time.Time) string {
		t = t.UTC()
		switch interval {
		case "hour":
			return t.Format("01-02 15:00")
		case "week":
			return startOfISOWeek(t).Format("2006-01-02")
		default:
			return t.Format("2006-01-02")
		}
	}

	// Build complete sorted bucket axis.
	bucketSet := map[string]bool{}
	buckets := make([]string, 0)
	cur := q.Start.UTC()
	end := q.End.UTC()
	for !cur.After(end) && len(buckets) < 200 {
		lbl := bucketFn(cur)
		if !bucketSet[lbl] {
			bucketSet[lbl] = true
			buckets = append(buckets, lbl)
		}
		switch interval {
		case "hour":
			cur = cur.Add(time.Hour)
		case "week":
			cur = cur.AddDate(0, 0, 7)
		default:
			cur = cur.AddDate(0, 0, 1)
		}
	}

	placeholders := make([]string, len(q.Series))
	args := []any{q.ProjectID, q.Start.UTC().UnixMilli(), q.End.UTC().UnixMilli()}
	for i, sName := range q.Series {
		placeholders[i] = "?"
		args = append(args, sName)
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT event_name, distinct_id, timestamp, device_type, country, utm_source, properties_json
		 FROM events
		 WHERE project_id = ? AND timestamp >= ? AND timestamp <= ?
		   AND event_name IN (`+strings.Join(placeholders, ",")+`)`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type acc struct {
		sum   float64
		count int64
		users map[string]bool
	}
	seriesData := map[string]map[string]*acc{}
	seriesNames := map[string]bool{}

	for rows.Next() {
		var name, did, device, country, utm, propsRaw string
		var tsMs int64
		if err := rows.Scan(&name, &did, &tsMs, &device, &country, &utm, &propsRaw); err != nil {
			continue
		}
		props := unmarshalMap(propsRaw)
		if len(q.Filters) > 0 {
			props["device_type"] = device
			props["country"] = country
			props["utm_source"] = utm
			if !matchFilters(props, q.Filters) {
				continue
			}
		}
		sKey := name
		if q.Breakdown != "" {
			bd := "(none)"
			switch q.Breakdown {
			case "device_type":
				if device != "" {
					bd = device
				}
			case "country":
				if country != "" {
					bd = country
				}
			case "utm_source":
				if utm != "" {
					bd = utm
				}
			default:
				pk := strings.TrimPrefix(q.Breakdown, "prop:")
				if v, ok := props[pk]; ok && v != nil && fmt.Sprint(v) != "" {
					bd = fmt.Sprint(v)
				}
			}
			sKey = name + " (" + bd + ")"
		}
		seriesNames[sKey] = true
		b := bucketFn(time.UnixMilli(tsMs))
		if seriesData[sKey] == nil {
			seriesData[sKey] = map[string]*acc{}
		}
		a := seriesData[sKey][b]
		if a == nil {
			a = &acc{users: map[string]bool{}}
			seriesData[sKey][b] = a
		}
		a.count++
		a.users[resolvePersonID(personMap, did)] = true
		if q.Property != "" && (agg == "sum" || agg == "avg") {
			if fv, err := toFloat(props[q.Property]); err == nil {
				a.sum += fv
			}
		} else {
			a.sum += 1
		}
	}

	sortedNames := make([]string, 0, len(seriesNames))
	for k := range seriesNames {
		sortedNames = append(sortedNames, k)
	}
	sort.Strings(sortedNames)
	if len(sortedNames) == 0 {
		sortedNames = q.Series
	}

	resSeries := make([]store.TrendSeriesResult, 0, len(sortedNames))
	for _, sName := range sortedNames {
		pts := map[string]float64{}
		total := 0.0
		for _, b := range buckets {
			a := seriesData[sName][b]
			v := 0.0
			if a != nil {
				switch agg {
				case "unique_users":
					v = float64(len(a.users))
				case "sum":
					v = math.Round(a.sum*100) / 100
				case "avg":
					if a.count > 0 {
						v = math.Round((a.sum/float64(a.count))*100) / 100
					}
				default:
					v = float64(a.count)
				}
			}
			pts[b] = v
			total += v
		}
		resSeries = append(resSeries, store.TrendSeriesResult{Name: sName, Points: pts, Total: math.Round(total*100) / 100})
	}
	return &store.TrendsReport{Buckets: buckets, Series: resSeries}, nil
}

// --- Paths (Navigation / Event Flow) ---

func (s *SQLiteStore) QueryPaths(ctx context.Context, projectID, mode string, start, end time.Time, maxSteps int) (*store.PathsReport, error) {
	if mode != "events" {
		mode = "pages"
	}
	if maxSteps <= 1 || maxSteps > 6 {
		maxSteps = 4
	}
	query := `SELECT session_id, distinct_id, pathname, event_name, timestamp
	          FROM events WHERE project_id = ? AND timestamp >= ? AND timestamp <= ?`
	if mode == "pages" {
		query += ` AND event_name = '$pageview'`
	} else {
		query += ` AND event_name != '$feature_flag_called'`
	}
	query += ` ORDER BY session_id ASC, timestamp ASC`

	rows, err := s.db.QueryContext(ctx, query, projectID, start.UTC().UnixMilli(), end.UTC().UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	sessions := map[string][]string{}
	for rows.Next() {
		var sid, did, path, evName string
		var ts int64
		if err := rows.Scan(&sid, &did, &path, &evName, &ts); err != nil {
			continue
		}
		key := sid
		if key == "" {
			key = did
		}
		val := path
		if mode == "events" {
			val = evName
		}
		if val == "" {
			continue
		}
		list := sessions[key]
		// Collapse consecutive duplicates for cleaner paths.
		if len(list) == 0 || list[len(list)-1] != val {
			if len(list) <= maxSteps {
				sessions[key] = append(list, val)
			}
		}
	}

	type edgeKey struct {
		step int
		src  string
		dst  string
	}
	counts := map[edgeKey]int64{}
	nodeSet := map[string]bool{}
	for _, seq := range sessions {
		for i := 0; i < len(seq)-1 && i < maxSteps; i++ {
			ek := edgeKey{step: i + 1, src: seq[i], dst: seq[i+1]}
			counts[ek]++
			nodeSet[seq[i]] = true
			nodeSet[seq[i+1]] = true
		}
	}

	links := make([]store.PathLink, 0, len(counts))
	for ek, cnt := range counts {
		links = append(links, store.PathLink{Step: ek.step, Source: ek.src, Target: ek.dst, Count: cnt})
	}
	sort.Slice(links, func(i, j int) bool { return links[i].Count > links[j].Count })
	if len(links) > 40 {
		links = links[:40]
	}
	nodes := make([]string, 0, len(nodeSet))
	for n := range nodeSet {
		nodes = append(nodes, n)
	}
	sort.Strings(nodes)
	return &store.PathsReport{Mode: mode, Links: links, Nodes: nodes}, nil
}

// --- Stickiness (Active days histogram per user) ---

func (s *SQLiteStore) QueryStickiness(ctx context.Context, projectID, eventName string, start, end time.Time) (*store.StickinessReport, error) {
	personMap := s.buildPersonMap(ctx, projectID)
	query := `SELECT distinct_id, timestamp FROM events WHERE project_id = ? AND timestamp >= ? AND timestamp <= ?`
	args := []any{projectID, start.UTC().UnixMilli(), end.UTC().UnixMilli()}
	if eventName != "" {
		query += ` AND event_name = ?`
		args = append(args, eventName)
	} else {
		query += ` AND event_name != '$feature_flag_called'`
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	userDays := map[string]map[string]bool{}
	for rows.Next() {
		var did string
		var ts int64
		if err := rows.Scan(&did, &ts); err != nil {
			continue
		}
		pid := resolvePersonID(personMap, did)
		if userDays[pid] == nil {
			userDays[pid] = map[string]bool{}
		}
		userDays[pid][time.UnixMilli(ts).UTC().Format("2006-01-02")] = true
	}

	hist := map[int]int64{}
	maxDays := int(math.Ceil(end.Sub(start).Hours() / 24.0))
	if maxDays < 1 {
		maxDays = 1
	}
	if maxDays > 31 {
		maxDays = 31
	}
	for _, days := range userDays {
		d := len(days)
		if d > maxDays {
			d = maxDays
		}
		hist[d]++
	}
	total := int64(len(userDays))
	buckets := make([]store.StickinessBucket, 0, maxDays)
	for d := 1; d <= maxDays; d++ {
		u := hist[d]
		pct := 0.0
		if total > 0 {
			pct = round1((float64(u) / float64(total)) * 100.0)
		}
		buckets = append(buckets, store.StickinessBucket{Days: d, Users: u, Pct: pct})
	}
	return &store.StickinessReport{
		EventName:  eventName,
		TotalUsers: total,
		MaxDays:    maxDays,
		Buckets:    buckets,
	}, nil
}

// --- Read-Only SQL Explorer (HogQL-lite on SQLite) ---

var (
	sqlForbiddenRe = regexp.MustCompile(`(?i)\b(INSERT|UPDATE|DELETE|REPLACE|DROP|ALTER|CREATE|ATTACH|DETACH|PRAGMA|VACUUM|REINDEX|LOAD_EXTENSION|GRANT|REVOKE)\b`)
	sqlSysTablesRe = regexp.MustCompile(`(?i)\b(users|sessions|organizations|organization_members|projects|environments|webhooks|managed_proxies|schema_migrations|source_maps|main\.)\b`)
)

func (s *SQLiteStore) ExecuteReadOnlySQL(ctx context.Context, projectID, query string, maxRows int) (*store.SQLQueryResult, error) {
	started := time.Now()
	q := strings.TrimSpace(query)
	q = strings.TrimRight(q, "; \t\r\n")
	if q == "" {
		return nil, fmt.Errorf("query is empty")
	}
	if strings.Contains(q, ";") {
		return nil, fmt.Errorf("only a single SELECT statement is allowed")
	}
	upper := strings.ToUpper(q)
	if !strings.HasPrefix(upper, "SELECT") && !strings.HasPrefix(upper, "WITH") {
		return nil, fmt.Errorf("only read-only SELECT queries are allowed")
	}
	if sqlForbiddenRe.MatchString(q) {
		return nil, fmt.Errorf("query contains disallowed SQL keyword")
	}
	if sqlSysTablesRe.MatchString(q) {
		return nil, fmt.Errorf("query references restricted system table")
	}
	if maxRows <= 0 || maxRows > 1000 {
		maxRows = 500
	}

	// Scope every user-queryable table to the current project_id using CTE shadowing.
	safePID := strings.ReplaceAll(projectID, "'", "''")
	scopedCTE := fmt.Sprintf(
		`events AS (SELECT id, event_name, distinct_id, session_id, url, pathname, referrer, utm_source, utm_medium, utm_campaign, device_type, browser, os, country, properties_json, timestamp FROM main.events WHERE project_id = '%s'),
		 persons AS (SELECT id, properties_json, first_seen_at, last_seen_at FROM main.persons WHERE project_id = '%s'),
		 groups AS (SELECT group_type, group_key, properties_json, updated_at FROM main.groups WHERE project_id = '%s'),
		 replays AS (SELECT id, session_id, distinct_id, started_at, ended_at, duration_ms, events_count, has_errors FROM main.replays WHERE project_id = '%s'),
		 error_issues AS (SELECT id, fingerprint, type, title, culprit, status, release, first_seen_at, last_seen_at, occurrences FROM main.error_issues WHERE project_id = '%s'),
		 error_events AS (SELECT id, issue_id, message, distinct_id, session_id, url, browser, os, release, active_flags_json, timestamp FROM main.error_events WHERE project_id = '%s')`,
		safePID, safePID, safePID, safePID, safePID, safePID,
	)

	var finalSQL string
	if strings.HasPrefix(upper, "WITH") {
		rest := strings.TrimSpace(q[4:])
		finalSQL = "WITH " + scopedCTE + ", " + rest
	} else {
		finalSQL = "WITH " + scopedCTE + " " + q
	}

	qCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	db := s.roDB
	if db == nil {
		db = s.db
	}
	rows, err := db.QueryContext(qCtx, finalSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	outRows := make([][]any, 0)
	truncated := false
	for rows.Next() {
		if len(outRows) >= maxRows {
			truncated = true
			break
		}
		raw := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		converted := make([]any, len(cols))
		for i, v := range raw {
			if b, ok := v.([]byte); ok {
				converted[i] = string(b)
			} else {
				converted[i] = v
			}
		}
		outRows = append(outRows, converted)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return &store.SQLQueryResult{
		Columns:    cols,
		Rows:       outRows,
		RowCount:   len(outRows),
		Truncated:  truncated,
		DurationMs: time.Since(started).Milliseconds(),
	}, nil
}

func matchFilters(props map[string]any, filters []store.PropertyFilter) bool {
	for _, f := range filters {
		if !matchSimpleCondition(props, f.Property, f.Operator, f.Value) {
			return false
		}
	}
	return true
}

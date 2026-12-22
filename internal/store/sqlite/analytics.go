package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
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
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `DELETE FROM dashboards WHERE project_id = ? AND id = ?`, projectID, dashID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM insights WHERE project_id = ? AND dashboard_id = ?`, projectID, dashID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) GetInsight(ctx context.Context, projectID, insightID string) (*store.Insight, error) {
	var ins store.Insight
	var cfgRaw string
	var creMs, updMs int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, project_id, dashboard_id, name, description, kind, query_config_json, col_span, sort_order, created_at, updated_at
		 FROM insights WHERE project_id = ? AND id = ?`,
		projectID, insightID,
	).Scan(&ins.ID, &ins.ProjectID, &ins.DashboardID, &ins.Name, &ins.Description, &ins.Kind, &cfgRaw, &ins.ColSpan, &ins.SortOrder, &creMs, &updMs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	ins.QueryConfig = unmarshalMap(cfgRaw)
	ins.CreatedAt = time.UnixMilli(creMs).UTC()
	ins.UpdatedAt = time.UnixMilli(updMs).UTC()
	return &ins, nil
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

// --- Funnels (Person-unified, conversion window, order mode, breakdowns, drop-off sessions) ---

// actorQuery starts an events query with its filters, and gives the
// expression of who an event counts for: the person, or the event's group of
// groupType. The expression is "" when no event has had a group of that type.
func (s *SQLiteStore) actorQuery(ctx context.Context, projectID, groupType string, filters []store.PropertyFilter,
	cohortID string, filterTestAccounts bool) (*eventQuery, string, error) {

	eq, err := s.newEventQuery(ctx, projectID)
	if err != nil {
		return nil, "", err
	}
	if err := eq.addFilters(filters); err != nil {
		return nil, "", err
	}
	if cohortID != "" {
		if err := eq.addFilter(store.PropertyFilter{Source: "cohort", Operator: "in", Value: cohortID}); err != nil {
			return nil, "", err
		}
	}
	if filterTestAccounts {
		testFilters, _, err := s.querySettings(ctx, projectID, true)
		if err != nil {
			return nil, "", err
		}
		if err := eq.addFilters(testFilters); err != nil {
			return nil, "", err
		}
	}
	if strings.TrimSpace(groupType) == "" {
		return eq, eq.personID(), nil
	}
	col := eq.groupColumn(groupType)
	if col == "" {
		return eq, "", nil
	}
	eq.where = append(eq.where, sqlExpr{sql: col + " <> ''"})
	return eq, col, nil
}

func emptyFunnel(steps []string) *store.FunnelReport {
	res := make([]store.FunnelStepResult, len(steps))
	for i, st := range steps {
		res[i] = store.FunnelStepResult{StepIndex: i, EventName: st}
	}
	return &store.FunnelReport{Steps: res}
}

func (s *SQLiteStore) recordedSessions(ctx context.Context, projectID string, start, end time.Time) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT session_id FROM replays WHERE project_id = ? AND ended_at >= ? AND started_at <= ?`,
		projectID, start.UTC().UnixMilli(), end.UTC().UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func (s *SQLiteStore) QueryFunnel(ctx context.Context, q store.FunnelQuery) (*store.FunnelBreakdownReport, error) {
	if len(q.Steps) == 0 {
		return &store.FunnelBreakdownReport{Overall: &store.FunnelReport{Steps: []store.FunnelStepResult{}}}, nil
	}
	eq, actor, err := s.actorQuery(ctx, q.ProjectID, q.GroupType, q.Filters, q.CohortID, q.FilterTestAccounts)
	if err != nil {
		return nil, err
	}
	if actor == "" {
		return &store.FunnelBreakdownReport{Overall: emptyFunnel(q.Steps)}, nil
	}
	flagBreakdown := strings.HasPrefix(q.Breakdown, "flag:")
	bdExpr := sqlExpr{sql: "''"}
	if q.Breakdown != "" && !flagBreakdown {
		_, pathRules, err := s.querySettings(ctx, q.ProjectID, false)
		if err != nil {
			return nil, err
		}
		if bdExpr, err = eq.breakdown(q.Breakdown, pathRules); err != nil {
			return nil, err
		}
	}

	stepArgs := []any{q.ProjectID, q.Start.UTC().UnixMilli(), q.End.UTC().UnixMilli()}
	for _, st := range q.Steps {
		stepArgs = append(stepArgs, st)
	}
	query, args := eq.sql(
		[]sqlExpr{{sql: actor}, {sql: "e.session_id"}, {sql: "e.event_name"}, {sql: "e.timestamp"}, bdExpr},
		sqlExpr{
			sql:  "e.project_id = ? AND e.timestamp >= ? AND e.timestamp <= ? AND e.event_name IN (" + strings.TrimSuffix(strings.Repeat("?,", len(q.Steps)), ",") + ")",
			args: stepArgs,
		},
		nil, "ORDER BY e.timestamp ASC",
	)

	type evRow struct {
		name      string
		ts        int64
		sessionID string
	}
	byPerson := map[string][]evRow{}
	personBD := map[string]string{}

	// A flag breakdown splits by the variant each actor was given.
	if flagBreakdown {
		fk := strings.TrimPrefix(q.Breakdown, "flag:")
		fq, fActor, err := s.actorQuery(ctx, q.ProjectID, q.GroupType, nil, "", false)
		if err != nil {
			return nil, err
		}
		fSQL, fArgs := fq.sql(
			[]sqlExpr{{sql: fActor}, {sql: "json_extract(e.properties_json, '$.$feature_flag_response')"}},
			sqlExpr{
				sql:  "e.project_id = ? AND e.event_name = '$feature_flag_called' AND e.timestamp >= ? AND e.timestamp <= ? AND json_extract(e.properties_json, '$.$feature_flag') = ?",
				args: []any{q.ProjectID, q.Start.UTC().UnixMilli(), q.End.UTC().UnixMilli(), fk},
			},
			nil, "ORDER BY e.timestamp ASC",
		)
		fRows, err := s.db.QueryContext(ctx, fSQL, fArgs...)
		if err != nil {
			return nil, err
		}
		for fRows.Next() {
			var who string
			var resp *string
			if err := fRows.Scan(&who, &resp); err == nil && resp != nil {
				if _, ok := personBD[who]; !ok {
					personBD[who] = *resp
				}
			}
		}
		fRows.Close()
	}

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var pid, sid, name, bd string
		var ts int64
		if err := rows.Scan(&pid, &sid, &name, &ts, &bd); err != nil {
			return nil, err
		}
		if !flagBreakdown && bd != "" && bd != "(none)" {
			if _, exists := personBD[pid]; !exists {
				personBD[pid] = bd
			}
		}
		byPerson[pid] = append(byPerson[pid], evRow{name: name, ts: ts, sessionID: sid})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Where people stopped is only worth telling for visits that can be watched.
	recorded, err := s.recordedSessions(ctx, q.ProjectID, q.Start, q.End)
	if err != nil {
		return nil, err
	}

	windowMs := q.WindowSeconds * 1000
	compute := func(subset map[string][]evRow) (*store.FunnelReport, map[int][]string) {
		counts := make([]int64, len(q.Steps))
		durations := make([][]float64, len(q.Steps))
		stopped := map[int][]evRow{}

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

			// chains[i] is the latest way this actor reached step i, and best the
			// furthest one. Every first step can start a new chain, so an old visit
			// outside the window doesn't hide a later one that converted.
			chains := make([][]evRow, len(q.Steps))
			var best []evRow
			for _, ev := range evs {
				for i := len(q.Steps) - 1; i >= 0; i-- {
					if ev.name != q.Steps[i] {
						continue
					}
					if i == 0 {
						chains[0] = []evRow{ev}
					} else if prev := chains[i-1]; prev == nil || windowMs > 0 && ev.ts-prev[0].ts > windowMs {
						continue
					} else {
						chains[i] = append(prev[:i:i], ev)
					}
					if len(chains[i]) > len(best) {
						best = chains[i]
					}
				}
				if len(best) == len(q.Steps) {
					break
				}
			}
			for i := range best {
				counts[i]++
				if i > 0 {
					durations[i] = append(durations[i], float64(best[i].ts-best[i-1].ts)/1000.0)
				}
			}
			if n := len(best); n > 0 && n < len(q.Steps) && recorded[best[n-1].sessionID] {
				stopped[n] = append(stopped[n], best[n-1])
			}
		}
		dropOffs := map[int][]string{}
		for step, evs := range stopped {
			sort.Slice(evs, func(i, j int) bool { return evs[i].ts > evs[j].ts })
			for _, ev := range evs[:min(len(evs), 20)] {
				dropOffs[step] = append(dropOffs[step], ev.sessionID)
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

// --- Retention (day / week / month + custom start/return events) ---

func (s *SQLiteStore) QueryRetention(ctx context.Context, q store.RetentionQuery) (*store.RetentionReport, error) {
	gran := strings.ToLower(q.Granularity)
	if gran != "day" && gran != "month" {
		gran = "week"
	}
	periods := q.Periods
	if periods <= 0 || periods > 14 {
		periods = 8
	}

	cal, err := s.calendar(ctx, q.ProjectID)
	if err != nil {
		return nil, err
	}
	eq, actor, err := s.actorQuery(ctx, q.ProjectID, q.GroupType, q.Filters, q.CohortID, q.FilterTestAccounts)
	if err != nil {
		return nil, err
	}
	if actor == "" {
		return &store.RetentionReport{Weeks: periods, Cohorts: []store.RetentionCohort{}}, nil
	}
	query, args := eq.sql(
		[]sqlExpr{{sql: actor}, {sql: "e.event_name"}, {sql: "e.timestamp"}},
		sqlExpr{
			sql:  "e.project_id = ? AND e.timestamp >= ? AND e.timestamp <= ?",
			args: []any{q.ProjectID, q.Start.UTC().UnixMilli(), q.End.UTC().UnixMilli()},
		},
		nil, "ORDER BY e.timestamp ASC",
	)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	bucketOf := func(t time.Time) time.Time {
		switch wall := cal.Wall(t); gran {
		case "day":
			return cal.WallDay(wall)
		case "month":
			return cal.WallMonth(wall)
		default:
			return cal.WallWeek(wall)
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
		var pid, name string
		var tsMs int64
		if err := rows.Scan(&pid, &name, &tsMs); err != nil {
			return nil, err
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

// --- Paths (Navigation / Event Flow) ---

func (s *SQLiteStore) QueryPaths(ctx context.Context, projectID, mode string, start, end time.Time, maxSteps int) (*store.PathsReport, error) {
	if mode != "events" {
		mode = "pages"
	}
	if maxSteps <= 1 || maxSteps > 6 {
		maxSteps = 4
	}
	_, pathRules, err := s.querySettings(ctx, projectID, false)
	if err != nil {
		return nil, err
	}
	query := `SELECT session_id, distinct_id, clean_path(pathname, ?), event_name, timestamp
	          FROM events WHERE project_id = ? AND timestamp >= ? AND timestamp <= ?`
	if mode == "pages" {
		query += ` AND event_name = '$pageview'`
	} else {
		query += ` AND event_name != '$feature_flag_called'`
	}
	query += ` ORDER BY session_id ASC, timestamp ASC`

	rows, err := s.db.QueryContext(ctx, query, pathRules, projectID, start.UTC().UnixMilli(), end.UTC().UnixMilli())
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
	cal, err := s.calendar(ctx, projectID)
	if err != nil {
		return nil, err
	}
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
		userDays[pid][cal.Wall(time.UnixMilli(ts)).Format("2006-01-02")] = true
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

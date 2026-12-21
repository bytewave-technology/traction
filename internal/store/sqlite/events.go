package sqlite

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

func (s *SQLiteStore) InsertEventsBatch(ctx context.Context, events []store.Event) error {
	if len(events) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx,
		`INSERT INTO events (
			id, project_id, event_name, distinct_id, session_id,
			url, pathname, referrer, utm_source, utm_medium, utm_campaign,
			device_type, browser, os, country, properties_json, timestamp
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
	)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, e := range events {
		props := e.PropertiesJSON
		if props == "" {
			props = "{}"
		}
		if _, err := stmt.ExecContext(ctx,
			e.ID, e.ProjectID, e.EventName, e.DistinctID, e.SessionID,
			e.URL, e.Pathname, e.Referrer, e.UTMSource, e.UTMMedium, e.UTMCampaign,
			e.DeviceType, e.Browser, e.OS, e.Country, props, e.Timestamp.UTC().UnixMilli(),
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (s *SQLiteStore) QueryWebAnalytics(ctx context.Context, projectID string, start, end time.Time) (*store.WebAnalyticsReport, error) {
	startMs := start.UTC().UnixMilli()
	endMs := end.UTC().UnixMilli()
	span := end.Sub(start)
	prevStartMs := start.Add(-span).UTC().UnixMilli()
	prevEndMs := startMs

	report := &store.WebAnalyticsReport{
		Timeseries: make([]store.TimeBucket, 0),
		TopPages:   make([]store.BreakdownItem, 0),
		Referrers:  make([]store.BreakdownItem, 0),
		UTMSources: make([]store.BreakdownItem, 0),
		Devices:    make([]store.BreakdownItem, 0),
		Browsers:   make([]store.BreakdownItem, 0),
		OS:         make([]store.BreakdownItem, 0),
		Countries:  make([]store.BreakdownItem, 0),
	}

	// Current period KPIs
	curVisitors, curPageviews, curEvents, curBounce, curAvgSec, err := s.queryPeriodKPIs(ctx, projectID, startMs, endMs)
	if err != nil {
		return nil, err
	}
	// Previous period KPIs for deltas
	prevVisitors, prevPageviews, _, prevBounce, _, err := s.queryPeriodKPIs(ctx, projectID, prevStartMs, prevEndMs)
	if err != nil {
		return nil, err
	}

	report.KPIs = store.WebKPIs{
		UniqueVisitors:     curVisitors,
		Pageviews:          curPageviews,
		TotalEvents:        curEvents,
		BounceRate:         round1(curBounce),
		AvgSessionSeconds:  round1(curAvgSec),
		VisitorsDeltaPct:   calcDeltaPct(float64(curVisitors), float64(prevVisitors)),
		PageviewsDeltaPct:  calcDeltaPct(float64(curPageviews), float64(prevPageviews)),
		BounceRateDeltaPct: round1(curBounce - prevBounce),
	}

	// Timeseries buckets: hourly for <= 48h, daily otherwise
	bucketMs := int64(24 * 3600 * 1000)
	hourly := span <= 48*time.Hour
	if hourly {
		bucketMs = int64(3600 * 1000)
	}

	tsRows, err := s.db.QueryContext(ctx,
		`SELECT (timestamp / ?) * ? AS bucket,
		        COUNT(DISTINCT distinct_id) AS visitors,
		        SUM(CASE WHEN event_name = '$pageview' THEN 1 ELSE 0 END) AS pageviews,
		        COUNT(*) AS events
		 FROM events
		 WHERE project_id = ? AND timestamp >= ? AND timestamp <= ?
		 GROUP BY bucket
		 ORDER BY bucket ASC`,
		bucketMs, bucketMs, projectID, startMs, endMs,
	)
	if err != nil {
		return nil, err
	}
	bucketMap := map[int64]store.TimeBucket{}
	for tsRows.Next() {
		var b int64
		var v, pv, ev int64
		if err := tsRows.Scan(&b, &v, &pv, &ev); err != nil {
			tsRows.Close()
			return nil, err
		}
		bucketMap[b] = store.TimeBucket{
			Timestamp: time.UnixMilli(b).UTC().Format(time.RFC3339),
			Visitors:  v,
			Pageviews: pv,
			Events:    ev,
		}
	}
	tsRows.Close()

	// Fill empty buckets for crisp continuous charts
	firstBucket := (startMs / bucketMs) * bucketMs
	lastBucket := (endMs / bucketMs) * bucketMs
	for b := firstBucket; b <= lastBucket; b += bucketMs {
		if existing, ok := bucketMap[b]; ok {
			report.Timeseries = append(report.Timeseries, existing)
		} else {
			report.Timeseries = append(report.Timeseries, store.TimeBucket{
				Timestamp: time.UnixMilli(b).UTC().Format(time.RFC3339),
			})
		}
	}

	// Breakdowns
	if report.TopPages, err = s.queryBreakdown(ctx, projectID, startMs, endMs, "pathname", true, 10); err != nil {
		return nil, err
	}
	if report.Referrers, err = s.queryBreakdown(ctx, projectID, startMs, endMs, "referrer", true, 10); err != nil {
		return nil, err
	}
	if report.UTMSources, err = s.queryBreakdown(ctx, projectID, startMs, endMs, "utm_source", false, 10); err != nil {
		return nil, err
	}
	if report.Devices, err = s.queryBreakdown(ctx, projectID, startMs, endMs, "device_type", false, 8); err != nil {
		return nil, err
	}
	if report.Browsers, err = s.queryBreakdown(ctx, projectID, startMs, endMs, "browser", false, 8); err != nil {
		return nil, err
	}
	if report.OS, err = s.queryBreakdown(ctx, projectID, startMs, endMs, "os", false, 8); err != nil {
		return nil, err
	}
	if report.Countries, err = s.queryBreakdown(ctx, projectID, startMs, endMs, "country", false, 10); err != nil {
		return nil, err
	}

	return report, nil
}

func (s *SQLiteStore) queryPeriodKPIs(ctx context.Context, projectID string, startMs, endMs int64) (visitors, pageviews, totalEvents int64, bounceRate, avgSessionSec float64, err error) {
	err = s.db.QueryRowContext(ctx,
		`SELECT COUNT(DISTINCT distinct_id),
		        COALESCE(SUM(CASE WHEN event_name = '$pageview' THEN 1 ELSE 0 END), 0),
		        COUNT(*)
		 FROM events
		 WHERE project_id = ? AND timestamp >= ? AND timestamp <= ?`,
		projectID, startMs, endMs,
	).Scan(&visitors, &pageviews, &totalEvents)
	if err != nil {
		return
	}

	// Session metrics: bounce rate = sessions with only 1 event; avg duration = avg(max(ts) - min(ts))
	rows, err := s.db.QueryContext(ctx,
		`SELECT CASE WHEN session_id != '' THEN session_id ELSE distinct_id END AS sid,
		        COUNT(*) AS cnt,
		        MAX(timestamp) - MIN(timestamp) AS dur
		 FROM events
		 WHERE project_id = ? AND timestamp >= ? AND timestamp <= ?
		 GROUP BY sid`,
		projectID, startMs, endMs,
	)
	if err != nil {
		return
	}
	defer rows.Close()

	var totalSessions, bounced int64
	var totalDurMs int64
	for rows.Next() {
		var sid string
		var cnt, dur int64
		if scanErr := rows.Scan(&sid, &cnt, &dur); scanErr != nil {
			err = scanErr
			return
		}
		totalSessions++
		if cnt <= 1 {
			bounced++
		}
		totalDurMs += dur
	}
	if totalSessions > 0 {
		bounceRate = (float64(bounced) / float64(totalSessions)) * 100.0
		avgSessionSec = (float64(totalDurMs) / float64(totalSessions)) / 1000.0
	}
	return
}

func (s *SQLiteStore) queryBreakdown(ctx context.Context, projectID string, startMs, endMs int64, column string, pageviewsOnly bool, limit int) ([]store.BreakdownItem, error) {
	// Strict whitelist for SQL column safety
	allowed := map[string]bool{
		"pathname": true, "referrer": true, "utm_source": true,
		"device_type": true, "browser": true, "os": true, "country": true,
	}
	if !allowed[column] {
		return nil, fmt.Errorf("invalid breakdown column: %s", column)
	}

	extraWhere := ""
	if pageviewsOnly {
		extraWhere = " AND event_name = '$pageview'"
	}
	fallbackLabel := "Direct / None"
	if column == "pathname" {
		fallbackLabel = "/"
	} else if column == "utm_source" {
		fallbackLabel = "(none)"
	}

	query := fmt.Sprintf(
		`SELECT CASE WHEN %s = '' THEN ? ELSE %s END AS val,
		        COUNT(*) AS cnt,
		        COUNT(DISTINCT distinct_id) AS visitors
		 FROM events
		 WHERE project_id = ? AND timestamp >= ? AND timestamp <= ?%s
		 GROUP BY val
		 ORDER BY cnt DESC
		 LIMIT ?`,
		column, column, extraWhere,
	)
	rows, err := s.db.QueryContext(ctx, query, fallbackLabel, projectID, startMs, endMs, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]store.BreakdownItem, 0)
	var total int64
	for rows.Next() {
		var it store.BreakdownItem
		if err := rows.Scan(&it.Name, &it.Count, &it.Visitors); err != nil {
			return nil, err
		}
		total += it.Count
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if total > 0 {
		for i := range items {
			items[i].Percentage = round1((float64(items[i].Count) / float64(total)) * 100.0)
		}
	}
	return items, nil
}

func (s *SQLiteStore) QueryEvents(ctx context.Context, q store.EventQuery) (*store.EventListResult, error) {
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 50
	}
	if q.Offset < 0 {
		q.Offset = 0
	}

	where := []string{"project_id = ?", "timestamp >= ?", "timestamp <= ?"}
	args := []any{q.ProjectID, q.Start.UTC().UnixMilli(), q.End.UTC().UnixMilli()}

	if q.EventName != "" {
		where = append(where, "event_name = ?")
		args = append(args, q.EventName)
	}
	if q.DistinctID != "" {
		where = append(where, "distinct_id LIKE ?")
		args = append(args, "%"+q.DistinctID+"%")
	}
	if q.Search != "" {
		where = append(where, "(event_name LIKE ? OR distinct_id LIKE ? OR pathname LIKE ? OR properties_json LIKE ?)")
		like := "%" + q.Search + "%"
		args = append(args, like, like, like, like)
	}

	whereClause := strings.Join(where, " AND ")

	var total int64
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM events WHERE "+whereClause, args...).Scan(&total); err != nil {
		return nil, err
	}

	queryArgs := append(append([]any{}, args...), q.Limit, q.Offset)
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, event_name, distinct_id, session_id,
		        url, pathname, referrer, utm_source, utm_medium, utm_campaign,
		        device_type, browser, os, country, properties_json, timestamp
		 FROM events
		 WHERE `+whereClause+`
		 ORDER BY timestamp DESC
		 LIMIT ? OFFSET ?`,
		queryArgs...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := make([]store.Event, 0)
	for rows.Next() {
		var e store.Event
		var tsMs int64
		if err := rows.Scan(
			&e.ID, &e.ProjectID, &e.EventName, &e.DistinctID, &e.SessionID,
			&e.URL, &e.Pathname, &e.Referrer, &e.UTMSource, &e.UTMMedium, &e.UTMCampaign,
			&e.DeviceType, &e.Browser, &e.OS, &e.Country, &e.PropertiesJSON, &tsMs,
		); err != nil {
			return nil, err
		}
		e.Timestamp = time.UnixMilli(tsMs).UTC()
		events = append(events, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &store.EventListResult{Events: events, Total: total}, nil
}

func (s *SQLiteStore) ListEventNames(ctx context.Context, projectID string, start, end time.Time) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT event_name, COUNT(*) AS cnt
		 FROM events
		 WHERE project_id = ? AND timestamp >= ? AND timestamp <= ?
		 GROUP BY event_name
		 ORDER BY cnt DESC
		 LIMIT 100`,
		projectID, start.UTC().UnixMilli(), end.UTC().UnixMilli(),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	names := make([]string, 0)
	for rows.Next() {
		var name string
		var cnt int64
		if err := rows.Scan(&name, &cnt); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

// QueryFunnel computes strict sequential per-user conversion across 2..5 steps.
func (s *SQLiteStore) QueryFunnel(ctx context.Context, projectID string, steps []string, start, end time.Time) (*store.FunnelReport, error) {
	if len(steps) == 0 {
		return &store.FunnelReport{Steps: []store.FunnelStepResult{}}, nil
	}

	placeholders := make([]string, len(steps))
	args := []any{projectID, start.UTC().UnixMilli(), end.UTC().UnixMilli()}
	for i, st := range steps {
		placeholders[i] = "?"
		args = append(args, st)
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT distinct_id, event_name, timestamp
		 FROM events
		 WHERE project_id = ? AND timestamp >= ? AND timestamp <= ?
		   AND event_name IN (`+strings.Join(placeholders, ",")+`)
		 ORDER BY distinct_id ASC, timestamp ASC`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type evStamp struct {
		name string
		ts   int64
	}
	userEvents := map[string][]evStamp{}
	for rows.Next() {
		var uid, name string
		var ts int64
		if err := rows.Scan(&uid, &name, &ts); err != nil {
			return nil, err
		}
		userEvents[uid] = append(userEvents[uid], evStamp{name: name, ts: ts})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	stepCounts := make([]int64, len(steps))
	stepDurations := make([][]float64, len(steps))

	for _, evs := range userEvents {
		currentStep := 0
		var prevTs int64
		for _, ev := range evs {
			if currentStep >= len(steps) {
				break
			}
			if ev.name == steps[currentStep] {
				stepCounts[currentStep]++
				if currentStep > 0 {
					stepDurations[currentStep] = append(stepDurations[currentStep], float64(ev.ts-prevTs)/1000.0)
				}
				prevTs = ev.ts
				currentStep++
			}
		}
	}

	results := make([]store.FunnelStepResult, len(steps))
	baseCount := stepCounts[0]
	for i, st := range steps {
		var conv, stepConv, dropOff float64
		if baseCount > 0 {
			conv = round1((float64(stepCounts[i]) / float64(baseCount)) * 100.0)
		}
		if i == 0 {
			if stepCounts[0] > 0 {
				stepConv = 100.0
			}
			dropOff = 0.0
		} else if stepCounts[i-1] > 0 {
			stepConv = round1((float64(stepCounts[i]) / float64(stepCounts[i-1])) * 100.0)
			dropOff = round1(100.0 - stepConv)
		}
		results[i] = store.FunnelStepResult{
			StepIndex:         i,
			EventName:         st,
			UsersCount:        stepCounts[i],
			ConversionRate:    conv,
			StepConversion:    stepConv,
			DropOffRate:       dropOff,
			MedianTimeSeconds: round1(median(stepDurations[i])),
		}
	}

	overall := 0.0
	if baseCount > 0 {
		overall = round1((float64(stepCounts[len(steps)-1]) / float64(baseCount)) * 100.0)
	}

	return &store.FunnelReport{
		Steps:             results,
		OverallConversion: overall,
	}, nil
}

// QueryRetention computes weekly cohort retention (Week 0 .. Week N).
func (s *SQLiteStore) QueryRetention(ctx context.Context, projectID string, start, end time.Time, weeks int) (*store.RetentionReport, error) {
	if weeks <= 0 || weeks > 12 {
		weeks = 8
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT distinct_id, timestamp
		 FROM events
		 WHERE project_id = ? AND timestamp >= ? AND timestamp <= ?
		 ORDER BY timestamp ASC`,
		projectID, start.UTC().UnixMilli(), end.UTC().UnixMilli(),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	// Track each user's first week and all active weeks
	firstWeek := map[string]time.Time{}
	userWeeks := map[string]map[time.Time]bool{}

	for rows.Next() {
		var uid string
		var tsMs int64
		if err := rows.Scan(&uid, &tsMs); err != nil {
			return nil, err
		}
		wk := startOfISOWeek(time.UnixMilli(tsMs).UTC())
		if _, exists := firstWeek[uid]; !exists {
			firstWeek[uid] = wk
		}
		if userWeeks[uid] == nil {
			userWeeks[uid] = map[time.Time]bool{}
		}
		userWeeks[uid][wk] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Group users by cohort week
	cohortUsers := map[time.Time][]string{}
	for uid, wk := range firstWeek {
		cohortUsers[wk] = append(cohortUsers[wk], uid)
	}

	sortedWeeks := make([]time.Time, 0, len(cohortUsers))
	for wk := range cohortUsers {
		sortedWeeks = append(sortedWeeks, wk)
	}
	sort.Slice(sortedWeeks, func(i, j int) bool {
		return sortedWeeks[i].Before(sortedWeeks[j])
	})

	// Keep up to `weeks` most recent cohorts
	if len(sortedWeeks) > weeks {
		sortedWeeks = sortedWeeks[len(sortedWeeks)-weeks:]
	}

	nowWeek := startOfISOWeek(end.UTC())
	cohorts := make([]store.RetentionCohort, 0, len(sortedWeeks))
	for _, cw := range sortedWeeks {
		users := cohortUsers[cw]
		size := int64(len(users))
		counts := make([]int64, 0, weeks+1)
		pcts := make([]float64, 0, weeks+1)

		for offset := 0; offset <= weeks; offset++ {
			targetWeek := cw.AddDate(0, 0, offset*7)
			if targetWeek.After(nowWeek) {
				break
			}
			var retained int64
			for _, uid := range users {
				if userWeeks[uid][targetWeek] {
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
			CohortWeek: cw.Format("2006-01-02"),
			CohortSize: size,
			Counts:     counts,
			Retention:  pcts,
		})
	}

	return &store.RetentionReport{
		Weeks:   weeks,
		Cohorts: cohorts,
	}, nil
}

func startOfISOWeek(t time.Time) time.Time {
	t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	weekday := int(t.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	return t.AddDate(0, 0, -(weekday - 1))
}

func calcDeltaPct(current, prev float64) float64 {
	if prev == 0 {
		if current == 0 {
			return 0
		}
		return 100
	}
	return round1(((current - prev) / prev) * 100.0)
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func median(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	cp := append([]float64(nil), vals...)
	sort.Float64s(cp)
	mid := len(cp) / 2
	if len(cp)%2 == 0 {
		return (cp[mid-1] + cp[mid]) / 2
	}
	return cp[mid]
}

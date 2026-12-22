package sqlite

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

// webBreakdowns are the web analytics breakdowns, by the name the API filters
// on. Each groups events by one column; empty is what a missing value reads as.
var webBreakdowns = map[string]struct {
	column        string
	empty         string
	pageviewsOnly bool
	customOnly    bool
	limit         int
}{
	"page":       {column: "pathname", empty: "/", pageviewsOnly: true, limit: 10},
	"referrer":   {column: "referrer", empty: "Direct / None", pageviewsOnly: true, limit: 10},
	"utm_source": {column: "utm_source", empty: "(none)", limit: 10},
	"device":     {column: "device_type", empty: "(unknown)", limit: 8},
	"browser":    {column: "browser", empty: "(unknown)", limit: 8},
	"os":         {column: "os", empty: "(unknown)", limit: 8},
	"country":    {column: "country", empty: "(unknown)", limit: 10},
	"event":      {column: "event_name", customOnly: true, limit: 10},
}

const webSessionID = `CASE WHEN session_id != '' THEN session_id ELSE distinct_id END`

// webScope is the WHERE clause of one period of a web analytics query.
type webScope struct {
	where string
	args  []any
	// base is the clause without the filters: sessions are measured whole, even
	// when only some of their events match.
	base     string
	baseArgs []any
}

func newWebScope(q store.WebQuery, start, end time.Time) (webScope, error) {
	sc := webScope{
		base:     "project_id = ? AND timestamp >= ? AND timestamp <= ?",
		baseArgs: []any{q.ProjectID, start.UTC().UnixMilli(), end.UTC().UnixMilli()},
	}
	conds := []string{sc.base}
	sc.args = append(sc.args, sc.baseArgs...)
	for _, f := range q.Filters {
		b, ok := webBreakdowns[f.Field]
		if !ok {
			return webScope{}, fmt.Errorf("%w: unknown filter %q", store.ErrInvalid, f.Field)
		}
		value := f.Value
		if value == b.empty {
			value = ""
		}
		if f.Field == "page" && value == "" {
			conds = append(conds, "pathname IN ('', '/')")
			continue
		}
		conds = append(conds, b.column+" = ?")
		sc.args = append(sc.args, value)
	}
	sc.where = strings.Join(conds, " AND ")
	return sc, nil
}

func (s *SQLiteStore) QueryWebAnalytics(ctx context.Context, q store.WebQuery) (*store.WebAnalyticsReport, error) {
	cal, err := s.calendar(ctx, q.ProjectID)
	if err != nil {
		return nil, err
	}
	// The previous period starts whole buckets earlier, so the two lines of the
	// chart match hour for hour or day for day.
	span := q.End.Sub(q.Start)
	hourly := span <= 48*time.Hour
	var prevStart, prevEnd time.Time
	if hourly {
		shift := (span + time.Hour - 1) / time.Hour * time.Hour
		prevStart, prevEnd = q.Start.Add(-shift), q.End.Add(-shift)
	} else {
		days := int((cal.Wall(q.End).Sub(cal.Wall(q.Start)) + 24*time.Hour - 1) / (24 * time.Hour))
		prevStart, prevEnd = q.Start.In(cal.Loc).AddDate(0, 0, -days), q.End.In(cal.Loc).AddDate(0, 0, -days)
	}

	cur, err := newWebScope(q, q.Start, q.End)
	if err != nil {
		return nil, err
	}
	prev, err := newWebScope(q, prevStart, prevEnd)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		wg       sync.WaitGroup
		errOnce  sync.Once
		firstErr error
	)
	run := func(fn func() error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := fn(); err != nil {
				errOnce.Do(func() { firstErr = err; cancel() })
			}
		}()
	}

	report := &store.WebAnalyticsReport{}
	var curKPI, prevKPI webKPIs
	run(func() (err error) { curKPI, err = s.webKPIs(ctx, cur, len(q.Filters) > 0); return })
	run(func() (err error) { prevKPI, err = s.webKPIs(ctx, prev, len(q.Filters) > 0); return })
	run(func() (err error) {
		report.Timeseries, err = s.webTimeseries(ctx, cur, cal, q.Start, q.End, hourly)
		return
	})
	run(func() (err error) {
		report.Previous, err = s.webTimeseries(ctx, prev, cal, prevStart, prevEnd, hourly)
		return
	})
	run(func() error {
		return s.db.QueryRowContext(ctx,
			`SELECT COUNT(DISTINCT distinct_id) FROM events WHERE project_id = ? AND timestamp >= ?`,
			q.ProjectID, time.Now().Add(-5*time.Minute).UnixMilli(),
		).Scan(&report.LiveVisitors)
	})
	for field, dst := range map[string]*[]store.BreakdownItem{
		"page": &report.TopPages, "referrer": &report.Referrers, "utm_source": &report.UTMSources,
		"device": &report.Devices, "browser": &report.Browsers, "os": &report.OS,
		"country": &report.Countries, "event": &report.TopEvents,
	} {
		run(func() (err error) { *dst, err = s.webBreakdown(ctx, cur, field); return })
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}

	for _, items := range []*[]store.BreakdownItem{
		&report.TopPages, &report.Referrers, &report.UTMSources, &report.Devices,
		&report.Browsers, &report.OS, &report.Countries, &report.TopEvents,
	} {
		for i := range *items {
			if curKPI.visitors > 0 {
				(*items)[i].Percentage = round1(float64((*items)[i].Visitors) / float64(curKPI.visitors) * 100)
			}
		}
	}

	report.KPIs = store.WebKPIs{
		UniqueVisitors:     curKPI.visitors,
		Pageviews:          curKPI.pageviews,
		TotalEvents:        curKPI.events,
		BounceRate:         round1(curKPI.bounceRate),
		AvgSessionSeconds:  round1(curKPI.avgSession),
		VisitorsDeltaPct:   calcDeltaPct(float64(curKPI.visitors), float64(prevKPI.visitors)),
		PageviewsDeltaPct:  calcDeltaPct(float64(curKPI.pageviews), float64(prevKPI.pageviews)),
		BounceRateDeltaPct: round1(curKPI.bounceRate - prevKPI.bounceRate),
		AvgSessionDeltaPct: calcDeltaPct(curKPI.avgSession, prevKPI.avgSession),
		HasPrevious:        prevKPI.events > 0,
	}
	return report, nil
}

type webKPIs struct {
	visitors, pageviews, events int64
	bounceRate, avgSession      float64
}

func (s *SQLiteStore) webKPIs(ctx context.Context, sc webScope, filtered bool) (k webKPIs, err error) {
	err = s.db.QueryRowContext(ctx,
		`SELECT COUNT(DISTINCT distinct_id), COALESCE(SUM(event_name = '$pageview'), 0), COUNT(*)
		 FROM events WHERE `+sc.where, sc.args...,
	).Scan(&k.visitors, &k.pageviews, &k.events)
	if err != nil {
		return k, err
	}

	// A session bounces when it has a single event; it lasts from its first
	// event to its last.
	where, args := sc.base, append([]any{}, sc.baseArgs...)
	if filtered {
		where += ` AND ` + webSessionID + ` IN (SELECT DISTINCT ` + webSessionID + ` FROM events WHERE ` + sc.where + `)`
		args = append(args, sc.args...)
	}
	err = s.db.QueryRowContext(ctx,
		`SELECT COALESCE(AVG(n <= 1) * 100.0, 0), COALESCE(AVG(dur) / 1000.0, 0) FROM (
			SELECT COUNT(*) AS n, MAX(timestamp) - MIN(timestamp) AS dur
			FROM events WHERE `+where+` GROUP BY `+webSessionID+`)`, args...,
	).Scan(&k.bounceRate, &k.avgSession)
	return k, err
}

// webTimeseries counts per bucket, with the empty buckets filled in.
func (s *SQLiteStore) webTimeseries(ctx context.Context, sc webScope, cal store.Calendar, start, end time.Time, hourly bool) ([]store.TimeBucket, error) {
	ms := (24 * time.Hour).Milliseconds()
	if hourly {
		ms = time.Hour.Milliseconds()
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+wallMillis(cal, "timestamp", start, end)+` / ? * ? AS bucket, COUNT(DISTINCT distinct_id), SUM(event_name = '$pageview'), COUNT(*)
		 FROM events WHERE `+sc.where+` GROUP BY bucket`,
		append([]any{ms, ms}, sc.args...)...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[int64]store.TimeBucket{}
	for rows.Next() {
		var at int64
		var b store.TimeBucket
		if err := rows.Scan(&at, &b.Visitors, &b.Pageviews, &b.Events); err != nil {
			return nil, err
		}
		found[at] = b
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]store.TimeBucket, 0)
	add := func(at time.Time, wall int64) {
		b := found[wall]
		b.Timestamp = at.In(cal.Loc).Format(time.RFC3339)
		out = append(out, b)
	}
	first := cal.Wall(start)
	if hourly {
		last := int64(-1)
		for at := start.Add(first.Truncate(time.Hour).Sub(first)); !at.After(end); at = at.Add(time.Hour) {
			// Clocks set back show the same hour twice: it is one bucket.
			if wall := cal.Wall(at).UnixMilli(); wall != last {
				add(at, wall)
				last = wall
			}
		}
		return out, nil
	}
	for day := cal.WallDay(first); ; day = day.AddDate(0, 0, 1) {
		at := cal.StartOfDay(day.Date())
		if at.After(end) {
			return out, nil
		}
		add(at, day.UnixMilli())
	}
}

func (s *SQLiteStore) webBreakdown(ctx context.Context, sc webScope, field string) ([]store.BreakdownItem, error) {
	b := webBreakdowns[field]
	where := sc.where
	if b.pageviewsOnly {
		where += " AND event_name = '$pageview'"
	}
	if b.customOnly {
		where += " AND event_name NOT LIKE '$%'"
	}
	rows, err := s.db.QueryContext(ctx, fmt.Sprintf(
		`SELECT CASE WHEN %[1]s = '' THEN ? ELSE %[1]s END AS val, COUNT(*), COUNT(DISTINCT distinct_id) AS visitors
		 FROM events WHERE %[2]s GROUP BY val ORDER BY visitors DESC, COUNT(*) DESC, val LIMIT ?`, b.column, where),
		append(append([]any{b.empty}, sc.args...), b.limit)...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]store.BreakdownItem, 0)
	for rows.Next() {
		var it store.BreakdownItem
		if err := rows.Scan(&it.Name, &it.Count, &it.Visitors); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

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

const (
	maxTrendSeries       = 10
	maxTrendFormulas     = 5
	defaultBreakdownSize = 25
	maxBreakdownSize     = 100
	maxTrendBuckets      = 400
)

// QueryTrends counts each series per time bucket inside SQLite, optionally
// split by a breakdown, then adds the formulas and the previous period.
func (s *SQLiteStore) QueryTrends(ctx context.Context, q store.TrendsQuery) (*store.TrendsReport, error) {
	if len(q.Series) == 0 {
		q.Series = []store.TrendSeries{{Event: "$pageview", Math: "total"}}
	}
	if len(q.Series) > maxTrendSeries {
		return nil, fmt.Errorf("%w: at most %d series", store.ErrInvalid, maxTrendSeries)
	}
	if len(q.Formulas) > maxTrendFormulas {
		return nil, fmt.Errorf("%w: at most %d formulas", store.ErrInvalid, maxTrendFormulas)
	}
	formulas := make([]*formulaNode, 0, len(q.Formulas))
	for _, f := range q.Formulas {
		node, err := parseFormula(f, len(q.Series))
		if err != nil {
			return nil, err
		}
		formulas = append(formulas, node)
	}
	q.Interval = normalizeInterval(q.Interval)
	if q.BreakdownLimit <= 0 {
		q.BreakdownLimit = defaultBreakdownSize
	}
	if q.BreakdownLimit > maxBreakdownSize {
		q.BreakdownLimit = maxBreakdownSize
	}

	testFilters, pathRules, err := s.querySettings(ctx, q.ProjectID, q.FilterTestAccounts)
	if err != nil {
		return nil, err
	}

	cal, err := s.calendar(ctx, q.ProjectID)
	if err != nil {
		return nil, err
	}

	buckets := trendBuckets(cal, q.Interval, q.Start, q.End)
	if len(buckets) > maxTrendBuckets {
		return nil, fmt.Errorf("%w: %d %s buckets is too many, pick a larger interval", store.ErrInvalid, len(buckets), q.Interval)
	}
	current, err := s.trendPeriod(ctx, q, cal, q.Start, q.End, buckets, nil, formulas, testFilters, pathRules)
	if err != nil {
		return nil, err
	}
	report := &store.TrendsReport{Buckets: buckets, Series: current}

	if q.CompareToPrevious {
		span := q.End.Sub(q.Start)
		prevStart, prevEnd := q.Start.Add(-span), q.Start.Add(-time.Millisecond)
		prevBuckets := trendBuckets(cal, q.Interval, prevStart, prevEnd)
		previous, err := s.trendPeriod(ctx, q, cal, prevStart, prevEnd, prevBuckets, buckets, formulas, testFilters, pathRules)
		if err != nil {
			return nil, err
		}
		report.Series = append(report.Series, previous...)
	}
	return report, nil
}

// trendPeriod computes every series and formula over one period. When
// relabel is given (the previous period), points are keyed by the current
// period's buckets, position by position.
func (s *SQLiteStore) trendPeriod(ctx context.Context, q store.TrendsQuery, cal store.Calendar, start, end time.Time, buckets, relabel []string,
	formulas []*formulaNode, testFilters []store.PropertyFilter, pathRules string) ([]store.TrendSeriesResult, error) {

	type seriesData struct {
		order  []string
		points map[string]map[string]float64 // breakdown value -> bucket -> value
		totals map[string]float64
	}
	all := make([]seriesData, len(q.Series))

	for i, ser := range q.Series {
		points, totals, order, err := s.trendSeries(ctx, q, cal, ser, start, end, testFilters, pathRules)
		if err != nil {
			return nil, err
		}
		all[i] = seriesData{order: order, points: points, totals: totals}
	}

	label := func(b string, idx int) string {
		if relabel != nil && idx < len(relabel) {
			return relabel[idx]
		}
		return b
	}
	compare := ""
	if relabel != nil {
		compare = "previous"
	}

	out := []store.TrendSeriesResult{}
	for i, ser := range q.Series {
		name := ser.Name
		if name == "" {
			name = ser.Event
		}
		for _, bd := range all[i].order {
			pts := make(map[string]float64, len(buckets))
			for idx, b := range buckets {
				if relabel != nil && idx >= len(relabel) {
					break
				}
				pts[label(b, idx)] = round2(all[i].points[bd][b])
			}
			out = append(out, store.TrendSeriesResult{
				Label:          seriesLetter(i),
				Name:           name,
				Event:          ser.Event,
				Math:           normalizeMath(ser.Math),
				BreakdownValue: bd,
				Compare:        compare,
				Points:         pts,
				Total:          round2(all[i].totals[bd]),
			})
		}
	}

	for fi, f := range formulas {
		// One line per breakdown value any series has.
		seen := map[string]bool{}
		var values []string
		for _, sd := range all {
			for _, bd := range sd.order {
				if !seen[bd] {
					seen[bd] = true
					values = append(values, bd)
				}
			}
		}
		for _, bd := range values {
			pts := make(map[string]float64, len(buckets))
			for idx, b := range buckets {
				if relabel != nil && idx >= len(relabel) {
					break
				}
				pts[label(b, idx)] = round2(f.eval(func(i int) float64 { return all[i].points[bd][b] }))
			}
			total := f.eval(func(i int) float64 { return all[i].totals[bd] })
			out = append(out, store.TrendSeriesResult{
				Label:          q.Formulas[fi],
				Name:           q.Formulas[fi],
				BreakdownValue: bd,
				IsFormula:      true,
				Compare:        compare,
				Points:         pts,
				Total:          round2(total),
			})
		}
	}
	return out, nil
}

// trendSeries runs one series: its value per breakdown value and bucket, its
// total per breakdown value over the period, and the breakdown values from
// the largest total down ("" when there is no breakdown).
func (s *SQLiteStore) trendSeries(ctx context.Context, q store.TrendsQuery, cal store.Calendar, ser store.TrendSeries, start, end time.Time,
	testFilters []store.PropertyFilter, pathRules string) (map[string]map[string]float64, map[string]float64, []string, error) {

	eq, err := s.newEventQuery(ctx, q.ProjectID)
	if err != nil {
		return nil, nil, nil, err
	}
	if err := eq.addFilters(q.Filters); err != nil {
		return nil, nil, nil, err
	}
	if err := eq.addFilters(ser.Filters); err != nil {
		return nil, nil, nil, err
	}
	if err := eq.addFilters(testFilters); err != nil {
		return nil, nil, nil, err
	}

	mathExpr, err := trendMath(eq, ser)
	if err != nil {
		return nil, nil, nil, err
	}
	bd := sqlExpr{sql: "''"}
	if strings.TrimSpace(q.Breakdown) != "" {
		if bd, err = eq.breakdown(q.Breakdown, pathRules); err != nil {
			return nil, nil, nil, err
		}
	}

	base := sqlExpr{
		sql:  "e.project_id = ? AND e.timestamp >= ? AND e.timestamp <= ?",
		args: []any{q.ProjectID, start.UTC().UnixMilli(), end.UTC().UnixMilli()},
	}
	var extra []sqlExpr
	if ser.Event != "" && ser.Event != "$all" {
		extra = append(extra, sqlExpr{sql: "e.event_name = ?", args: []any{ser.Event}})
	}

	bucket := sqlExpr{sql: bucketSQL(cal, q.Interval, start, end)}
	query, args := eq.sql([]sqlExpr{bucket, bd, mathExpr}, base, extra, "GROUP BY 1, 2")
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, nil, err
	}
	points := map[string]map[string]float64{}
	totals := map[string]float64{}
	for rows.Next() {
		var b, v string
		var n *float64
		if err := rows.Scan(&b, &v, &n); err != nil {
			rows.Close()
			return nil, nil, nil, err
		}
		if points[v] == nil {
			points[v] = map[string]float64{}
		}
		if n != nil {
			points[v][b] = *n
			totals[v] += *n
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, nil, err
	}

	// A unique count over the period is not the sum of the buckets.
	m := normalizeMath(ser.Math)
	if strings.HasPrefix(m, "unique_") || m == "avg" || m == "min" || m == "max" {
		query, args := eq.sql([]sqlExpr{bd, mathExpr}, base, extra, "GROUP BY 1")
		rows, err := s.db.QueryContext(ctx, query, args...)
		if err != nil {
			return nil, nil, nil, err
		}
		totals = map[string]float64{}
		for rows.Next() {
			var v string
			var n *float64
			if err := rows.Scan(&v, &n); err != nil {
				rows.Close()
				return nil, nil, nil, err
			}
			if n != nil {
				totals[v] = *n
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, nil, nil, err
		}
	}

	order := make([]string, 0, len(points))
	for v := range points {
		order = append(order, v)
	}
	sort.Slice(order, func(i, j int) bool {
		if totals[order[i]] != totals[order[j]] {
			return totals[order[i]] > totals[order[j]]
		}
		return order[i] < order[j]
	})
	if len(order) > q.BreakdownLimit {
		order = order[:q.BreakdownLimit]
	}
	if len(order) == 0 && strings.TrimSpace(q.Breakdown) == "" {
		order = []string{""}
	}
	return points, totals, order, nil
}

func normalizeMath(m string) string {
	switch strings.ToLower(strings.TrimSpace(m)) {
	case "unique_users", "dau", "unique_persons":
		return "unique_users"
	case "unique_groups":
		return "unique_groups"
	case "unique_sessions":
		return "unique_sessions"
	case "sum", "avg", "min", "max":
		return strings.ToLower(strings.TrimSpace(m))
	}
	return "total"
}

func trendMath(eq *eventQuery, ser store.TrendSeries) (sqlExpr, error) {
	switch m := normalizeMath(ser.Math); m {
	case "unique_users":
		return sqlExpr{sql: "COUNT(DISTINCT " + eq.personID() + ")"}, nil
	case "unique_groups":
		col := eq.groupColumn(ser.MathGroupType)
		if strings.TrimSpace(ser.MathGroupType) == "" {
			return sqlExpr{}, fmt.Errorf("%w: unique_groups needs math_group_type", store.ErrInvalid)
		}
		if col == "" {
			return sqlExpr{sql: "0"}, nil
		}
		return sqlExpr{sql: "COUNT(DISTINCT NULLIF(" + col + ", ''))"}, nil
	case "unique_sessions":
		return sqlExpr{sql: "COUNT(DISTINCT NULLIF(e.session_id, ''))"}, nil
	case "sum", "avg", "min", "max":
		if strings.TrimSpace(ser.MathProperty) == "" {
			return sqlExpr{}, fmt.Errorf("%w: %s needs math_property", store.ErrInvalid, m)
		}
		_, raw, err := eq.value("event", ser.MathProperty, "")
		if err != nil {
			return sqlExpr{}, err
		}
		fn := strings.ToUpper(m)
		return sqlExpr{sql: fn + "(CAST(" + raw.sql + " AS REAL))", args: raw.args}, nil
	default:
		return sqlExpr{sql: "COUNT(*)"}, nil
	}
}

func normalizeInterval(i string) string {
	switch strings.ToLower(strings.TrimSpace(i)) {
	case "hour", "week", "month":
		return strings.ToLower(strings.TrimSpace(i))
	}
	return "day"
}

// calendar is how the project cuts time into days and weeks.
func (s *SQLiteStore) calendar(ctx context.Context, projectID string) (store.Calendar, error) {
	ps, err := s.GetProjectSettings(ctx, projectID)
	if err != nil {
		return store.Calendar{}, err
	}
	return ps.Calendar(), nil
}

// wallMillis turns a column of moments between start and end into wall time
// (see store.Calendar), with one offset for each side of a clock change.
func wallMillis(cal store.Calendar, column string, start, end time.Time) string {
	var cases strings.Builder
	for t := start; ; {
		_, offset := t.In(cal.Loc).Zone()
		_, change := t.In(cal.Loc).ZoneBounds()
		if change.IsZero() || change.After(end) {
			if cases.Len() == 0 {
				return fmt.Sprintf("(%s + %d)", column, offset*1000)
			}
			return fmt.Sprintf("(%s + CASE%s ELSE %d END)", column, cases.String(), offset*1000)
		}
		fmt.Fprintf(&cases, " WHEN %s < %d THEN %d", column, change.UnixMilli(), offset*1000)
		t = change
	}
}

// bucketSQL labels an event's bucket, the same way bucketLabel does.
func bucketSQL(cal store.Calendar, interval string, start, end time.Time) string {
	ts := wallMillis(cal, "e.timestamp", start, end) + " / 1000, 'unixepoch'"
	switch interval {
	case "hour":
		return "strftime('%Y-%m-%d %H:00', " + ts + ")"
	case "week":
		// Forward to the last day of the week, then back to its first.
		return fmt.Sprintf("date(%s, 'weekday %d', '-6 days')", ts, (int(cal.WeekStart)+6)%7)
	case "month":
		return "strftime('%Y-%m-01', " + ts + ")"
	default:
		return "date(" + ts + ")"
	}
}

func bucketLabel(cal store.Calendar, interval string, wall time.Time) string {
	switch interval {
	case "hour":
		return wall.Format("2006-01-02 15:00")
	case "week":
		return cal.WallWeek(wall).Format("2006-01-02")
	case "month":
		return cal.WallMonth(wall).Format("2006-01-02")
	default:
		return wall.Format("2006-01-02")
	}
}

func trendBuckets(cal store.Calendar, interval string, start, end time.Time) []string {
	var out []string
	add := func(wall time.Time) {
		if l := bucketLabel(cal, interval, wall); len(out) == 0 || out[len(out)-1] != l {
			out = append(out, l)
		}
	}
	if interval == "hour" {
		// Real hours: the one a clock change skips is not a bucket.
		for t := start; !t.After(end) && len(out) <= maxTrendBuckets; t = t.Add(time.Hour) {
			add(cal.Wall(t))
		}
	} else {
		last := cal.Wall(end)
		for w := cal.WallDay(cal.Wall(start)); !w.After(last) && len(out) <= maxTrendBuckets; {
			add(w)
			switch interval {
			case "week":
				w = cal.WallWeek(w).AddDate(0, 0, 7)
			case "month":
				w = cal.WallMonth(w).AddDate(0, 1, 0)
			default:
				w = w.AddDate(0, 0, 1)
			}
		}
	}
	if len(out) <= maxTrendBuckets {
		add(cal.Wall(end))
	}
	return out
}

func seriesLetter(i int) string { return string(rune('A' + i)) }

func round2(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*100) / 100
}

// --- Formulas: A, B... combined with + - * / and parentheses ---

type formulaNode struct {
	op          byte // 0 number, 'v' series, '+', '-', '*', '/', 'n' negate
	num         float64
	series      int
	left, right *formulaNode
}

func (n *formulaNode) eval(series func(int) float64) float64 {
	switch n.op {
	case 0:
		return n.num
	case 'v':
		return series(n.series)
	case 'n':
		return -n.left.eval(series)
	}
	l, r := n.left.eval(series), n.right.eval(series)
	switch n.op {
	case '+':
		return l + r
	case '-':
		return l - r
	case '*':
		return l * r
	default:
		if r == 0 {
			return 0
		}
		return l / r
	}
}

type formulaParser struct {
	src    string
	pos    int
	series int
}

func parseFormula(src string, seriesCount int) (*formulaNode, error) {
	p := &formulaParser{src: strings.ToUpper(src), series: seriesCount}
	n, err := p.expr()
	if err != nil {
		return nil, err
	}
	p.skip()
	if p.pos != len(p.src) {
		return nil, fmt.Errorf("%w: unexpected %q in formula %q", store.ErrInvalid, p.src[p.pos:], src)
	}
	return n, nil
}

func (p *formulaParser) skip() {
	for p.pos < len(p.src) && p.src[p.pos] == ' ' {
		p.pos++
	}
}

func (p *formulaParser) expr() (*formulaNode, error) {
	left, err := p.term()
	if err != nil {
		return nil, err
	}
	for {
		p.skip()
		if p.pos >= len(p.src) || (p.src[p.pos] != '+' && p.src[p.pos] != '-') {
			return left, nil
		}
		op := p.src[p.pos]
		p.pos++
		right, err := p.term()
		if err != nil {
			return nil, err
		}
		left = &formulaNode{op: op, left: left, right: right}
	}
}

func (p *formulaParser) term() (*formulaNode, error) {
	left, err := p.factor()
	if err != nil {
		return nil, err
	}
	for {
		p.skip()
		if p.pos >= len(p.src) || (p.src[p.pos] != '*' && p.src[p.pos] != '/') {
			return left, nil
		}
		op := p.src[p.pos]
		p.pos++
		right, err := p.factor()
		if err != nil {
			return nil, err
		}
		left = &formulaNode{op: op, left: left, right: right}
	}
}

func (p *formulaParser) factor() (*formulaNode, error) {
	p.skip()
	if p.pos >= len(p.src) {
		return nil, fmt.Errorf("%w: formula ends too early", store.ErrInvalid)
	}
	c := p.src[p.pos]
	switch {
	case c == '-':
		p.pos++
		inner, err := p.factor()
		if err != nil {
			return nil, err
		}
		return &formulaNode{op: 'n', left: inner}, nil
	case c == '(':
		p.pos++
		inner, err := p.expr()
		if err != nil {
			return nil, err
		}
		p.skip()
		if p.pos >= len(p.src) || p.src[p.pos] != ')' {
			return nil, fmt.Errorf("%w: missing ) in formula", store.ErrInvalid)
		}
		p.pos++
		return inner, nil
	case c >= 'A' && c <= 'Z':
		p.pos++
		idx := int(c - 'A')
		if idx >= p.series {
			return nil, fmt.Errorf("%w: formula uses %c but there are %d series", store.ErrInvalid, c, p.series)
		}
		return &formulaNode{op: 'v', series: idx}, nil
	case (c >= '0' && c <= '9') || c == '.':
		start := p.pos
		for p.pos < len(p.src) && ((p.src[p.pos] >= '0' && p.src[p.pos] <= '9') || p.src[p.pos] == '.') {
			p.pos++
		}
		var n float64
		if _, err := fmt.Sscanf(p.src[start:p.pos], "%g", &n); err != nil {
			return nil, fmt.Errorf("%w: bad number in formula", store.ErrInvalid)
		}
		return &formulaNode{num: n}, nil
	}
	return nil, fmt.Errorf("%w: unexpected %q in formula", store.ErrInvalid, string(c))
}

package sqlite

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	sqlite "modernc.org/sqlite"

	"github.com/traction-analytics/traction/internal/store"
)

// SQL functions the analytics queries (and the SQL explorer) can call:
// x REGEXP pattern; clean_path(path, rules_json), which applies a project's
// path cleaning rules; url_host(url); and local_time(ms, 'America/Sao_Paulo'),
// which writes a moment as "2006-01-02 15:04:05" in a time zone.
func init() {
	sqlite.MustRegisterDeterministicScalarFunction("regexp", 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		pattern, ok := args[0].(string)
		if !ok || args[1] == nil {
			return nil, nil
		}
		re, err := cachedRegexp(pattern)
		if err != nil {
			return nil, err
		}
		return int64(boolToInt(re.MatchString(sqlText(args[1])))), nil
	})
	sqlite.MustRegisterDeterministicScalarFunction("clean_path", 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		if args[0] == nil {
			return nil, nil
		}
		rulesJSON, _ := args[1].(string)
		return cleanPath(sqlText(args[0]), rulesJSON), nil
	})
	sqlite.MustRegisterDeterministicScalarFunction("url_host", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		if args[0] == nil {
			return nil, nil
		}
		return urlHost(sqlText(args[0])), nil
	})
	sqlite.MustRegisterDeterministicScalarFunction("local_time", 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		ms, ok := args[0].(int64)
		if !ok || args[1] == nil {
			return nil, nil
		}
		loc, err := store.ParseTimezone(sqlText(args[1]))
		if err != nil {
			return nil, err
		}
		return time.UnixMilli(ms).In(loc).Format(time.DateTime), nil
	})
}

// urlHost is the host of an address, with its port, as location.host has it.
func urlHost(address string) string {
	_, rest, ok := strings.Cut(address, "://")
	if !ok {
		return ""
	}
	if i := strings.IndexAny(rest, "/?#\\"); i >= 0 {
		rest = rest[:i]
	}
	return strings.ToLower(rest[strings.LastIndex(rest, "@")+1:])
}

func sqlText(v driver.Value) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	default:
		return fmt.Sprint(x)
	}
}

var (
	regexpCacheMu sync.Mutex
	regexpCache   = map[string]*regexp.Regexp{}
)

func cachedRegexp(pattern string) (*regexp.Regexp, error) {
	regexpCacheMu.Lock()
	defer regexpCacheMu.Unlock()
	if re, ok := regexpCache[pattern]; ok {
		return re, nil
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	if len(regexpCache) > 512 {
		regexpCache = map[string]*regexp.Regexp{}
	}
	regexpCache[pattern] = re
	return re, nil
}

type compiledPathRules []struct {
	re    *regexp.Regexp
	alias string
}

var (
	pathRulesMu    sync.Mutex
	pathRulesCache = map[string]compiledPathRules{}
)

func cleanPath(path, rulesJSON string) string {
	if rulesJSON == "" || rulesJSON == "[]" {
		return path
	}
	pathRulesMu.Lock()
	rules, ok := pathRulesCache[rulesJSON]
	if !ok {
		var raw []store.PathCleaningRule
		_ = json.Unmarshal([]byte(rulesJSON), &raw)
		for _, r := range raw {
			if re, err := regexp.Compile(r.Regex); err == nil {
				rules = append(rules, struct {
					re    *regexp.Regexp
					alias string
				}{re, r.Alias})
			}
		}
		if len(pathRulesCache) > 256 {
			pathRulesCache = map[string]compiledPathRules{}
		}
		pathRulesCache[rulesJSON] = rules
	}
	pathRulesMu.Unlock()
	for _, r := range rules {
		path = r.re.ReplaceAllString(path, r.alias)
	}
	return path
}

// eventColumns are the event properties kept in their own column. The host is
// read from the address, which every page sends; a server may send it alone.
var eventColumns = map[string]string{
	"event":               "e.event_name",
	"distinct_id":         "e.distinct_id",
	"$session_id":         "e.session_id",
	"session_id":          "e.session_id",
	"$current_url":        "e.url",
	"url":                 "e.url",
	"$host":               `COALESCE(NULLIF(url_host(e.url), ''), json_extract(e.properties_json, '$."$host"'))`,
	"$pathname":           "e.pathname",
	"pathname":            "e.pathname",
	"$referrer":           "e.referrer",
	"referrer":            "e.referrer",
	"$referring_domain":   "e.referrer",
	"utm_source":          "e.utm_source",
	"$utm_source":         "e.utm_source",
	"utm_medium":          "e.utm_medium",
	"$utm_medium":         "e.utm_medium",
	"utm_campaign":        "e.utm_campaign",
	"$utm_campaign":       "e.utm_campaign",
	"device_type":         "e.device_type",
	"$device_type":        "e.device_type",
	"browser":             "e.browser",
	"$browser":            "e.browser",
	"os":                  "e.os",
	"$os":                 "e.os",
	"country":             "e.country",
	"$geoip_country_code": "e.country",
}

// sqlExpr is a piece of SQL with the arguments of its placeholders, in order.
type sqlExpr struct {
	sql  string
	args []any
}

// eventQuery builds a query over a project's events (aliased e): the joins
// the filters and breakdowns need, and its WHERE conditions.
type eventQuery struct {
	s         *SQLiteStore
	ctx       context.Context
	projectID string

	groupIdx map[string]int

	joins  []sqlExpr
	joined map[string]bool
	where  []sqlExpr
}

func (s *SQLiteStore) newEventQuery(ctx context.Context, projectID string) (*eventQuery, error) {
	types, err := s.ListGroupTypes(ctx, projectID)
	if err != nil {
		return nil, err
	}
	idx := make(map[string]int, len(types))
	for _, t := range types {
		idx[t.GroupType] = t.GroupIndex
	}
	return &eventQuery{s: s, ctx: ctx, projectID: projectID, groupIdx: idx, joined: map[string]bool{}}, nil
}

func (q *eventQuery) join(key string, e sqlExpr) {
	if q.joined[key] {
		return
	}
	q.joined[key] = true
	q.joins = append(q.joins, e)
}

// personID is the event's person, or its distinct_id when it has none.
func (q *eventQuery) personID() string {
	q.join("pdi", sqlExpr{sql: `LEFT JOIN person_distinct_ids pdi ON pdi.project_id = e.project_id AND pdi.distinct_id = e.distinct_id`})
	return "COALESCE(pdi.person_id, e.distinct_id)"
}

func (q *eventQuery) personProps() string {
	q.personID()
	q.join("p", sqlExpr{sql: `LEFT JOIN persons p ON p.id = pdi.person_id`})
	return "p.properties_json"
}

// groupColumn is the events column holding the key of groupType, or "" when
// no event of the project has had a group of that type.
func (q *eventQuery) groupColumn(groupType string) string {
	idx, ok := q.groupIdx[strings.ToLower(strings.TrimSpace(groupType))]
	if !ok {
		return ""
	}
	return fmt.Sprintf("e.group_%d", idx)
}

func (q *eventQuery) groupProps(groupType string) string {
	col := q.groupColumn(groupType)
	if col == "" {
		return ""
	}
	alias := "g" + strings.TrimPrefix(col, "e.group_")
	q.join(alias, sqlExpr{
		sql:  fmt.Sprintf(`LEFT JOIN groups %[1]s ON %[1]s.project_id = e.project_id AND %[1]s.group_type = ? AND %[1]s.group_key = %[2]s`, alias, col),
		args: []any{strings.ToLower(strings.TrimSpace(groupType))},
	})
	return alias + ".properties_json"
}

func jsonPath(key string) (string, error) {
	if key == "" || strings.ContainsAny(key, "\"\\") {
		return "", fmt.Errorf("%w: invalid property name %q", store.ErrInvalid, key)
	}
	return `$."` + key + `"`, nil
}

// jsonText reads a JSON property as text the way a person would write it:
// true, 42, pro.
func jsonText(doc, path string) sqlExpr {
	return sqlExpr{
		sql:  fmt.Sprintf(`CASE json_type(%[1]s, ?) WHEN 'true' THEN 'true' WHEN 'false' THEN 'false' ELSE CAST(json_extract(%[1]s, ?) AS TEXT) END`, doc),
		args: []any{path, path},
	}
}

// value gives a property of the event, its person or its group as text, and
// as its raw value for numeric math.
func (q *eventQuery) value(source, property, groupType string) (text, raw sqlExpr, err error) {
	property = strings.TrimSpace(property)
	switch strings.ToLower(source) {
	case "", "event":
		property = strings.TrimPrefix(property, "prop:")
		if col, ok := eventColumns[property]; ok {
			return sqlExpr{sql: col}, sqlExpr{sql: col}, nil
		}
		path, err := jsonPath(property)
		if err != nil {
			return sqlExpr{}, sqlExpr{}, err
		}
		return jsonText("e.properties_json", path), sqlExpr{sql: "json_extract(e.properties_json, ?)", args: []any{path}}, nil
	case "person":
		path, err := jsonPath(property)
		if err != nil {
			return sqlExpr{}, sqlExpr{}, err
		}
		doc := q.personProps()
		return jsonText(doc, path), sqlExpr{sql: "json_extract(" + doc + ", ?)", args: []any{path}}, nil
	case "group":
		path, err := jsonPath(property)
		if err != nil {
			return sqlExpr{}, sqlExpr{}, err
		}
		doc := q.groupProps(groupType)
		if doc == "" {
			return sqlExpr{sql: "NULL"}, sqlExpr{sql: "NULL"}, nil
		}
		return jsonText(doc, path), sqlExpr{sql: "json_extract(" + doc + ", ?)", args: []any{path}}, nil
	}
	return sqlExpr{}, sqlExpr{}, fmt.Errorf("%w: unknown filter source %q", store.ErrInvalid, source)
}

// breakdown parses a breakdown: "$pathname", "plan" (event property),
// "person:<key>" or "group:<type>:<key>".
func (q *eventQuery) breakdown(spec string, pathRules string) (sqlExpr, error) {
	spec = strings.TrimSpace(spec)
	var text sqlExpr
	var err error
	switch {
	case strings.HasPrefix(spec, "person:"):
		text, _, err = q.value("person", strings.TrimPrefix(spec, "person:"), "")
	case strings.HasPrefix(spec, "group:"):
		rest := strings.TrimPrefix(spec, "group:")
		gt, key, ok := strings.Cut(rest, ":")
		if !ok {
			return sqlExpr{}, fmt.Errorf("%w: group breakdown is group:<type>:<property>", store.ErrInvalid)
		}
		text, _, err = q.value("group", key, gt)
	default:
		text, _, err = q.value("event", spec, "")
		if err == nil && (text.sql == "e.pathname" || text.sql == "e.url") && pathRules != "" && pathRules != "[]" {
			text = sqlExpr{sql: "clean_path(" + text.sql + ", ?)", args: []any{pathRules}}
		}
	}
	if err != nil {
		return sqlExpr{}, err
	}
	return sqlExpr{sql: "COALESCE(NULLIF(" + text.sql + ", ''), '(none)')", args: text.args}, nil
}

func (q *eventQuery) addFilters(filters []store.PropertyFilter) error {
	for _, f := range filters {
		if err := q.addFilter(f); err != nil {
			return err
		}
	}
	return nil
}

func (q *eventQuery) addFilter(f store.PropertyFilter) error {
	op := strings.ToLower(strings.TrimSpace(f.Operator))
	if strings.EqualFold(f.Source, "cohort") {
		id := strings.TrimSpace(fmt.Sprint(f.Value))
		coh, err := q.s.GetCohort(q.ctx, q.projectID, id)
		if err != nil {
			return err
		}
		members, err := q.s.EvaluateCohortMembers(q.ctx, q.projectID, coh.Definition)
		if err != nil {
			return err
		}
		ids := make([]string, 0, len(members))
		for id := range members {
			ids = append(ids, id)
		}
		list, _ := json.Marshal(ids)
		cond := "(" + q.personID() + " IN (SELECT value FROM json_each(?)) OR e.distinct_id IN (SELECT value FROM json_each(?)))"
		if op == "not_in" {
			cond = "NOT " + cond
		}
		q.where = append(q.where, sqlExpr{sql: cond, args: []any{string(list), string(list)}})
		return nil
	}

	text, raw, err := q.value(f.Source, f.Property, f.GroupType)
	if err != nil {
		return err
	}
	cond, args, err := filterCondition(op, text, raw, f.Value)
	if err != nil {
		return err
	}
	q.where = append(q.where, sqlExpr{sql: cond, args: args})
	return nil
}

func filterCondition(op string, text, raw sqlExpr, value any) (string, []any, error) {
	t := text.sql
	args := func(extra ...any) []any { return append(append([]any{}, text.args...), extra...) }
	switch op {
	case "", "equals", "eq", "=", "exact", "is_not", "not_equals", "neq", "!=":
		negate := op == "is_not" || op == "not_equals" || op == "neq" || op == "!="
		values := filterValues(value)
		if len(values) == 0 {
			return "", nil, fmt.Errorf("%w: filter needs a value", store.ErrInvalid)
		}
		ph := strings.TrimSuffix(strings.Repeat("?,", len(values)), ",")
		vals := make([]any, len(values))
		for i, v := range values {
			vals[i] = v
		}
		if negate {
			return "(" + t + " IS NULL OR " + t + " NOT IN (" + ph + "))", append(args(), append(append([]any{}, text.args...), vals...)...), nil
		}
		return t + " IN (" + ph + ")", args(vals...), nil
	case "contains", "icontains":
		return "instr(lower(" + t + "), lower(?)) > 0", args(fmt.Sprint(value)), nil
	case "not_contains", "not_icontains":
		return "(" + t + " IS NULL OR instr(lower(" + t + "), lower(?)) = 0)", append(args(), append(append([]any{}, text.args...), fmt.Sprint(value))...), nil
	case "regex", "not_regex":
		pattern := fmt.Sprint(value)
		if _, err := regexp.Compile(pattern); err != nil {
			return "", nil, fmt.Errorf("%w: invalid regex %q", store.ErrInvalid, pattern)
		}
		if op == "regex" {
			return t + " REGEXP ?", args(pattern), nil
		}
		return "(" + t + " IS NULL OR NOT " + t + " REGEXP ?)", append(args(), append(append([]any{}, text.args...), pattern)...), nil
	case "gt", "gte", "lt", "lte":
		n, err := toFloat(value)
		if err != nil {
			return "", nil, fmt.Errorf("%w: %s needs a number", store.ErrInvalid, op)
		}
		sym := map[string]string{"gt": ">", "gte": ">=", "lt": "<", "lte": "<="}[op]
		return "(" + raw.sql + " IS NOT NULL AND CAST(" + raw.sql + " AS REAL) " + sym + " ?)",
			append(append(append([]any{}, raw.args...), raw.args...), n), nil
	case "exists", "is_set":
		return "COALESCE(" + t + ", '') <> ''", args(), nil
	case "not_exists", "is_not_set":
		return "COALESCE(" + t + ", '') = ''", args(), nil
	}
	return "", nil, fmt.Errorf("%w: unknown filter operator %q", store.ErrInvalid, op)
}

func filterValues(v any) []string {
	switch x := v.(type) {
	case nil:
		return nil
	case []any:
		out := make([]string, 0, len(x))
		for _, i := range x {
			out = append(out, fmt.Sprint(i))
		}
		return out
	case []string:
		return x
	default:
		return []string{fmt.Sprint(x)}
	}
}

// sql assembles SELECT <selects> FROM events e <joins> WHERE <base and
// filters> <tail>, with every argument in placeholder order.
func (q *eventQuery) sql(selects []sqlExpr, base sqlExpr, extraWhere []sqlExpr, tail string) (string, []any) {
	var b strings.Builder
	var args []any
	b.WriteString("SELECT ")
	for i, s := range selects {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(s.sql)
		args = append(args, s.args...)
	}
	b.WriteString(" FROM events e")
	for _, j := range q.joins {
		b.WriteString(" ")
		b.WriteString(j.sql)
		args = append(args, j.args...)
	}
	b.WriteString(" WHERE ")
	b.WriteString(base.sql)
	args = append(args, base.args...)
	for _, w := range append(append([]sqlExpr{}, q.where...), extraWhere...) {
		b.WriteString(" AND ")
		b.WriteString(w.sql)
		args = append(args, w.args...)
	}
	if tail != "" {
		b.WriteString(" ")
		b.WriteString(tail)
	}
	return b.String(), args
}

// querySettings reads what a query needs from the project settings: the
// test account filters (when asked for) and the path cleaning rules.
func (s *SQLiteStore) querySettings(ctx context.Context, projectID string, filterTestAccounts bool) ([]store.PropertyFilter, string, error) {
	ps, err := s.GetProjectSettings(ctx, projectID)
	if err != nil {
		return nil, "", err
	}
	var filters []store.PropertyFilter
	if filterTestAccounts {
		filters = ps.TestAccountFilters
	}
	rules := "[]"
	if len(ps.PathCleaningRules) > 0 {
		b, _ := json.Marshal(ps.PathCleaningRules)
		rules = string(b)
	}
	return filters, rules, nil
}

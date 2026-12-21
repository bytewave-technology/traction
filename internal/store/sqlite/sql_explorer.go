package sqlite

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"strings"
	"time"

	sqlite "modernc.org/sqlite"

	"github.com/traction-analytics/traction/internal/store"
)

// The SQL explorer runs a member's query on its own connection. Each table a
// query may read is a TEMP VIEW over the real table, filtered to the project;
// temp names win over main ones, so `FROM events` reads the view. SQLite's
// authorizer then lets a query read a real table only through one of those
// views: `main.events`, `"main".events`, any other table, the schema and
// every write are refused while the statement is compiled, whatever the
// spelling.

// explorerTables are the tables the explorer exposes, with the columns each
// view keeps.
var explorerTables = []struct{ name, columns string }{
	{"events", "id, event_name, distinct_id, session_id, url, pathname, referrer, utm_source, utm_medium, utm_campaign, device_type, browser, os, country, properties_json, timestamp, group_0, group_1, group_2, group_3, group_4"},
	{"persons", "id, properties_json, first_seen_at, last_seen_at"},
	{"person_distinct_ids", "distinct_id, person_id, created_at"},
	{"group_type_mapping", "group_type, group_index"},
	{"groups", "group_type, group_key, properties_json, updated_at"},
	{"replays", "id, session_id, distinct_id, started_at, ended_at, duration_ms, events_count, has_errors"},
	{"error_issues", "id, fingerprint, type, title, culprit, status, release, first_seen_at, last_seen_at, occurrences"},
	{"error_events", "id, issue_id, message, distinct_id, session_id, url, browser, os, release, active_flags_json, timestamp"},
}

const explorerTimeout = 5 * time.Second

// explorerPolicy allows a SELECT that reads real tables only through the
// project's views.
func explorerPolicy(action sqlite.AuthorizerActionCode, arg1, arg2, database, view string) sqlite.AuthorizerReturnCode {
	switch action {
	case sqlite.AuthSelect, sqlite.AuthRecursive:
		return sqlite.AuthorizerOK
	case sqlite.AuthFunction:
		if strings.EqualFold(arg2, "load_extension") {
			return sqlite.AuthorizerDeny
		}
		return sqlite.AuthorizerOK
	case sqlite.AuthRead:
		// json_each and json_tree only read the JSON they are given.
		if arg1 == "json_each" || arg1 == "json_tree" {
			return sqlite.AuthorizerOK
		}
		// The query reads a view (temp), and the view reads its table (main).
		if (database == "temp" && isExplorerView(arg1)) || (database == "main" && isExplorerView(view)) {
			return sqlite.AuthorizerOK
		}
		return sqlite.AuthorizerDeny
	default:
		return sqlite.AuthorizerDeny
	}
}

func isExplorerView(name string) bool {
	for _, t := range explorerTables {
		if t.name == name {
			return true
		}
	}
	return false
}

func (s *SQLiteStore) ExecuteReadOnlySQL(ctx context.Context, projectID, query string, maxRows int) (*store.SQLQueryResult, error) {
	started := time.Now()
	q := strings.TrimRight(strings.TrimSpace(query), "; \t\r\n")
	if q == "" {
		return nil, fmt.Errorf("query is empty")
	}
	upper := strings.ToUpper(q)
	if !strings.HasPrefix(upper, "SELECT") && !strings.HasPrefix(upper, "WITH") {
		return nil, fmt.Errorf("only read-only SELECT queries are allowed")
	}
	if maxRows <= 0 || maxRows > 1000 {
		maxRows = 500
	}

	pool := s.explorerDB
	if pool == nil {
		pool = s.db
	}
	conn, err := pool.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer closeExplorerConn(conn)

	pid := strings.ReplaceAll(projectID, "'", "''")
	for _, t := range explorerTables {
		stmt := fmt.Sprintf(`CREATE TEMP VIEW %s AS SELECT %s FROM main.%s WHERE project_id = '%s'`, t.name, t.columns, t.name, pid)
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			return nil, fmt.Errorf("prepare explorer: %w", err)
		}
	}
	if err := setAuthorizer(conn, explorerPolicy); err != nil {
		return nil, err
	}

	qCtx, cancel := context.WithTimeout(ctx, explorerTimeout)
	defer cancel()
	rows, err := conn.QueryContext(qCtx, q)
	if err != nil {
		if strings.Contains(err.Error(), "authoriz") {
			names := make([]string, len(explorerTables))
			for i, t := range explorerTables {
				names[i] = t.name
			}
			return nil, fmt.Errorf("the query may only read %s", strings.Join(names, ", "))
		}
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
		for i, v := range raw {
			if b, ok := v.([]byte); ok {
				raw[i] = string(b)
			}
		}
		outRows = append(outRows, raw)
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

func setAuthorizer(conn *sql.Conn, fn sqlite.AuthorizerFn) error {
	return conn.Raw(func(driverConn any) error {
		r, ok := driverConn.(sqlite.AuthorizerRegisterer)
		if !ok {
			return fmt.Errorf("sqlite driver has no authorizer")
		}
		return r.RegisterAuthorizer(fn)
	})
}

// closeExplorerConn leaves the connection as it found it: the in-memory store
// has a single connection that everything else shares.
func closeExplorerConn(conn *sql.Conn) {
	ctx := context.Background()
	clean := setAuthorizer(conn, nil) == nil
	for _, t := range explorerTables {
		if !clean {
			break
		}
		if _, err := conn.ExecContext(ctx, "DROP VIEW IF EXISTS temp."+t.name); err != nil {
			clean = false
		}
	}
	if !clean {
		// A connection that could not be cleaned is thrown away, not pooled.
		_ = conn.Raw(func(any) error { return driver.ErrBadConn })
	}
	_ = conn.Close()
}

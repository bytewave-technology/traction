package sqlite

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

type migration struct {
	version int
	name    string
	fn      func(s *SQLiteStore) error
}

// migrations run in order, once each. Version 1 is the whole schema; add a
// new version for every later change and never edit an applied one.
var migrations = []migration{
	{version: 1, name: "schema", fn: func(s *SQLiteStore) error { return execStmts(s, schemaStatements) }},
	{version: 2, name: "event_groups_and_query_settings", fn: func(s *SQLiteStore) error {
		return execStmts(s, []string{
			`ALTER TABLE events ADD COLUMN group_0 TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE events ADD COLUMN group_1 TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE events ADD COLUMN group_2 TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE events ADD COLUMN group_3 TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE events ADD COLUMN group_4 TEXT NOT NULL DEFAULT ''`,
			`CREATE TABLE IF NOT EXISTS group_type_mapping (
				project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
				group_type TEXT NOT NULL,
				group_index INTEGER NOT NULL,
				created_at INTEGER NOT NULL,
				PRIMARY KEY (project_id, group_type),
				UNIQUE (project_id, group_index)
			)`,
			`ALTER TABLE project_settings ADD COLUMN test_account_filters_json TEXT NOT NULL DEFAULT '[]'`,
			`ALTER TABLE project_settings ADD COLUMN path_cleaning_json TEXT NOT NULL DEFAULT '[]'`,
		})
	}},
	{version: 3, name: "sample_projects", fn: func(s *SQLiteStore) error {
		return execStmts(s, []string{`ALTER TABLE projects ADD COLUMN is_demo INTEGER NOT NULL DEFAULT 0`})
	}},
	{version: 4, name: "project_calendar", fn: func(s *SQLiteStore) error {
		return execStmts(s, []string{
			`ALTER TABLE project_settings ADD COLUMN timezone TEXT NOT NULL DEFAULT 'UTC'`,
			`ALTER TABLE project_settings ADD COLUMN week_start TEXT NOT NULL DEFAULT 'monday'`,
		})
	}},
	{version: 5, name: "agent_access", fn: func(s *SQLiteStore) error { return execStmts(s, accessStatements) }},
}

func (s *SQLiteStore) migrate() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		name TEXT NOT NULL,
		applied_at INTEGER NOT NULL
	);`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}
	if err := s.convertPhasedSchema(); err != nil {
		return fmt.Errorf("convert phased schema: %w", err)
	}

	applied := map[int]bool{}
	rows, err := s.db.Query(`SELECT version FROM schema_migrations`)
	if err != nil {
		return fmt.Errorf("query schema_migrations: %w", err)
	}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return err
		}
		applied[v] = true
	}
	rows.Close()

	for _, m := range migrations {
		if applied[m.version] {
			continue
		}
		if err := m.fn(s); err != nil {
			return fmt.Errorf("migration %d (%s) failed: %w", m.version, m.name, err)
		}
		if _, err := s.db.Exec(
			`INSERT OR IGNORE INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)`,
			m.version, m.name, time.Now().UTC().UnixMilli(),
		); err != nil {
			return fmt.Errorf("record migration %d: %w", m.version, err)
		}
	}
	return nil
}

// convertPhasedSchema brings a database from the beta's phased migrations
// (six of them, with a second flags table) to the single schema: the richer
// flags table takes the name feature_flags, and the schema counts as
// applied. A database that never had them is left alone.
func (s *SQLiteStore) convertPhasedSchema() error {
	var phased int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = 1 AND name = 'baseline_v1'`).Scan(&phased); err != nil {
		return err
	}
	if phased == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, stmt := range []string{
		`DROP TABLE IF EXISTS feature_flags`,
		`ALTER TABLE feature_flags_v2 RENAME TO feature_flags`,
		`DROP INDEX IF EXISTS idx_flags_v2_project`,
		`CREATE INDEX IF NOT EXISTS idx_feature_flags_project ON feature_flags(project_id)`,
		`DELETE FROM schema_migrations`,
	} {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("%s: %w", stmt, err)
		}
	}
	if _, err := tx.Exec(`INSERT INTO schema_migrations (version, name, applied_at) VALUES (1, 'schema', ?)`, time.Now().UTC().UnixMilli()); err != nil {
		return err
	}
	return tx.Commit()
}

func execStmts(s *SQLiteStore, stmts []string) error {
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("exec SQL failed: %w\nSQL: %s", err, stmt)
		}
	}
	return nil
}

func newRandomKey(prefix string) string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

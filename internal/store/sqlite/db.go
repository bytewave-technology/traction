package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/traction-analytics/traction/internal/store"
)

func init() {
	store.Register("standalone", Open)
}

type SQLiteStore struct {
	db        *sql.DB
	replayDir string
}

func Open(dbPath, replayDir string) (*store.Bundle, error) {
	isMemory := dbPath == ":memory:" || strings.HasPrefix(dbPath, "file::memory:")
	if !isMemory {
		if dir := filepath.Dir(dbPath); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("create db dir: %w", err)
			}
		}
	}
	if replayDir != "" {
		if err := os.MkdirAll(replayDir, 0o755); err != nil {
			return nil, fmt.Errorf("create replay dir: %w", err)
		}
	}

	dsn := buildDSN(dbPath, isMemory)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	if isMemory {
		db.SetMaxOpenConns(1)
	} else {
		// WAL allows concurrent readers and serialized writers; keeping a bounded pool prevents busy thrashing.
		db.SetMaxOpenConns(4)
		db.SetMaxIdleConns(4)
	}

	pragmas := []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA synchronous=NORMAL;",
		"PRAGMA foreign_keys=ON;",
		"PRAGMA busy_timeout=5000;",
		"PRAGMA cache_size=-64000;",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("exec %s: %w", p, err)
		}
	}

	s := &SQLiteStore{
		db:        db,
		replayDir: replayDir,
	}

	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate sqlite: %w", err)
	}

	return &store.Bundle{
		Meta:    s,
		Events:  s,
		Replays: s,
		Ping: func(ctx context.Context) error {
			return db.PingContext(ctx)
		},
		Close: func() error {
			return db.Close()
		},
	}, nil
}

func buildDSN(dbPath string, isMemory bool) string {
	sep := "?"
	if strings.Contains(dbPath, "?") {
		sep = "&"
	}
	params := []string{
		"_pragma=foreign_keys(ON)",
		"_pragma=busy_timeout(5000)",
		"_pragma=synchronous(NORMAL)",
		"_pragma=cache_size(-64000)",
	}
	if !isMemory {
		params = append([]string{"_pragma=journal_mode(WAL)"}, params...)
	}
	return dbPath + sep + strings.Join(params, "&")
}

func (s *SQLiteStore) migrate() error {
	schema := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id TEXT PRIMARY KEY,
			email TEXT NOT NULL UNIQUE,
			name TEXT NOT NULL,
			password_hash TEXT NOT NULL,
			created_at INTEGER NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS sessions (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			expires_at INTEGER NOT NULL,
			created_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id);`,
		`CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions(expires_at);`,

		`CREATE TABLE IF NOT EXISTS organizations (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			slug TEXT NOT NULL UNIQUE,
			owner_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			plan_tier TEXT NOT NULL DEFAULT 'free',
			monthly_event_limit INTEGER NOT NULL DEFAULT 100000,
			monthly_replay_limit INTEGER NOT NULL DEFAULT 500,
			stripe_customer_id TEXT NOT NULL DEFAULT '',
			stripe_subscription_id TEXT NOT NULL DEFAULT '',
			subscription_status TEXT NOT NULL DEFAULT 'active',
			created_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_organizations_stripe_customer ON organizations(stripe_customer_id);`,

		`CREATE TABLE IF NOT EXISTS organization_members (
			organization_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
			user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			role TEXT NOT NULL CHECK(role IN ('owner', 'admin', 'member', 'viewer')),
			created_at INTEGER NOT NULL,
			PRIMARY KEY (organization_id, user_id)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_org_members_user ON organization_members(user_id);`,

		`CREATE TABLE IF NOT EXISTS projects (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
			name TEXT NOT NULL,
			public_write_key TEXT NOT NULL UNIQUE,
			secret_api_key TEXT NOT NULL UNIQUE,
			replay_enabled INTEGER NOT NULL DEFAULT 1,
			allowed_domains TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_projects_org ON projects(organization_id);`,

		`CREATE TABLE IF NOT EXISTS events (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			event_name TEXT NOT NULL,
			distinct_id TEXT NOT NULL,
			session_id TEXT NOT NULL DEFAULT '',
			url TEXT NOT NULL DEFAULT '',
			pathname TEXT NOT NULL DEFAULT '',
			referrer TEXT NOT NULL DEFAULT '',
			utm_source TEXT NOT NULL DEFAULT '',
			utm_medium TEXT NOT NULL DEFAULT '',
			utm_campaign TEXT NOT NULL DEFAULT '',
			device_type TEXT NOT NULL DEFAULT 'desktop',
			browser TEXT NOT NULL DEFAULT 'Unknown',
			os TEXT NOT NULL DEFAULT 'Unknown',
			country TEXT NOT NULL DEFAULT 'Unknown',
			properties_json TEXT NOT NULL DEFAULT '{}',
			timestamp INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_events_project_ts ON events(project_id, timestamp);`,
		`CREATE INDEX IF NOT EXISTS idx_events_project_name_ts ON events(project_id, event_name, timestamp);`,
		`CREATE INDEX IF NOT EXISTS idx_events_project_distinct_ts ON events(project_id, distinct_id, timestamp);`,

		`CREATE TABLE IF NOT EXISTS replays (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			session_id TEXT NOT NULL,
			distinct_id TEXT NOT NULL,
			started_at INTEGER NOT NULL,
			ended_at INTEGER NOT NULL,
			duration_ms INTEGER NOT NULL DEFAULT 0,
			events_count INTEGER NOT NULL DEFAULT 0,
			has_errors INTEGER NOT NULL DEFAULT 0,
			storage_path TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			UNIQUE(project_id, session_id)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_replays_project_started ON replays(project_id, started_at DESC);`,

		`CREATE TABLE IF NOT EXISTS feature_flags (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			key TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			enabled INTEGER NOT NULL DEFAULT 0,
			rollout_percentage INTEGER NOT NULL DEFAULT 100,
			rules_json TEXT NOT NULL DEFAULT '[]',
			updated_at INTEGER NOT NULL,
			created_at INTEGER NOT NULL,
			UNIQUE(project_id, key)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_feature_flags_project ON feature_flags(project_id);`,

		`CREATE TABLE IF NOT EXISTS usage_monthly (
			organization_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
			year_month TEXT NOT NULL,
			events_count INTEGER NOT NULL DEFAULT 0,
			replays_count INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (organization_id, year_month)
		);`,

		`CREATE TABLE IF NOT EXISTS managed_proxies (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
			domain TEXT NOT NULL UNIQUE,
			target_cname TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'waiting_for_dns',
			last_error TEXT NOT NULL DEFAULT '',
			verified_at INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_managed_proxies_org ON managed_proxies(organization_id);`,
		`CREATE INDEX IF NOT EXISTS idx_managed_proxies_domain ON managed_proxies(domain);`,
	}

	for _, stmt := range schema {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("migration statement failed: %w\nSQL: %s", err, stmt)
		}
	}
	return nil
}

func isUniqueConstraintErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") || strings.Contains(msg, "constraint failed: UNIQUE")
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

package sqlite

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

type migration struct {
	version int
	name    string
	fn      func(s *SQLiteStore) error
}

func (s *SQLiteStore) migrate() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		name TEXT NOT NULL,
		applied_at INTEGER NOT NULL
	);`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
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

	migrations := []migration{
		{version: 1, name: "baseline_v1", fn: migrateV1Baseline},
		{version: 2, name: "identity_persons_groups_cohorts", fn: migrateV2Identity},
		{version: 3, name: "flags_pro_environments_segments_revisions", fn: migrateV3FlagsPro},
		{version: 4, name: "experiments_namespaces_metrics", fn: migrateV4Experiments},
		{version: 5, name: "analytics_v2_actions_dashboards_insights", fn: migrateV5AnalyticsV2},
		{version: 6, name: "observability_errors_sourcemaps_surveys_webhooks", fn: migrateV6Observability},
	}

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

	// Ensure existing projects/legacy flags always have default environments & v2 records synced.
	return s.backfillEnvironmentsAndFlags()
}

func execStmts(s *SQLiteStore, stmts []string) error {
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("exec SQL failed: %w\nSQL: %s", err, stmt)
		}
	}
	return nil
}

func migrateV1Baseline(s *SQLiteStore) error {
	return execStmts(s, []string{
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
	})
}

func migrateV2Identity(s *SQLiteStore) error {
	return execStmts(s, []string{
		`CREATE TABLE IF NOT EXISTS persons (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			properties_json TEXT NOT NULL DEFAULT '{}',
			first_seen_at INTEGER NOT NULL,
			last_seen_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_persons_project_last ON persons(project_id, last_seen_at DESC);`,

		`CREATE TABLE IF NOT EXISTS person_distinct_ids (
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			distinct_id TEXT NOT NULL,
			person_id TEXT NOT NULL REFERENCES persons(id) ON DELETE CASCADE,
			created_at INTEGER NOT NULL,
			PRIMARY KEY (project_id, distinct_id)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_person_distinct_person ON person_distinct_ids(person_id);`,

		`CREATE TABLE IF NOT EXISTS groups (
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			group_type TEXT NOT NULL,
			group_key TEXT NOT NULL,
			properties_json TEXT NOT NULL DEFAULT '{}',
			updated_at INTEGER NOT NULL,
			PRIMARY KEY (project_id, group_type, group_key)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_groups_project_type ON groups(project_id, group_type);`,

		`CREATE TABLE IF NOT EXISTS cohorts (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			definition_json TEXT NOT NULL DEFAULT '{"match":"all","conditions":[]}',
			updated_at INTEGER NOT NULL,
			created_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_cohorts_project ON cohorts(project_id);`,

		`CREATE TABLE IF NOT EXISTS project_settings (
			project_id TEXT PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
			persistence_mode TEXT NOT NULL DEFAULT 'cookieless',
			ignored_ips TEXT NOT NULL DEFAULT '',
			autocapture INTEGER NOT NULL DEFAULT 0,
			replay_sample_rate REAL NOT NULL DEFAULT 1.0,
			replay_errors_only INTEGER NOT NULL DEFAULT 0,
			mask_text_selectors TEXT NOT NULL DEFAULT '',
			block_selectors TEXT NOT NULL DEFAULT '',
			capture_console INTEGER NOT NULL DEFAULT 1,
			capture_network INTEGER NOT NULL DEFAULT 1,
			retention_days INTEGER NOT NULL DEFAULT 180
		);`,

		`CREATE INDEX IF NOT EXISTS idx_events_project_session ON events(project_id, session_id, timestamp);`,
	})
}

func migrateV3FlagsPro(s *SQLiteStore) error {
	return execStmts(s, []string{
		`CREATE TABLE IF NOT EXISTS environments (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			key TEXT NOT NULL,
			name TEXT NOT NULL,
			public_write_key TEXT NOT NULL UNIQUE,
			secret_api_key TEXT NOT NULL UNIQUE,
			is_default INTEGER NOT NULL DEFAULT 0,
			sort_order INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL,
			UNIQUE(project_id, key)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_environments_project ON environments(project_id);`,

		`CREATE TABLE IF NOT EXISTS feature_flags_v2 (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			key TEXT NOT NULL,
			name TEXT NOT NULL DEFAULT '',
			description TEXT NOT NULL DEFAULT '',
			type TEXT NOT NULL DEFAULT 'boolean',
			tags_json TEXT NOT NULL DEFAULT '[]',
			owner TEXT NOT NULL DEFAULT '',
			is_kill_switch INTEGER NOT NULL DEFAULT 0,
			temporary INTEGER NOT NULL DEFAULT 0,
			expires_at INTEGER NOT NULL DEFAULT 0,
			archived_at INTEGER NOT NULL DEFAULT 0,
			salt TEXT NOT NULL DEFAULT '',
			hash_attribute TEXT NOT NULL DEFAULT 'distinct_id',
			namespace_id TEXT NOT NULL DEFAULT '',
			variants_json TEXT NOT NULL DEFAULT '[]',
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			UNIQUE(project_id, key)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_flags_v2_project ON feature_flags_v2(project_id);`,

		`CREATE TABLE IF NOT EXISTS feature_flag_configs (
			id TEXT PRIMARY KEY,
			flag_id TEXT NOT NULL REFERENCES feature_flags_v2(id) ON DELETE CASCADE,
			environment_id TEXT NOT NULL REFERENCES environments(id) ON DELETE CASCADE,
			enabled INTEGER NOT NULL DEFAULT 0,
			default_variant_key TEXT NOT NULL DEFAULT 'true',
			off_variant_key TEXT NOT NULL DEFAULT 'false',
			default_weights_json TEXT NOT NULL DEFAULT '{}',
			rollout_bps INTEGER NOT NULL DEFAULT 10000,
			rules_json TEXT NOT NULL DEFAULT '[]',
			overrides_json TEXT NOT NULL DEFAULT '[]',
			prerequisites_json TEXT NOT NULL DEFAULT '[]',
			schedule_json TEXT NOT NULL DEFAULT '[]',
			version INTEGER NOT NULL DEFAULT 1,
			updated_by TEXT NOT NULL DEFAULT '',
			updated_at INTEGER NOT NULL,
			UNIQUE(flag_id, environment_id)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_flag_configs_env ON feature_flag_configs(environment_id);`,

		`CREATE TABLE IF NOT EXISTS feature_flag_segments (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			key TEXT NOT NULL,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			conditions_json TEXT NOT NULL DEFAULT '[]',
			or_groups_json TEXT NOT NULL DEFAULT '[]',
			included_ids_json TEXT NOT NULL DEFAULT '[]',
			excluded_ids_json TEXT NOT NULL DEFAULT '[]',
			updated_at INTEGER NOT NULL,
			created_at INTEGER NOT NULL,
			UNIQUE(project_id, key)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_flag_segments_project ON feature_flag_segments(project_id);`,

		`CREATE TABLE IF NOT EXISTS feature_flag_revisions (
			id TEXT PRIMARY KEY,
			flag_id TEXT NOT NULL REFERENCES feature_flags_v2(id) ON DELETE CASCADE,
			environment_id TEXT NOT NULL REFERENCES environments(id) ON DELETE CASCADE,
			version INTEGER NOT NULL,
			snapshot_json TEXT NOT NULL,
			actor_id TEXT NOT NULL DEFAULT '',
			reason TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_flag_revisions_flag_env ON feature_flag_revisions(flag_id, environment_id, version DESC);`,
	})
}

func migrateV4Experiments(s *SQLiteStore) error {
	return execStmts(s, []string{
		`CREATE TABLE IF NOT EXISTS experiment_namespaces (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			key TEXT NOT NULL,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL,
			UNIQUE(project_id, key)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_namespaces_project ON experiment_namespaces(project_id);`,

		`CREATE TABLE IF NOT EXISTS metrics (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			type TEXT NOT NULL DEFAULT 'binomial',
			event_name TEXT NOT NULL DEFAULT '',
			denominator_event TEXT NOT NULL DEFAULT '',
			property_name TEXT NOT NULL DEFAULT '',
			funnel_steps_json TEXT NOT NULL DEFAULT '[]',
			window_hours INTEGER NOT NULL DEFAULT 168,
			direction TEXT NOT NULL DEFAULT 'increase_is_good',
			is_guardrail INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_metrics_project ON metrics(project_id);`,

		`CREATE TABLE IF NOT EXISTS experiments (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			environment_id TEXT NOT NULL REFERENCES environments(id) ON DELETE CASCADE,
			flag_id TEXT NOT NULL REFERENCES feature_flags_v2(id) ON DELETE CASCADE,
			name TEXT NOT NULL,
			hypothesis TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'draft',
			salt TEXT NOT NULL DEFAULT '',
			hash_attribute TEXT NOT NULL DEFAULT 'distinct_id',
			namespace_id TEXT NOT NULL DEFAULT '',
			namespace_start_bps INTEGER NOT NULL DEFAULT 0,
			namespace_end_bps INTEGER NOT NULL DEFAULT 10000,
			traffic_allocation_bps INTEGER NOT NULL DEFAULT 10000,
			variants_json TEXT NOT NULL DEFAULT '[]',
			metrics_json TEXT NOT NULL DEFAULT '[]',
			min_sample_size INTEGER NOT NULL DEFAULT 100,
			min_days INTEGER NOT NULL DEFAULT 7,
			significance_level REAL NOT NULL DEFAULT 0.05,
			auto_stop_on_guardrail INTEGER NOT NULL DEFAULT 0,
			winner_variant TEXT NOT NULL DEFAULT '',
			started_at INTEGER NOT NULL DEFAULT 0,
			ended_at INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_experiments_project ON experiments(project_id);`,
		`CREATE INDEX IF NOT EXISTS idx_experiments_flag ON experiments(flag_id);`,
	})
}

func migrateV5AnalyticsV2(s *SQLiteStore) error {
	return execStmts(s, []string{
		`CREATE TABLE IF NOT EXISTS actions (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			steps_json TEXT NOT NULL DEFAULT '[]',
			updated_at INTEGER NOT NULL,
			created_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_actions_project ON actions(project_id);`,

		`CREATE TABLE IF NOT EXISTS event_metadata (
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			event_name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			tags_json TEXT NOT NULL DEFAULT '[]',
			verified INTEGER NOT NULL DEFAULT 0,
			hidden INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (project_id, event_name)
		);`,

		`CREATE TABLE IF NOT EXISTS dashboards (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			pinned INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_dashboards_project ON dashboards(project_id);`,

		`CREATE TABLE IF NOT EXISTS insights (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			dashboard_id TEXT NOT NULL DEFAULT '',
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			kind TEXT NOT NULL DEFAULT 'trends',
			query_config_json TEXT NOT NULL DEFAULT '{}',
			col_span INTEGER NOT NULL DEFAULT 1,
			sort_order INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_insights_project ON insights(project_id);`,
		`CREATE INDEX IF NOT EXISTS idx_insights_dashboard ON insights(dashboard_id);`,
	})
}

func migrateV6Observability(s *SQLiteStore) error {
	return execStmts(s, []string{
		`CREATE TABLE IF NOT EXISTS error_issues (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			fingerprint TEXT NOT NULL,
			type TEXT NOT NULL DEFAULT 'Error',
			title TEXT NOT NULL,
			culprit TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'open',
			release TEXT NOT NULL DEFAULT '',
			first_seen_at INTEGER NOT NULL,
			last_seen_at INTEGER NOT NULL,
			occurrences INTEGER NOT NULL DEFAULT 1,
			UNIQUE(project_id, fingerprint)
		);`,
		`CREATE INDEX IF NOT EXISTS idx_error_issues_project_last ON error_issues(project_id, last_seen_at DESC);`,

		`CREATE TABLE IF NOT EXISTS error_events (
			id TEXT PRIMARY KEY,
			issue_id TEXT NOT NULL REFERENCES error_issues(id) ON DELETE CASCADE,
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			message TEXT NOT NULL,
			stack_trace TEXT NOT NULL DEFAULT '',
			frames_json TEXT NOT NULL DEFAULT '[]',
			distinct_id TEXT NOT NULL DEFAULT '',
			session_id TEXT NOT NULL DEFAULT '',
			replay_id TEXT NOT NULL DEFAULT '',
			url TEXT NOT NULL DEFAULT '',
			browser TEXT NOT NULL DEFAULT 'Unknown',
			os TEXT NOT NULL DEFAULT 'Unknown',
			release TEXT NOT NULL DEFAULT '',
			active_flags_json TEXT NOT NULL DEFAULT '{}',
			context_json TEXT NOT NULL DEFAULT '{}',
			timestamp INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_error_events_issue ON error_events(issue_id, timestamp DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_error_events_project_ts ON error_events(project_id, timestamp DESC);`,

		`CREATE TABLE IF NOT EXISTS source_maps (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			release TEXT NOT NULL,
			filename TEXT NOT NULL,
			storage_path TEXT NOT NULL,
			size_bytes INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL,
			UNIQUE(project_id, release, filename)
		);`,

		`CREATE TABLE IF NOT EXISTS surveys (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			active INTEGER NOT NULL DEFAULT 1,
			questions_json TEXT NOT NULL DEFAULT '[]',
			targeting_json TEXT NOT NULL DEFAULT '{}',
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_surveys_project ON surveys(project_id);`,

		`CREATE TABLE IF NOT EXISTS survey_responses (
			id TEXT PRIMARY KEY,
			survey_id TEXT NOT NULL REFERENCES surveys(id) ON DELETE CASCADE,
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			distinct_id TEXT NOT NULL DEFAULT '',
			session_id TEXT NOT NULL DEFAULT '',
			answers_json TEXT NOT NULL DEFAULT '{}',
			active_flags_json TEXT NOT NULL DEFAULT '{}',
			url TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_survey_responses_survey ON survey_responses(survey_id, created_at DESC);`,

		`CREATE TABLE IF NOT EXISTS webhooks (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			name TEXT NOT NULL,
			url TEXT NOT NULL,
			secret TEXT NOT NULL DEFAULT '',
			format TEXT NOT NULL DEFAULT 'json',
			events_json TEXT NOT NULL DEFAULT '[]',
			enabled INTEGER NOT NULL DEFAULT 1,
			last_status INTEGER NOT NULL DEFAULT 0,
			last_error TEXT NOT NULL DEFAULT '',
			last_fired_at INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_webhooks_project ON webhooks(project_id);`,
	})
}

func (s *SQLiteStore) backfillEnvironmentsAndFlags() error {
	rows, err := s.db.Query(`SELECT id, public_write_key, secret_api_key, created_at FROM projects`)
	if err != nil {
		return err
	}
	type projRow struct {
		id, pub, sec string
		created      int64
	}
	var projects []projRow
	for rows.Next() {
		var p projRow
		if err := rows.Scan(&p.id, &p.pub, &p.sec, &p.created); err != nil {
			rows.Close()
			return err
		}
		projects = append(projects, p)
	}
	rows.Close()

	for _, p := range projects {
		var count int
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM environments WHERE project_id = ?`, p.id).Scan(&count)
		if count == 0 {
			defaults := []struct {
				key, name string
				isDef     int
				order     int
				pub, sec  string
			}{
				{"production", "Production", 1, 0, p.pub, p.sec},
				{"staging", "Staging", 0, 1, newRandomKey("pk_stg"), newRandomKey("sk_stg")},
				{"development", "Development", 0, 2, newRandomKey("pk_dev"), newRandomKey("sk_dev")},
			}
			for _, d := range defaults {
				_, _ = s.db.Exec(
					`INSERT OR IGNORE INTO environments (id, project_id, key, name, public_write_key, secret_api_key, is_default, sort_order, created_at)
					 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					"env_"+randomHex(8), p.id, d.key, d.name, d.pub, d.sec, d.isDef, d.order, p.created,
				)
			}
		}
	}

	// Copy any legacy feature_flags rows into feature_flags_v2 + production config if missing.
	fRows, err := s.db.Query(`SELECT id, project_id, key, description, enabled, rollout_percentage, rules_json, updated_at, created_at FROM feature_flags`)
	if err != nil {
		return err
	}
	type legacyFlag struct {
		id, projectID, key, desc, rulesJSON string
		enabled, rollout                    int
		updated, created                    int64
	}
	var legacy []legacyFlag
	for fRows.Next() {
		var f legacyFlag
		if err := fRows.Scan(&f.id, &f.projectID, &f.key, &f.desc, &f.enabled, &f.rollout, &f.rulesJSON, &f.updated, &f.created); err != nil {
			fRows.Close()
			return err
		}
		legacy = append(legacy, f)
	}
	fRows.Close()

	for _, lf := range legacy {
		var exists int
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM feature_flags_v2 WHERE project_id = ? AND key = ?`, lf.projectID, lf.key).Scan(&exists)
		if exists > 0 {
			continue
		}
		var prodEnvID string
		_ = s.db.QueryRow(`SELECT id FROM environments WHERE project_id = ? AND is_default = 1 LIMIT 1`, lf.projectID).Scan(&prodEnvID)
		if prodEnvID == "" {
			continue
		}

		variants := `[{"key":"false","name":"Off","value":false},{"key":"true","name":"On","value":true}]`
		_, err := s.db.Exec(
			`INSERT OR IGNORE INTO feature_flags_v2
			 (id, project_id, key, name, description, type, salt, hash_attribute, variants_json, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, 'boolean', ?, 'distinct_id', ?, ?, ?)`,
			lf.id, lf.projectID, lf.key, lf.key, lf.desc, randomHex(6), variants, lf.created, lf.updated,
		)
		if err != nil {
			continue
		}

		// Convert legacy flat rules into v2 FlagRuleGroup entries.
		type oldRule struct {
			Property string `json:"property"`
			Operator string `json:"operator"`
			Value    string `json:"value"`
		}
		var oldRules []oldRule
		_ = json.Unmarshal([]byte(lf.rulesJSON), &oldRules)
		v2Rules := "[]"
		if len(oldRules) > 0 {
			conds := make([]map[string]any, 0, len(oldRules))
			for _, r := range oldRules {
				conds = append(conds, map[string]any{
					"property": r.Property,
					"operator": r.Operator,
					"value":    r.Value,
				})
			}
			grp := []map[string]any{{
				"id":          "rule_legacy",
				"description": "Migrated rule",
				"conditions":  conds,
				"variant_key": "true",
				"rollout_bps": lf.rollout * 100,
			}}
			if b, err := json.Marshal(grp); err == nil {
				v2Rules = string(b)
			}
		}

		defaultVar := "true"
		rolloutBps := lf.rollout * 100
		if len(oldRules) > 0 {
			defaultVar = "false"
			rolloutBps = 0
		}
		_, _ = s.db.Exec(
			`INSERT OR IGNORE INTO feature_flag_configs
			 (id, flag_id, environment_id, enabled, default_variant_key, off_variant_key, default_weights_json, rollout_bps, rules_json, version, updated_at)
			 VALUES (?, ?, ?, ?, ?, 'false', '{}', ?, ?, 1, ?)`,
			"fcfg_"+randomHex(8), lf.id, prodEnvID, lf.enabled, defaultVar, rolloutBps, v2Rules, lf.updated,
		)
	}
	return nil
}

func newRandomKey(prefix string) string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

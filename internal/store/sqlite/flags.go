package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

// --- Environments ---

func (s *SQLiteStore) ListEnvironments(ctx context.Context, projectID string) ([]store.Environment, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, key, name, public_write_key, secret_api_key, is_default, sort_order, created_at
		 FROM environments WHERE project_id = ? ORDER BY sort_order ASC, created_at ASC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	envs := make([]store.Environment, 0)
	for rows.Next() {
		var e store.Environment
		var isDef int
		var createdMs int64
		if err := rows.Scan(&e.ID, &e.ProjectID, &e.Key, &e.Name, &e.PublicWriteKey, &e.SecretAPIKey, &isDef, &e.SortOrder, &createdMs); err != nil {
			return nil, err
		}
		e.IsDefault = isDef != 0
		e.CreatedAt = time.UnixMilli(createdMs).UTC()
		envs = append(envs, e)
	}
	return envs, rows.Err()
}

func (s *SQLiteStore) GetEnvironment(ctx context.Context, projectID, envID string) (*store.Environment, error) {
	var e store.Environment
	var isDef int
	var createdMs int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, project_id, key, name, public_write_key, secret_api_key, is_default, sort_order, created_at
		 FROM environments WHERE project_id = ? AND id = ?`,
		projectID, envID,
	).Scan(&e.ID, &e.ProjectID, &e.Key, &e.Name, &e.PublicWriteKey, &e.SecretAPIKey, &isDef, &e.SortOrder, &createdMs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	e.IsDefault = isDef != 0
	e.CreatedAt = time.UnixMilli(createdMs).UTC()
	return &e, nil
}

func (s *SQLiteStore) GetEnvironmentByKey(ctx context.Context, projectID, key string) (*store.Environment, error) {
	var e store.Environment
	var isDef int
	var createdMs int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, project_id, key, name, public_write_key, secret_api_key, is_default, sort_order, created_at
		 FROM environments WHERE project_id = ? AND key = ?`,
		projectID, strings.ToLower(strings.TrimSpace(key)),
	).Scan(&e.ID, &e.ProjectID, &e.Key, &e.Name, &e.PublicWriteKey, &e.SecretAPIKey, &isDef, &e.SortOrder, &createdMs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	e.IsDefault = isDef != 0
	e.CreatedAt = time.UnixMilli(createdMs).UTC()
	return &e, nil
}

func (s *SQLiteStore) CreateEnvironment(ctx context.Context, env *store.Environment) error {
	env.Key = strings.ToLower(strings.TrimSpace(env.Key))
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO environments (id, project_id, key, name, public_write_key, secret_api_key, is_default, sort_order, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		env.ID, env.ProjectID, env.Key, env.Name, env.PublicWriteKey, env.SecretAPIKey,
		boolToInt(env.IsDefault), env.SortOrder, env.CreatedAt.UTC().UnixMilli(),
	)
	if isUniqueConstraintErr(err) {
		return store.ErrConflict
	}
	return err
}

func (s *SQLiteStore) RotateEnvironmentKeys(ctx context.Context, projectID, envID, pubKey, secKey string) (*store.Environment, error) {
	env, err := s.GetEnvironment(ctx, projectID, envID)
	if err != nil {
		return nil, err
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE environments SET public_write_key = ?, secret_api_key = ? WHERE project_id = ? AND id = ?`,
		pubKey, secKey, projectID, envID,
	); err != nil {
		return nil, err
	}
	if env.IsDefault {
		_, _ = s.db.ExecContext(ctx,
			`UPDATE projects SET public_write_key = ?, secret_api_key = ? WHERE id = ?`,
			pubKey, secKey, projectID,
		)
	}
	env.PublicWriteKey = pubKey
	env.SecretAPIKey = secKey
	return env, nil
}

// ResolveAPIKey finds the environment a key belongs to (the default
// environment holds the project's own keys) and whether it is the secret
// (sk_*) or the public (pk_*) one.
func (s *SQLiteStore) ResolveAPIKey(ctx context.Context, apiKey string) (*store.APIKeyContext, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, store.ErrNotFound
	}

	var e store.Environment
	var isDef int
	var createdMs int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, project_id, key, name, public_write_key, secret_api_key, is_default, sort_order, created_at
		 FROM environments WHERE public_write_key = ? OR secret_api_key = ?`,
		apiKey, apiKey,
	).Scan(&e.ID, &e.ProjectID, &e.Key, &e.Name, &e.PublicWriteKey, &e.SecretAPIKey, &isDef, &e.SortOrder, &createdMs)

	if err == nil {
		e.IsDefault = isDef != 0
		e.CreatedAt = time.UnixMilli(createdMs).UTC()
		proj, pErr := s.GetProject(ctx, e.ProjectID)
		if pErr != nil {
			return nil, pErr
		}
		return &store.APIKeyContext{
			Project:     proj,
			Environment: &e,
			IsSecret:    apiKey == e.SecretAPIKey,
			Key:         apiKey,
		}, nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	return nil, err
}

// --- Feature Flags ---

func (s *SQLiteStore) ListFlags(ctx context.Context, projectID, envID string, includeArchived bool) ([]store.FeatureFlag, error) {
	if envID == "" {
		if envs, err := s.ListEnvironments(ctx, projectID); err == nil && len(envs) > 0 {
			envID = envs[0].ID
		}
	}
	where := `WHERE project_id = ?`
	if !includeArchived {
		where += ` AND archived_at = 0`
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, key, name, description, type, tags_json, owner,
		        is_kill_switch, temporary, expires_at, archived_at, salt, hash_attribute, namespace_id,
		        variants_json, created_at, updated_at
		 FROM feature_flags `+where+` ORDER BY created_at DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	flags := make([]store.FeatureFlag, 0)
	for rows.Next() {
		f, err := scanFlagRow(rows)
		if err != nil {
			return nil, err
		}
		flags = append(flags, f)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Load configs for target env.
	cfgMap := map[string]*store.FlagConfig{}
	if envID != "" {
		cRows, err := s.db.QueryContext(ctx,
			`SELECT id, flag_id, environment_id, enabled, default_variant_key, off_variant_key,
			        default_weights_json, rollout_bps, rules_json, overrides_json, prerequisites_json,
			        schedule_json, version, updated_by, updated_at
			 FROM feature_flag_configs WHERE environment_id = ?`,
			envID,
		)
		if err == nil {
			for cRows.Next() {
				if cfg, err := scanFlagConfigRow(cRows); err == nil {
					cfgMap[cfg.FlagID] = cfg
				}
			}
			cRows.Close()
		}
	}

	// Compute 7d evaluation counts and last seen for stale detection.
	sevenDaysAgo := time.Now().UTC().AddDate(0, 0, -7).UnixMilli()
	thirtyDaysAgo := time.Now().UTC().AddDate(0, 0, -30)
	evalStats := map[string]struct {
		cnt  int64
		last time.Time
	}{}
	stRows, err := s.db.QueryContext(ctx,
		`SELECT json_extract(properties_json, '$.$feature_flag') AS fk, COUNT(*), MAX(timestamp)
		 FROM events
		 WHERE project_id = ? AND event_name = '$feature_flag_called' AND timestamp >= ?
		 GROUP BY fk`,
		projectID, sevenDaysAgo,
	)
	if err == nil {
		for stRows.Next() {
			var fk sql.NullString
			var cnt int64
			var lastMs sql.NullInt64
			if err := stRows.Scan(&fk, &cnt, &lastMs); err == nil && fk.Valid {
				var t time.Time
				if lastMs.Valid && lastMs.Int64 > 0 {
					t = time.UnixMilli(lastMs.Int64).UTC()
				}
				evalStats[fk.String] = struct {
					cnt  int64
					last time.Time
				}{cnt: cnt, last: t}
			}
		}
		stRows.Close()
	}

	for i := range flags {
		f := &flags[i]
		if cfg, ok := cfgMap[f.ID]; ok {
			f.Config = cfg
		} else if envID != "" {
			f.Config = defaultFlagConfig(f, envID)
		}
		if st, ok := evalStats[f.Key]; ok {
			f.EvalCount7d = st.cnt
			if !st.last.IsZero() {
				lt := st.last
				f.LastEvalAt = &lt
			}
		}
		// Mark temporary flags past expiration or untouched for 30+ days at 0%/100% as stale.
		if f.ExpiresAt != nil && f.ExpiresAt.Before(time.Now().UTC()) {
			f.IsStale = true
		} else if f.Temporary && f.UpdatedAt.Before(thirtyDaysAgo) && f.EvalCount7d == 0 {
			f.IsStale = true
		} else if f.Config != nil && !f.IsKillSwitch && f.Config.UpdatedAt.Before(thirtyDaysAgo) &&
			(f.Config.RolloutBps == 10000 || f.Config.RolloutBps == 0 || !f.Config.Enabled) &&
			len(f.Config.Rules) == 0 {
			f.IsStale = true
		}
	}
	return flags, nil
}

func (s *SQLiteStore) GetFlag(ctx context.Context, projectID, flagID, envID string) (*store.FeatureFlag, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, project_id, key, name, description, type, tags_json, owner,
		        is_kill_switch, temporary, expires_at, archived_at, salt, hash_attribute, namespace_id,
		        variants_json, created_at, updated_at
		 FROM feature_flags WHERE project_id = ? AND id = ?`,
		projectID, flagID,
	)
	f, err := scanFlagSingle(row)
	if err != nil {
		return nil, err
	}
	if envID != "" {
		cfg, cErr := s.getFlagConfig(ctx, f.ID, envID)
		if errors.Is(cErr, store.ErrNotFound) {
			f.Config = defaultFlagConfig(f, envID)
		} else if cErr == nil {
			f.Config = cfg
		}
	}
	return f, nil
}

func (s *SQLiteStore) GetFlagByKey(ctx context.Context, projectID, flagKey, envID string) (*store.FeatureFlag, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, project_id, key, name, description, type, tags_json, owner,
		        is_kill_switch, temporary, expires_at, archived_at, salt, hash_attribute, namespace_id,
		        variants_json, created_at, updated_at
		 FROM feature_flags WHERE project_id = ? AND key = ?`,
		projectID, flagKey,
	)
	f, err := scanFlagSingle(row)
	if err != nil {
		return nil, err
	}
	if envID != "" {
		cfg, cErr := s.getFlagConfig(ctx, f.ID, envID)
		if errors.Is(cErr, store.ErrNotFound) {
			f.Config = defaultFlagConfig(f, envID)
		} else if cErr == nil {
			f.Config = cfg
		}
	}
	return f, nil
}

func (s *SQLiteStore) CreateFlag(ctx context.Context, flag *store.FeatureFlag, cfg *store.FlagConfig, actorID, reason string) error {
	now := time.Now().UTC()
	if flag.CreatedAt.IsZero() {
		flag.CreatedAt = now
	}
	if flag.UpdatedAt.IsZero() {
		flag.UpdatedAt = now
	}
	if flag.Type == "" {
		flag.Type = store.FlagTypeBoolean
	}
	if flag.Salt == "" {
		flag.Salt = randomHex(6)
	}
	if flag.HashAttribute == "" {
		flag.HashAttribute = "distinct_id"
	}
	if len(flag.Variants) == 0 {
		flag.Variants = defaultVariantsForType(flag.Type)
	}

	tagsJSON := marshalJSON(flag.Tags, "[]")
	variantsJSON := marshalJSON(flag.Variants, "[]")
	var expMs, archMs int64
	if flag.ExpiresAt != nil {
		expMs = flag.ExpiresAt.UTC().UnixMilli()
	}
	if flag.ArchivedAt != nil {
		archMs = flag.ArchivedAt.UTC().UnixMilli()
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx,
		`INSERT INTO feature_flags
		 (id, project_id, key, name, description, type, tags_json, owner, is_kill_switch, temporary,
		  expires_at, archived_at, salt, hash_attribute, namespace_id, variants_json, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		flag.ID, flag.ProjectID, flag.Key, flag.Name, flag.Description, flag.Type, tagsJSON, flag.Owner,
		boolToInt(flag.IsKillSwitch), boolToInt(flag.Temporary), expMs, archMs,
		flag.Salt, flag.HashAttribute, flag.NamespaceID, variantsJSON,
		flag.CreatedAt.UTC().UnixMilli(), flag.UpdatedAt.UTC().UnixMilli(),
	)
	if isUniqueConstraintErr(err) {
		return store.ErrConflict
	}
	if err != nil {
		return err
	}

	// Provision config rows for all environments of this project.
	envRows, err := tx.QueryContext(ctx, `SELECT id FROM environments WHERE project_id = ?`, flag.ProjectID)
	if err != nil {
		return err
	}
	var envIDs []string
	for envRows.Next() {
		var eid string
		if err := envRows.Scan(&eid); err == nil {
			envIDs = append(envIDs, eid)
		}
	}
	envRows.Close()

	for _, eid := range envIDs {
		c := defaultFlagConfig(flag, eid)
		if cfg != nil && (cfg.EnvironmentID == eid || cfg.EnvironmentID == "") {
			c.Enabled = cfg.Enabled
			if cfg.DefaultVariantKey != "" {
				c.DefaultVariantKey = cfg.DefaultVariantKey
			}
			if cfg.OffVariantKey != "" {
				c.OffVariantKey = cfg.OffVariantKey
			}
			if len(cfg.DefaultWeights) > 0 {
				c.DefaultWeights = cfg.DefaultWeights
			}
			c.RolloutBps = cfg.RolloutBps
			c.Rules = cfg.Rules
			c.Overrides = cfg.Overrides
			c.Prerequisites = cfg.Prerequisites
			c.Schedule = cfg.Schedule
			// When creating without explicit envID, enable only the requested/default config to keep prod safe if needed.
			if cfg.EnvironmentID == "" && eid != envIDs[0] {
				c.Enabled = cfg.Enabled
			}
		}
		c.ID = "fcfg_" + randomHex(8)
		c.FlagID = flag.ID
		c.EnvironmentID = eid
		c.Version = 1
		c.UpdatedBy = actorID
		c.UpdatedAt = now

		if err := insertFlagConfigTx(ctx, tx, c); err != nil {
			return err
		}
		if err := insertFlagRevisionTx(ctx, tx, c, actorID, firstNonEmpty(reason, "Flag created")); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (s *SQLiteStore) UpdateFlagMeta(ctx context.Context, flag *store.FeatureFlag) error {
	now := time.Now().UTC()
	var expMs, archMs int64
	if flag.ExpiresAt != nil {
		expMs = flag.ExpiresAt.UTC().UnixMilli()
	}
	if flag.ArchivedAt != nil {
		archMs = flag.ArchivedAt.UTC().UnixMilli()
	}
	if flag.HashAttribute == "" {
		flag.HashAttribute = "distinct_id"
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE feature_flags
		 SET name = ?, description = ?, tags_json = ?, owner = ?, is_kill_switch = ?, temporary = ?,
		     expires_at = ?, archived_at = ?, salt = ?, hash_attribute = ?, namespace_id = ?, variants_json = ?, updated_at = ?
		 WHERE project_id = ? AND id = ?`,
		flag.Name, flag.Description, marshalJSON(flag.Tags, "[]"), flag.Owner,
		boolToInt(flag.IsKillSwitch), boolToInt(flag.Temporary), expMs, archMs,
		flag.Salt, flag.HashAttribute, flag.NamespaceID, marshalJSON(flag.Variants, "[]"),
		now.UnixMilli(), flag.ProjectID, flag.ID,
	)
	if isUniqueConstraintErr(err) {
		return store.ErrConflict
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	flag.UpdatedAt = now
	return nil
}

func (s *SQLiteStore) UpdateFlagConfig(ctx context.Context, projectID, flagID, envID string, cfg *store.FlagConfig, actorID, reason string) (*store.FlagConfig, error) {
	// Ensure flag & env exist and belong to projectID.
	f, err := s.GetFlag(ctx, projectID, flagID, "")
	if err != nil {
		return nil, err
	}
	if _, err := s.GetEnvironment(ctx, projectID, envID); err != nil {
		return nil, err
	}

	cur, err := s.getFlagConfig(ctx, flagID, envID)
	nextVersion := 1
	cfgID := "fcfg_" + randomHex(8)
	if err == nil {
		nextVersion = cur.Version + 1
		cfgID = cur.ID
	}

	now := time.Now().UTC()
	cfg.ID = cfgID
	cfg.FlagID = f.ID
	cfg.EnvironmentID = envID
	cfg.Version = nextVersion
	cfg.UpdatedBy = actorID
	cfg.UpdatedAt = now
	if cfg.DefaultVariantKey == "" && len(f.Variants) > 0 {
		cfg.DefaultVariantKey = f.Variants[len(f.Variants)-1].Key
	}
	if cfg.OffVariantKey == "" && len(f.Variants) > 0 {
		cfg.OffVariantKey = f.Variants[0].Key
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	if err := upsertFlagConfigTx(ctx, tx, cfg); err != nil {
		return nil, err
	}
	if err := insertFlagRevisionTx(ctx, tx, cfg, actorID, firstNonEmpty(reason, "Updated configuration")); err != nil {
		return nil, err
	}
	_, _ = tx.ExecContext(ctx, `UPDATE feature_flags SET updated_at = ? WHERE id = ?`, now.UnixMilli(), f.ID)
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (s *SQLiteStore) CopyFlagConfig(ctx context.Context, projectID, flagID, fromEnvID, toEnvID, actorID, reason string) (*store.FlagConfig, error) {
	src, err := s.getFlagConfig(ctx, flagID, fromEnvID)
	if err != nil {
		return nil, err
	}
	cp := *src
	cp.EnvironmentID = toEnvID
	return s.UpdateFlagConfig(ctx, projectID, flagID, toEnvID, &cp, actorID, firstNonEmpty(reason, "Copied config from environment "+fromEnvID))
}

func (s *SQLiteStore) ArchiveFlag(ctx context.Context, projectID, flagID string, archived bool) error {
	var archMs int64
	if archived {
		archMs = time.Now().UTC().UnixMilli()
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE feature_flags SET archived_at = ?, updated_at = ? WHERE project_id = ? AND id = ?`,
		archMs, time.Now().UTC().UnixMilli(), projectID, flagID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) DeleteFlag(ctx context.Context, projectID, flagID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM feature_flags WHERE project_id = ? AND id = ?`, projectID, flagID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) ListFlagRevisions(ctx context.Context, flagID, envID string, limit int) ([]store.FlagRevision, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT r.id, r.flag_id, r.environment_id, r.version, r.snapshot_json, r.actor_id, COALESCE(u.email, ''), r.reason, r.created_at
		 FROM feature_flag_revisions r
		 LEFT JOIN users u ON u.id = r.actor_id
		 WHERE r.flag_id = ? AND r.environment_id = ?
		 ORDER BY r.version DESC
		 LIMIT ?`,
		flagID, envID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	revs := make([]store.FlagRevision, 0)
	for rows.Next() {
		var r store.FlagRevision
		var createdMs int64
		if err := rows.Scan(&r.ID, &r.FlagID, &r.EnvironmentID, &r.Version, &r.SnapshotJSON, &r.ActorID, &r.ActorEmail, &r.Reason, &createdMs); err != nil {
			return nil, err
		}
		r.CreatedAt = time.UnixMilli(createdMs).UTC()
		revs = append(revs, r)
	}
	return revs, rows.Err()
}

func (s *SQLiteStore) RollbackFlagConfig(ctx context.Context, projectID, flagID, envID string, targetVersion int, actorID, reason string) (*store.FlagConfig, error) {
	var snap string
	err := s.db.QueryRowContext(ctx,
		`SELECT snapshot_json FROM feature_flag_revisions WHERE flag_id = ? AND environment_id = ? AND version = ?`,
		flagID, envID, targetVersion,
	).Scan(&snap)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var cfg store.FlagConfig
	if err := json.Unmarshal([]byte(snap), &cfg); err != nil {
		return nil, err
	}
	return s.UpdateFlagConfig(ctx, projectID, flagID, envID, &cfg, actorID, firstNonEmpty(reason, fmt.Sprintf("Rollback to v%d", targetVersion)))
}

func (s *SQLiteStore) BuildDefinitionsBundle(ctx context.Context, envID string) (*store.FlagDefinitionsBundle, error) {
	var e store.Environment
	var isDef int
	var createdMs int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, project_id, key, name, public_write_key, secret_api_key, is_default, sort_order, created_at
		 FROM environments WHERE id = ?`,
		envID,
	).Scan(&e.ID, &e.ProjectID, &e.Key, &e.Name, &e.PublicWriteKey, &e.SecretAPIKey, &isDef, &e.SortOrder, &createdMs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	proj, err := s.GetProject(ctx, e.ProjectID)
	if err != nil {
		return nil, err
	}
	flags, err := s.ListFlags(ctx, e.ProjectID, envID, false)
	if err != nil {
		return nil, err
	}
	segs, _ := s.ListSegments(ctx, e.ProjectID)
	segMap := map[string]store.FlagSegment{}
	for _, seg := range segs {
		segMap[seg.Key] = seg
	}
	cohorts, _ := s.ListCohorts(ctx, e.ProjectID)
	cohortMap := map[string]store.Cohort{}
	for _, c := range cohorts {
		cohortMap[c.ID] = c
	}
	namespaces, _ := s.ListNamespaces(ctx, e.ProjectID)
	nsMap := map[string]store.Namespace{}
	for _, ns := range namespaces {
		nsMap[ns.ID] = ns
	}

	// Attach active experiment mutual-exclusion slices to their flags.
	expRows, err := s.db.QueryContext(ctx,
		`SELECT flag_id, namespace_id, namespace_start_bps, namespace_end_bps
		 FROM experiments
		 WHERE project_id = ? AND environment_id = ? AND namespace_id != '' AND status IN ('running', 'paused')`,
		e.ProjectID, envID,
	)
	var nsHash int64
	if err == nil {
		type nsSlice struct {
			nsID       string
			start, end int
		}
		flagSlices := map[string]nsSlice{}
		for expRows.Next() {
			var fid, nsid string
			var st, en int
			if err := expRows.Scan(&fid, &nsid, &st, &en); err == nil && en > st {
				flagSlices[fid] = nsSlice{nsID: nsid, start: st, end: en}
				nsHash += int64(st)*31 + int64(en)*7 + int64(len(nsid))
			}
		}
		expRows.Close()
		nsHash += int64(len(flagSlices)) * 100003
		for i := range flags {
			if sl, ok := flagSlices[flags[i].ID]; ok {
				flags[i].NamespaceID = sl.nsID
				rng := [2]int{sl.start, sl.end}
				flags[i].NamespaceRange = &rng
			}
			if flags[i].NamespaceID != "" {
				if ns, ok := nsMap[flags[i].NamespaceID]; ok {
					flags[i].NamespaceKey = ns.Key
				}
			}
		}
	} else {
		for i := range flags {
			if flags[i].NamespaceID != "" {
				if ns, ok := nsMap[flags[i].NamespaceID]; ok {
					flags[i].NamespaceKey = ns.Key
				}
			}
		}
	}

	var maxVer int64
	maxVer += nsHash
	for _, f := range flags {
		if f.Config != nil {
			maxVer += int64(f.Config.Version)
			if ts := f.Config.UpdatedAt.UnixMilli(); ts > maxVer {
				// Use sum of versions + latest update timestamp to guarantee monotonic ETag change.
				_ = ts
			}
		}
	}
	var latestUpdate int64
	for _, f := range flags {
		if f.UpdatedAt.UnixMilli() > latestUpdate {
			latestUpdate = f.UpdatedAt.UnixMilli()
		}
		if f.Config != nil && f.Config.UpdatedAt.UnixMilli() > latestUpdate {
			latestUpdate = f.Config.UpdatedAt.UnixMilli()
		}
	}
	for _, seg := range segs {
		if seg.UpdatedAt.UnixMilli() > latestUpdate {
			latestUpdate = seg.UpdatedAt.UnixMilli()
		}
	}

	return &store.FlagDefinitionsBundle{
		EnvironmentID:  e.ID,
		EnvironmentKey: e.Key,
		ProjectID:      e.ProjectID,
		Version:        latestUpdate + maxVer,
		GeneratedAt:    time.Now().UTC(),
		Flags:          flags,
		Segments:       segMap,
		Cohorts:        cohortMap,
		Namespaces:     nsMap,
		ReplayEnabled:  proj.ReplayEnabled,
	}, nil
}

func (s *SQLiteStore) ApplyDueFlagSchedules(ctx context.Context, now time.Time) ([]struct {
	ProjectID     string
	EnvironmentID string
	FlagKey       string
}, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT c.flag_id, c.environment_id, f.project_id, f.key, c.schedule_json
		 FROM feature_flag_configs c
		 JOIN feature_flags f ON f.id = c.flag_id
		 WHERE c.schedule_json != '[]' AND c.schedule_json != '' AND f.archived_at = 0`,
	)
	if err != nil {
		return nil, err
	}
	type dueRow struct {
		flagID, envID, projID, flagKey, schedJSON string
	}
	var list []dueRow
	for rows.Next() {
		var r dueRow
		if err := rows.Scan(&r.flagID, &r.envID, &r.projID, &r.flagKey, &r.schedJSON); err == nil {
			list = append(list, r)
		}
	}
	rows.Close()

	var applied []struct {
		ProjectID     string
		EnvironmentID string
		FlagKey       string
	}
	for _, r := range list {
		var steps []store.FlagScheduleStep
		if err := json.Unmarshal([]byte(r.schedJSON), &steps); err != nil {
			continue
		}
		changed := false
		var cfg *store.FlagConfig
		for i := range steps {
			if steps[i].Applied || steps[i].At.After(now) {
				continue
			}
			if cfg == nil {
				c, err := s.getFlagConfig(ctx, r.flagID, r.envID)
				if err != nil {
					break
				}
				cfg = c
			}
			if steps[i].Enabled != nil {
				cfg.Enabled = *steps[i].Enabled
			}
			if steps[i].VariantKey != "" {
				cfg.DefaultVariantKey = steps[i].VariantKey
			}
			if len(steps[i].Weights) > 0 {
				cfg.DefaultWeights = steps[i].Weights
			}
			if steps[i].RolloutBps != nil {
				cfg.RolloutBps = *steps[i].RolloutBps
			}
			steps[i].Applied = true
			changed = true
		}
		if changed && cfg != nil {
			cfg.Schedule = steps
			if _, err := s.UpdateFlagConfig(ctx, r.projID, r.flagID, r.envID, cfg, "scheduler", "Scheduled rollout step applied"); err == nil {
				applied = append(applied, struct {
					ProjectID     string
					EnvironmentID string
					FlagKey       string
				}{r.projID, r.envID, r.flagKey})
			}
		}
	}
	return applied, nil
}

// --- Segments ---

func (s *SQLiteStore) ListSegments(ctx context.Context, projectID string) ([]store.FlagSegment, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, key, name, description, conditions_json, or_groups_json, included_ids_json, excluded_ids_json, updated_at, created_at
		 FROM feature_flag_segments WHERE project_id = ? ORDER BY created_at DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	segs := make([]store.FlagSegment, 0)
	for rows.Next() {
		var seg store.FlagSegment
		var condRaw, orRaw, incRaw, excRaw string
		var updatedMs, createdMs int64
		if err := rows.Scan(&seg.ID, &seg.ProjectID, &seg.Key, &seg.Name, &seg.Description, &condRaw, &orRaw, &incRaw, &excRaw, &updatedMs, &createdMs); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(condRaw), &seg.Conditions)
		_ = json.Unmarshal([]byte(orRaw), &seg.OrGroups)
		_ = json.Unmarshal([]byte(incRaw), &seg.IncludedIDs)
		_ = json.Unmarshal([]byte(excRaw), &seg.ExcludedIDs)
		seg.UpdatedAt = time.UnixMilli(updatedMs).UTC()
		seg.CreatedAt = time.UnixMilli(createdMs).UTC()
		segs = append(segs, seg)
	}
	return segs, rows.Err()
}

func (s *SQLiteStore) GetSegment(ctx context.Context, projectID, segID string) (*store.FlagSegment, error) {
	var seg store.FlagSegment
	var condRaw, orRaw, incRaw, excRaw string
	var updatedMs, createdMs int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, project_id, key, name, description, conditions_json, or_groups_json, included_ids_json, excluded_ids_json, updated_at, created_at
		 FROM feature_flag_segments WHERE project_id = ? AND id = ?`,
		projectID, segID,
	).Scan(&seg.ID, &seg.ProjectID, &seg.Key, &seg.Name, &seg.Description, &condRaw, &orRaw, &incRaw, &excRaw, &updatedMs, &createdMs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(condRaw), &seg.Conditions)
	_ = json.Unmarshal([]byte(orRaw), &seg.OrGroups)
	_ = json.Unmarshal([]byte(incRaw), &seg.IncludedIDs)
	_ = json.Unmarshal([]byte(excRaw), &seg.ExcludedIDs)
	seg.UpdatedAt = time.UnixMilli(updatedMs).UTC()
	seg.CreatedAt = time.UnixMilli(createdMs).UTC()
	return &seg, nil
}

func (s *SQLiteStore) CreateSegment(ctx context.Context, seg *store.FlagSegment) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO feature_flag_segments
		 (id, project_id, key, name, description, conditions_json, or_groups_json, included_ids_json, excluded_ids_json, updated_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		seg.ID, seg.ProjectID, seg.Key, seg.Name, seg.Description,
		marshalJSON(seg.Conditions, "[]"), marshalJSON(seg.OrGroups, "[]"),
		marshalJSON(seg.IncludedIDs, "[]"), marshalJSON(seg.ExcludedIDs, "[]"),
		seg.UpdatedAt.UTC().UnixMilli(), seg.CreatedAt.UTC().UnixMilli(),
	)
	if isUniqueConstraintErr(err) {
		return store.ErrConflict
	}
	return err
}

func (s *SQLiteStore) UpdateSegment(ctx context.Context, seg *store.FlagSegment) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE feature_flag_segments
		 SET key = ?, name = ?, description = ?, conditions_json = ?, or_groups_json = ?, included_ids_json = ?, excluded_ids_json = ?, updated_at = ?
		 WHERE project_id = ? AND id = ?`,
		seg.Key, seg.Name, seg.Description,
		marshalJSON(seg.Conditions, "[]"), marshalJSON(seg.OrGroups, "[]"),
		marshalJSON(seg.IncludedIDs, "[]"), marshalJSON(seg.ExcludedIDs, "[]"),
		seg.UpdatedAt.UTC().UnixMilli(), seg.ProjectID, seg.ID,
	)
	if isUniqueConstraintErr(err) {
		return store.ErrConflict
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) DeleteSegment(ctx context.Context, projectID, segID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM feature_flag_segments WHERE project_id = ? AND id = ?`, projectID, segID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	return nil
}

// --- Internal helpers ---

func (s *SQLiteStore) getFlagConfig(ctx context.Context, flagID, envID string) (*store.FlagConfig, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, flag_id, environment_id, enabled, default_variant_key, off_variant_key,
		        default_weights_json, rollout_bps, rules_json, overrides_json, prerequisites_json,
		        schedule_json, version, updated_by, updated_at
		 FROM feature_flag_configs WHERE flag_id = ? AND environment_id = ?`,
		flagID, envID,
	)
	var c store.FlagConfig
	var enInt int
	var weightsRaw, rulesRaw, ovRaw, preRaw, schedRaw string
	var updatedMs int64
	err := row.Scan(&c.ID, &c.FlagID, &c.EnvironmentID, &enInt, &c.DefaultVariantKey, &c.OffVariantKey,
		&weightsRaw, &c.RolloutBps, &rulesRaw, &ovRaw, &preRaw, &schedRaw, &c.Version, &c.UpdatedBy, &updatedMs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	hydrateFlagConfig(&c, enInt, weightsRaw, rulesRaw, ovRaw, preRaw, schedRaw, updatedMs)
	return &c, nil
}

func insertFlagConfigTx(ctx context.Context, tx *sql.Tx, c *store.FlagConfig) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO feature_flag_configs
		 (id, flag_id, environment_id, enabled, default_variant_key, off_variant_key,
		  default_weights_json, rollout_bps, rules_json, overrides_json, prerequisites_json,
		  schedule_json, version, updated_by, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.FlagID, c.EnvironmentID, boolToInt(c.Enabled), c.DefaultVariantKey, c.OffVariantKey,
		marshalJSON(c.DefaultWeights, "{}"), c.RolloutBps, marshalJSON(c.Rules, "[]"),
		marshalJSON(c.Overrides, "[]"), marshalJSON(c.Prerequisites, "[]"), marshalJSON(c.Schedule, "[]"),
		c.Version, c.UpdatedBy, c.UpdatedAt.UTC().UnixMilli(),
	)
	return err
}

func upsertFlagConfigTx(ctx context.Context, tx *sql.Tx, c *store.FlagConfig) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO feature_flag_configs
		 (id, flag_id, environment_id, enabled, default_variant_key, off_variant_key,
		  default_weights_json, rollout_bps, rules_json, overrides_json, prerequisites_json,
		  schedule_json, version, updated_by, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(flag_id, environment_id) DO UPDATE SET
		   enabled = excluded.enabled,
		   default_variant_key = excluded.default_variant_key,
		   off_variant_key = excluded.off_variant_key,
		   default_weights_json = excluded.default_weights_json,
		   rollout_bps = excluded.rollout_bps,
		   rules_json = excluded.rules_json,
		   overrides_json = excluded.overrides_json,
		   prerequisites_json = excluded.prerequisites_json,
		   schedule_json = excluded.schedule_json,
		   version = excluded.version,
		   updated_by = excluded.updated_by,
		   updated_at = excluded.updated_at`,
		c.ID, c.FlagID, c.EnvironmentID, boolToInt(c.Enabled), c.DefaultVariantKey, c.OffVariantKey,
		marshalJSON(c.DefaultWeights, "{}"), c.RolloutBps, marshalJSON(c.Rules, "[]"),
		marshalJSON(c.Overrides, "[]"), marshalJSON(c.Prerequisites, "[]"), marshalJSON(c.Schedule, "[]"),
		c.Version, c.UpdatedBy, c.UpdatedAt.UTC().UnixMilli(),
	)
	return err
}

func insertFlagRevisionTx(ctx context.Context, tx *sql.Tx, c *store.FlagConfig, actorID, reason string) error {
	snap, err := json.Marshal(c)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO feature_flag_revisions (id, flag_id, environment_id, version, snapshot_json, actor_id, reason, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		"frev_"+randomHex(8), c.FlagID, c.EnvironmentID, c.Version, string(snap), actorID, reason, c.UpdatedAt.UTC().UnixMilli(),
	)
	return err
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanFlagRow(r rowScanner) (store.FeatureFlag, error) {
	var f store.FeatureFlag
	var tagsRaw, variantsRaw string
	var ksInt, tempInt int
	var expMs, archMs, createdMs, updatedMs int64
	err := r.Scan(&f.ID, &f.ProjectID, &f.Key, &f.Name, &f.Description, &f.Type, &tagsRaw, &f.Owner,
		&ksInt, &tempInt, &expMs, &archMs, &f.Salt, &f.HashAttribute, &f.NamespaceID,
		&variantsRaw, &createdMs, &updatedMs)
	if err != nil {
		return f, err
	}
	f.IsKillSwitch = ksInt != 0
	f.Temporary = tempInt != 0
	if expMs > 0 {
		t := time.UnixMilli(expMs).UTC()
		f.ExpiresAt = &t
	}
	if archMs > 0 {
		t := time.UnixMilli(archMs).UTC()
		f.ArchivedAt = &t
	}
	_ = json.Unmarshal([]byte(tagsRaw), &f.Tags)
	if f.Tags == nil {
		f.Tags = []string{}
	}
	_ = json.Unmarshal([]byte(variantsRaw), &f.Variants)
	if len(f.Variants) == 0 {
		f.Variants = defaultVariantsForType(f.Type)
	}
	f.CreatedAt = time.UnixMilli(createdMs).UTC()
	f.UpdatedAt = time.UnixMilli(updatedMs).UTC()
	return f, nil
}

func scanFlagSingle(row *sql.Row) (*store.FeatureFlag, error) {
	f, err := scanFlagRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

func scanFlagConfigRow(r rowScanner) (*store.FlagConfig, error) {
	var c store.FlagConfig
	var enInt int
	var weightsRaw, rulesRaw, ovRaw, preRaw, schedRaw string
	var updatedMs int64
	if err := r.Scan(&c.ID, &c.FlagID, &c.EnvironmentID, &enInt, &c.DefaultVariantKey, &c.OffVariantKey,
		&weightsRaw, &c.RolloutBps, &rulesRaw, &ovRaw, &preRaw, &schedRaw, &c.Version, &c.UpdatedBy, &updatedMs); err != nil {
		return nil, err
	}
	hydrateFlagConfig(&c, enInt, weightsRaw, rulesRaw, ovRaw, preRaw, schedRaw, updatedMs)
	return &c, nil
}

func hydrateFlagConfig(c *store.FlagConfig, enInt int, weightsRaw, rulesRaw, ovRaw, preRaw, schedRaw string, updatedMs int64) {
	c.Enabled = enInt != 0
	c.UpdatedAt = time.UnixMilli(updatedMs).UTC()
	_ = json.Unmarshal([]byte(weightsRaw), &c.DefaultWeights)
	if c.DefaultWeights == nil {
		c.DefaultWeights = map[string]int{}
	}
	_ = json.Unmarshal([]byte(rulesRaw), &c.Rules)
	if c.Rules == nil {
		c.Rules = []store.FlagRuleGroup{}
	}
	_ = json.Unmarshal([]byte(ovRaw), &c.Overrides)
	if c.Overrides == nil {
		c.Overrides = []store.FlagOverride{}
	}
	_ = json.Unmarshal([]byte(preRaw), &c.Prerequisites)
	if c.Prerequisites == nil {
		c.Prerequisites = []store.FlagPrerequisite{}
	}
	_ = json.Unmarshal([]byte(schedRaw), &c.Schedule)
	if c.Schedule == nil {
		c.Schedule = []store.FlagScheduleStep{}
	}
}

func defaultVariantsForType(flagType string) []store.FlagVariant {
	switch flagType {
	case store.FlagTypeString:
		return []store.FlagVariant{
			{Key: "control", Name: "Control", Value: "control"},
			{Key: "treatment", Name: "Treatment", Value: "treatment"},
		}
	case store.FlagTypeNumber:
		return []store.FlagVariant{
			{Key: "control", Name: "Control", Value: 0},
			{Key: "treatment", Name: "Treatment", Value: 1},
		}
	case store.FlagTypeJSON:
		return []store.FlagVariant{
			{Key: "control", Name: "Control", Value: map[string]any{}},
			{Key: "treatment", Name: "Treatment", Value: map[string]any{}},
		}
	default:
		return []store.FlagVariant{
			{Key: "false", Name: "Off", Value: false},
			{Key: "true", Name: "On", Value: true},
		}
	}
}

func defaultFlagConfig(f *store.FeatureFlag, envID string) *store.FlagConfig {
	offKey := "false"
	defKey := "true"
	if len(f.Variants) > 0 {
		offKey = f.Variants[0].Key
		defKey = f.Variants[len(f.Variants)-1].Key
	}
	return &store.FlagConfig{
		FlagID:            f.ID,
		EnvironmentID:     envID,
		Enabled:           false,
		DefaultVariantKey: defKey,
		OffVariantKey:     offKey,
		DefaultWeights:    map[string]int{},
		RolloutBps:        10000,
		Rules:             []store.FlagRuleGroup{},
		Overrides:         []store.FlagOverride{},
		Prerequisites:     []store.FlagPrerequisite{},
		Schedule:          []store.FlagScheduleStep{},
		Version:           1,
		UpdatedAt:         f.UpdatedAt,
	}
}

func marshalJSON(v any, fallback string) string {
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" {
		return fallback
	}
	return string(b)
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return b
}

package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

// --- Persons & Identity Merging ---

func (s *SQLiteStore) UpsertPerson(ctx context.Context, projectID, distinctID string, props map[string]any, ts time.Time) (*store.Person, error) {
	distinctID = strings.TrimSpace(distinctID)
	if distinctID == "" {
		return nil, fmt.Errorf("distinct_id is required")
	}
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	tsMs := ts.UTC().UnixMilli()

	var personID string
	err := s.db.QueryRowContext(ctx,
		`SELECT person_id FROM person_distinct_ids WHERE project_id = ? AND distinct_id = ?`,
		projectID, distinctID,
	).Scan(&personID)

	if errors.Is(err, sql.ErrNoRows) {
		personID = "per_" + randomHex(10)
		propsJSON := marshalMap(props)
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()

		if _, err := tx.ExecContext(ctx,
			`INSERT INTO persons (id, project_id, properties_json, first_seen_at, last_seen_at) VALUES (?, ?, ?, ?, ?)`,
			personID, projectID, propsJSON, tsMs, tsMs,
		); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO person_distinct_ids (project_id, distinct_id, person_id, created_at) VALUES (?, ?, ?, ?)`,
			projectID, distinctID, personID, tsMs,
		); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return s.GetPerson(ctx, projectID, personID)
	}
	if err != nil {
		return nil, err
	}

	var curPropsJSON string
	var lastMs int64
	if err := s.db.QueryRowContext(ctx,
		`SELECT properties_json, last_seen_at FROM persons WHERE id = ? AND project_id = ?`,
		personID, projectID,
	).Scan(&curPropsJSON, &lastMs); err != nil {
		return nil, err
	}

	merged := unmarshalMap(curPropsJSON)
	for k, v := range props {
		if !strings.HasPrefix(k, "$") {
			merged[k] = v
		}
	}
	if tsMs < lastMs {
		tsMs = lastMs
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE persons SET properties_json = ?, last_seen_at = ? WHERE id = ? AND project_id = ?`,
		marshalMap(merged), tsMs, personID, projectID,
	); err != nil {
		return nil, err
	}
	return s.GetPerson(ctx, projectID, personID)
}

// AliasDistinctID merges oldDistinctID into newDistinctID's person (unifying anonymous + identified timelines).
func (s *SQLiteStore) AliasDistinctID(ctx context.Context, projectID, oldDistinctID, newDistinctID string) (*store.Person, error) {
	oldDistinctID = strings.TrimSpace(oldDistinctID)
	newDistinctID = strings.TrimSpace(newDistinctID)
	if oldDistinctID == "" || newDistinctID == "" {
		return nil, fmt.Errorf("both distinct_ids are required for alias")
	}
	now := time.Now().UTC()
	if oldDistinctID == newDistinctID {
		return s.UpsertPerson(ctx, projectID, newDistinctID, nil, now)
	}

	oldP, err := s.UpsertPerson(ctx, projectID, oldDistinctID, nil, now)
	if err != nil {
		return nil, err
	}
	newP, err := s.UpsertPerson(ctx, projectID, newDistinctID, nil, now)
	if err != nil {
		return nil, err
	}
	if oldP.ID == newP.ID {
		return newP, nil
	}

	// Merge properties: existing newP traits take precedence over anonymous oldP traits.
	merged := map[string]any{}
	for k, v := range oldP.Properties {
		merged[k] = v
	}
	for k, v := range newP.Properties {
		merged[k] = v
	}
	firstSeen := newP.FirstSeenAt
	if oldP.FirstSeenAt.Before(firstSeen) {
		firstSeen = oldP.FirstSeenAt
	}
	lastSeen := newP.LastSeenAt
	if oldP.LastSeenAt.After(lastSeen) {
		lastSeen = oldP.LastSeenAt
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// Move all distinct IDs pointing to oldP over to newP.
	if _, err := tx.ExecContext(ctx,
		`UPDATE person_distinct_ids SET person_id = ? WHERE project_id = ? AND person_id = ?`,
		newP.ID, projectID, oldP.ID,
	); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE persons SET properties_json = ?, first_seen_at = ?, last_seen_at = ? WHERE id = ? AND project_id = ?`,
		marshalMap(merged), firstSeen.UTC().UnixMilli(), lastSeen.UTC().UnixMilli(), newP.ID, projectID,
	); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM persons WHERE id = ? AND project_id = ?`,
		oldP.ID, projectID,
	); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetPerson(ctx, projectID, newP.ID)
}

func (s *SQLiteStore) GetPerson(ctx context.Context, projectID, personID string) (*store.Person, error) {
	var p store.Person
	var firstMs, lastMs int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, project_id, properties_json, first_seen_at, last_seen_at FROM persons WHERE project_id = ? AND id = ?`,
		projectID, personID,
	).Scan(&p.ID, &p.ProjectID, &p.PropertiesJSON, &firstMs, &lastMs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.Properties = unmarshalMap(p.PropertiesJSON)
	p.FirstSeenAt = time.UnixMilli(firstMs).UTC()
	p.LastSeenAt = time.UnixMilli(lastMs).UTC()

	dRows, err := s.db.QueryContext(ctx,
		`SELECT distinct_id FROM person_distinct_ids WHERE project_id = ? AND person_id = ? ORDER BY created_at ASC`,
		projectID, personID,
	)
	if err == nil {
		for dRows.Next() {
			var d string
			if err := dRows.Scan(&d); err == nil {
				p.DistinctIDs = append(p.DistinctIDs, d)
			}
		}
		dRows.Close()
	}
	return &p, nil
}

func (s *SQLiteStore) GetPersonByDistinctID(ctx context.Context, projectID, distinctID string) (*store.Person, error) {
	var personID string
	err := s.db.QueryRowContext(ctx,
		`SELECT person_id FROM person_distinct_ids WHERE project_id = ? AND distinct_id = ?`,
		projectID, distinctID,
	).Scan(&personID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return s.GetPerson(ctx, projectID, personID)
}

func (s *SQLiteStore) ListPersons(ctx context.Context, projectID, search string, limit, offset int) ([]store.Person, int64, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	where := `WHERE p.project_id = ?`
	args := []any{projectID}
	if q := strings.TrimSpace(search); q != "" {
		like := "%" + q + "%"
		where += ` AND (p.id LIKE ? OR p.properties_json LIKE ? OR EXISTS (SELECT 1 FROM person_distinct_ids pd WHERE pd.person_id = p.id AND pd.distinct_id LIKE ?))`
		args = append(args, like, like, like)
	}

	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM persons p `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	qArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.QueryContext(ctx,
		`SELECT p.id, p.project_id, p.properties_json, p.first_seen_at, p.last_seen_at
		 FROM persons p `+where+` ORDER BY p.last_seen_at DESC LIMIT ? OFFSET ?`,
		qArgs...,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	list := make([]store.Person, 0)
	for rows.Next() {
		var p store.Person
		var firstMs, lastMs int64
		if err := rows.Scan(&p.ID, &p.ProjectID, &p.PropertiesJSON, &firstMs, &lastMs); err != nil {
			return nil, 0, err
		}
		p.Properties = unmarshalMap(p.PropertiesJSON)
		p.FirstSeenAt = time.UnixMilli(firstMs).UTC()
		p.LastSeenAt = time.UnixMilli(lastMs).UTC()
		list = append(list, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	for i := range list {
		dRows, err := s.db.QueryContext(ctx,
			`SELECT distinct_id FROM person_distinct_ids WHERE project_id = ? AND person_id = ? ORDER BY created_at ASC`,
			projectID, list[i].ID,
		)
		if err == nil {
			for dRows.Next() {
				var d string
				if err := dRows.Scan(&d); err == nil {
					list[i].DistinctIDs = append(list[i].DistinctIDs, d)
				}
			}
			dRows.Close()
		}
	}
	return list, total, nil
}

// buildPersonMap loads distinct_id -> person_id for a project (fast in-memory resolution for funnels/retention/experiments).
func (s *SQLiteStore) buildPersonMap(ctx context.Context, projectID string) map[string]string {
	m := map[string]string{}
	rows, err := s.db.QueryContext(ctx,
		`SELECT distinct_id, person_id FROM person_distinct_ids WHERE project_id = ?`,
		projectID,
	)
	if err != nil {
		return m
	}
	defer rows.Close()
	for rows.Next() {
		var d, p string
		if err := rows.Scan(&d, &p); err == nil {
			m[d] = p
		}
	}
	return m
}

func resolvePersonID(personMap map[string]string, distinctID string) string {
	if p, ok := personMap[distinctID]; ok && p != "" {
		return p
	}
	return distinctID
}

// --- Groups (B2B / Multi-tenant PaaS) ---

func (s *SQLiteStore) UpsertGroup(ctx context.Context, g *store.Group) error {
	nowMs := g.UpdatedAt.UTC().UnixMilli()
	if nowMs <= 0 {
		nowMs = time.Now().UTC().UnixMilli()
	}

	var existingJSON string
	err := s.db.QueryRowContext(ctx,
		`SELECT properties_json FROM groups WHERE project_id = ? AND group_type = ? AND group_key = ?`,
		g.ProjectID, g.GroupType, g.GroupKey,
	).Scan(&existingJSON)

	merged := unmarshalMap(existingJSON)
	for k, v := range g.Properties {
		merged[k] = v
	}
	mergedJSON := marshalMap(merged)
	g.Properties = merged

	if errors.Is(err, sql.ErrNoRows) {
		_, err = s.db.ExecContext(ctx,
			`INSERT INTO groups (project_id, group_type, group_key, properties_json, updated_at) VALUES (?, ?, ?, ?, ?)`,
			g.ProjectID, g.GroupType, g.GroupKey, mergedJSON, nowMs,
		)
		return err
	}
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx,
		`UPDATE groups SET properties_json = ?, updated_at = ? WHERE project_id = ? AND group_type = ? AND group_key = ?`,
		mergedJSON, nowMs, g.ProjectID, g.GroupType, g.GroupKey,
	)
	return err
}

func (s *SQLiteStore) GetGroup(ctx context.Context, projectID, groupType, groupKey string) (*store.Group, error) {
	var g store.Group
	var updatedMs int64
	err := s.db.QueryRowContext(ctx,
		`SELECT project_id, group_type, group_key, properties_json, updated_at
		 FROM groups WHERE project_id = ? AND group_type = ? AND group_key = ?`,
		projectID, groupType, groupKey,
	).Scan(&g.ProjectID, &g.GroupType, &g.GroupKey, &g.PropertiesJSON, &updatedMs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	g.Properties = unmarshalMap(g.PropertiesJSON)
	g.UpdatedAt = time.UnixMilli(updatedMs).UTC()
	return &g, nil
}

func (s *SQLiteStore) ListGroups(ctx context.Context, projectID, groupType, search string, limit, offset int) ([]store.Group, int64, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	where := `WHERE project_id = ?`
	args := []any{projectID}
	if t := strings.TrimSpace(groupType); t != "" {
		where += ` AND group_type = ?`
		args = append(args, t)
	}
	if q := strings.TrimSpace(search); q != "" {
		like := "%" + q + "%"
		where += ` AND (group_key LIKE ? OR properties_json LIKE ?)`
		args = append(args, like, like)
	}

	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM groups `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	qArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.QueryContext(ctx,
		`SELECT project_id, group_type, group_key, properties_json, updated_at FROM groups `+where+` ORDER BY updated_at DESC LIMIT ? OFFSET ?`,
		qArgs...,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]store.Group, 0)
	for rows.Next() {
		var g store.Group
		var updatedMs int64
		if err := rows.Scan(&g.ProjectID, &g.GroupType, &g.GroupKey, &g.PropertiesJSON, &updatedMs); err != nil {
			return nil, 0, err
		}
		g.Properties = unmarshalMap(g.PropertiesJSON)
		g.UpdatedAt = time.UnixMilli(updatedMs).UTC()
		out = append(out, g)
	}
	return out, total, rows.Err()
}

// --- Cohorts ---

func (s *SQLiteStore) CreateCohort(ctx context.Context, c *store.Cohort) error {
	defBytes, err := json.Marshal(c.Definition)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO cohorts (id, project_id, name, description, definition_json, updated_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.ProjectID, c.Name, c.Description, string(defBytes), c.UpdatedAt.UTC().UnixMilli(), c.CreatedAt.UTC().UnixMilli(),
	)
	return err
}

func (s *SQLiteStore) GetCohort(ctx context.Context, projectID, cohortID string) (*store.Cohort, error) {
	var c store.Cohort
	var updatedMs, createdMs int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, project_id, name, description, definition_json, updated_at, created_at
		 FROM cohorts WHERE project_id = ? AND id = ?`,
		projectID, cohortID,
	).Scan(&c.ID, &c.ProjectID, &c.Name, &c.Description, &c.DefinitionJSON, &updatedMs, &createdMs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(c.DefinitionJSON), &c.Definition)
	c.UpdatedAt = time.UnixMilli(updatedMs).UTC()
	c.CreatedAt = time.UnixMilli(createdMs).UTC()
	return &c, nil
}

func (s *SQLiteStore) ListCohorts(ctx context.Context, projectID string) ([]store.Cohort, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, name, description, definition_json, updated_at, created_at
		 FROM cohorts WHERE project_id = ? ORDER BY created_at DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]store.Cohort, 0)
	for rows.Next() {
		var c store.Cohort
		var updatedMs, createdMs int64
		if err := rows.Scan(&c.ID, &c.ProjectID, &c.Name, &c.Description, &c.DefinitionJSON, &updatedMs, &createdMs); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(c.DefinitionJSON), &c.Definition)
		c.UpdatedAt = time.UnixMilli(updatedMs).UTC()
		c.CreatedAt = time.UnixMilli(createdMs).UTC()
		list = append(list, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range list {
		if _, people, err := s.cohortMembers(ctx, projectID, list[i].Definition); err == nil {
			list[i].MemberCount = people
		}
	}
	return list, nil
}

func (s *SQLiteStore) UpdateCohort(ctx context.Context, c *store.Cohort) error {
	defBytes, err := json.Marshal(c.Definition)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE cohorts SET name = ?, description = ?, definition_json = ?, updated_at = ? WHERE project_id = ? AND id = ?`,
		c.Name, c.Description, string(defBytes), c.UpdatedAt.UTC().UnixMilli(), c.ProjectID, c.ID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) DeleteCohort(ctx context.Context, projectID, cohortID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM cohorts WHERE project_id = ? AND id = ?`, projectID, cohortID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	return nil
}

// EvaluateCohortMembers returns the set of distinct_ids (and person_ids) belonging to a cohort.
func (s *SQLiteStore) EvaluateCohortMembers(ctx context.Context, projectID string, def store.CohortDefinition) (map[string]bool, error) {
	ids, _, err := s.cohortMembers(ctx, projectID, def)
	return ids, err
}

// CountCohort says how many people a cohort has, however many IDs each one has.
func (s *SQLiteStore) CountCohort(ctx context.Context, projectID string, def store.CohortDefinition) (int64, error) {
	_, people, err := s.cohortMembers(ctx, projectID, def)
	return people, err
}

func (s *SQLiteStore) cohortMembers(ctx context.Context, projectID string, def store.CohortDefinition) (map[string]bool, int64, error) {
	if len(def.Conditions) == 0 {
		return map[string]bool{}, 0, nil
	}

	// Load persons and their distinct IDs.
	personMap := s.buildPersonMap(ctx, projectID)
	type personRec struct {
		id       string
		props    map[string]any
		distinct []string
	}
	persons := map[string]*personRec{}
	pRows, err := s.db.QueryContext(ctx, `SELECT id, properties_json FROM persons WHERE project_id = ?`, projectID)
	if err == nil {
		for pRows.Next() {
			var id, raw string
			if err := pRows.Scan(&id, &raw); err == nil {
				persons[id] = &personRec{id: id, props: unmarshalMap(raw)}
			}
		}
		pRows.Close()
	}
	for d, pid := range personMap {
		if pr, ok := persons[pid]; ok {
			pr.distinct = append(pr.distinct, d)
		}
	}

	// Precompute event counts per person for any kind="event" conditions.
	condEventCounts := make([]map[string]int, len(def.Conditions))
	now := time.Now().UTC()
	for i, cond := range def.Conditions {
		if cond.Kind != "event" || strings.TrimSpace(cond.Event) == "" {
			continue
		}
		days := cond.Days
		if days <= 0 {
			days = 30
		}
		sinceMs := now.AddDate(0, 0, -days).UnixMilli()
		counts := map[string]int{}
		eRows, err := s.db.QueryContext(ctx,
			`SELECT distinct_id, COUNT(*) FROM events WHERE project_id = ? AND event_name = ? AND timestamp >= ? GROUP BY distinct_id`,
			projectID, cond.Event, sinceMs,
		)
		if err == nil {
			for eRows.Next() {
				var did string
				var cnt int
				if err := eRows.Scan(&did, &cnt); err == nil {
					pid := resolvePersonID(personMap, did)
					counts[pid] += cnt
					if _, exists := persons[pid]; !exists {
						persons[pid] = &personRec{id: pid, props: map[string]any{}, distinct: []string{did}}
					}
				}
			}
			eRows.Close()
		}
		condEventCounts[i] = counts
	}

	isAny := strings.EqualFold(def.Match, "any")
	members := map[string]bool{}
	var people int64
	for pid, pr := range persons {
		matched := !isAny
		for i, cond := range def.Conditions {
			ok := false
			switch cond.Kind {
			case "event":
				minCount := cond.MinCount
				if minCount <= 0 {
					minCount = 1
				}
				ok = condEventCounts[i][pid] >= minCount
			default:
				ok = matchSimpleCondition(pr.props, cond.Property, cond.Operator, cond.Value)
			}
			if isAny && ok {
				matched = true
				break
			}
			if !isAny && !ok {
				matched = false
				break
			}
		}
		if matched {
			people++
			members[pid] = true
			for _, d := range pr.distinct {
				members[d] = true
			}
		}
	}
	return members, people, nil
}

// --- Project Settings ---

func (s *SQLiteStore) GetProjectSettings(ctx context.Context, projectID string) (*store.ProjectSettings, error) {
	ps := &store.ProjectSettings{
		ProjectID:        projectID,
		PersistenceMode:  "cookieless",
		ReplaySampleRate: 1.0,
		CaptureConsole:   true,
		CaptureNetwork:   true,
		RetentionDays:    180,
		Timezone:         "UTC",
		WeekStart:        "monday",
	}
	ps.TestAccountFilters = []store.PropertyFilter{}
	ps.PathCleaningRules = []store.PathCleaningRule{}
	var autoInt, errOnlyInt, consoleInt, netInt int
	var testFilters, pathRules string
	err := s.db.QueryRowContext(ctx,
		`SELECT persistence_mode, ignored_ips, autocapture, replay_sample_rate, replay_errors_only,
		        mask_text_selectors, block_selectors, capture_console, capture_network, retention_days,
		        test_account_filters_json, path_cleaning_json, timezone, week_start
		 FROM project_settings WHERE project_id = ?`,
		projectID,
	).Scan(&ps.PersistenceMode, &ps.IgnoredIPs, &autoInt, &ps.ReplaySampleRate, &errOnlyInt,
		&ps.MaskTextSelectors, &ps.BlockSelectors, &consoleInt, &netInt, &ps.RetentionDays,
		&testFilters, &pathRules, &ps.Timezone, &ps.WeekStart)
	if errors.Is(err, sql.ErrNoRows) {
		return ps, nil
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(testFilters), &ps.TestAccountFilters)
	_ = json.Unmarshal([]byte(pathRules), &ps.PathCleaningRules)
	ps.Autocapture = autoInt != 0
	ps.ReplayErrorsOnly = errOnlyInt != 0
	ps.CaptureConsole = consoleInt != 0
	ps.CaptureNetwork = netInt != 0
	return ps, nil
}

func (s *SQLiteStore) UpsertProjectSettings(ctx context.Context, ps *store.ProjectSettings) error {
	if ps.PersistenceMode != "localStorage" {
		ps.PersistenceMode = "cookieless"
	}
	if ps.ReplaySampleRate < 0 {
		ps.ReplaySampleRate = 0
	}
	if ps.ReplaySampleRate > 1 {
		ps.ReplaySampleRate = 1
	}
	if ps.TestAccountFilters == nil {
		ps.TestAccountFilters = []store.PropertyFilter{}
	}
	if ps.PathCleaningRules == nil {
		ps.PathCleaningRules = []store.PathCleaningRule{}
	}
	loc, err := store.ParseTimezone(ps.Timezone)
	if err != nil {
		return err
	}
	ps.Timezone = loc.String()
	if ps.WeekStart != "sunday" {
		ps.WeekStart = "monday"
	}
	for _, rule := range ps.PathCleaningRules {
		if _, err := regexp.Compile(rule.Regex); err != nil {
			return fmt.Errorf("%w: path cleaning regex %q: %v", store.ErrInvalid, rule.Regex, err)
		}
	}
	testFilters, _ := json.Marshal(ps.TestAccountFilters)
	pathRules, _ := json.Marshal(ps.PathCleaningRules)
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO project_settings
		 (project_id, persistence_mode, ignored_ips, autocapture, replay_sample_rate, replay_errors_only,
		  mask_text_selectors, block_selectors, capture_console, capture_network, retention_days,
		  test_account_filters_json, path_cleaning_json, timezone, week_start)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(project_id) DO UPDATE SET
		   persistence_mode = excluded.persistence_mode,
		   ignored_ips = excluded.ignored_ips,
		   autocapture = excluded.autocapture,
		   replay_sample_rate = excluded.replay_sample_rate,
		   replay_errors_only = excluded.replay_errors_only,
		   mask_text_selectors = excluded.mask_text_selectors,
		   block_selectors = excluded.block_selectors,
		   capture_console = excluded.capture_console,
		   capture_network = excluded.capture_network,
		   retention_days = excluded.retention_days,
		   test_account_filters_json = excluded.test_account_filters_json,
		   path_cleaning_json = excluded.path_cleaning_json,
		   timezone = excluded.timezone,
		   week_start = excluded.week_start`,
		ps.ProjectID, ps.PersistenceMode, ps.IgnoredIPs, boolToInt(ps.Autocapture),
		ps.ReplaySampleRate, boolToInt(ps.ReplayErrorsOnly),
		ps.MaskTextSelectors, ps.BlockSelectors, boolToInt(ps.CaptureConsole), boolToInt(ps.CaptureNetwork), ps.RetentionDays,
		string(testFilters), string(pathRules), ps.Timezone, ps.WeekStart,
	)
	return err
}

// --- Shared JSON & condition helpers ---

func marshalMap(m map[string]any) string {
	if len(m) == 0 {
		return "{}"
	}
	b, err := json.Marshal(m)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func unmarshalMap(raw string) map[string]any {
	out := map[string]any{}
	if raw == "" || raw == "{}" {
		return out
	}
	_ = json.Unmarshal([]byte(raw), &out)
	if out == nil {
		return map[string]any{}
	}
	return out
}

func matchSimpleCondition(props map[string]any, prop, op string, target any) bool {
	if props == nil {
		return op == "not_exists"
	}
	val, exists := props[prop]
	op = strings.ToLower(strings.TrimSpace(op))
	switch op {
	case "exists":
		return exists && val != nil
	case "not_exists":
		return !exists || val == nil
	}
	if !exists || val == nil {
		return op == "not_equals"
	}
	actualStr := fmt.Sprint(val)
	targetStr := fmt.Sprint(target)
	switch op {
	case "equals", "eq", "=", "":
		return actualStr == targetStr
	case "not_equals", "neq", "!=":
		return actualStr != targetStr
	case "contains":
		return strings.Contains(strings.ToLower(actualStr), strings.ToLower(targetStr))
	case "not_contains":
		return !strings.Contains(strings.ToLower(actualStr), strings.ToLower(targetStr))
	case "gt", "gte", "lt", "lte":
		af, err1 := toFloat(val)
		tf, err2 := toFloat(target)
		if err1 != nil || err2 != nil {
			return false
		}
		switch op {
		case "gt":
			return af > tf
		case "gte":
			return af >= tf
		case "lt":
			return af < tf
		case "lte":
			return af <= tf
		}
	}
	return false
}

func toFloat(v any) (float64, error) {
	switch x := v.(type) {
	case float64:
		return x, nil
	case float32:
		return float64(x), nil
	case int:
		return float64(x), nil
	case int64:
		return float64(x), nil
	case json.Number:
		return x.Float64()
	case string:
		return strconv.ParseFloat(strings.TrimSpace(x), 64)
	default:
		return 0, fmt.Errorf("not a number")
	}
}

func (s *SQLiteStore) GroupTypeIndex(ctx context.Context, projectID, groupType string) (int, error) {
	groupType = strings.ToLower(strings.TrimSpace(groupType))
	if groupType == "" {
		return 0, fmt.Errorf("%w: empty group type", store.ErrInvalid)
	}
	var idx int
	err := s.db.QueryRowContext(ctx,
		`SELECT group_index FROM group_type_mapping WHERE project_id = ? AND group_type = ?`,
		projectID, groupType,
	).Scan(&idx)
	if err == nil {
		return idx, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	// The next free column; a concurrent insert of the same type wins and
	// is read back.
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO group_type_mapping (project_id, group_type, group_index, created_at)
		 SELECT ?, ?, COALESCE(MAX(group_index) + 1, 0), ? FROM group_type_mapping WHERE project_id = ?
		 HAVING COALESCE(MAX(group_index) + 1, 0) < ?
		 ON CONFLICT DO NOTHING`,
		projectID, groupType, time.Now().UTC().UnixMilli(), projectID, store.MaxGroupTypes,
	)
	if err != nil {
		return 0, err
	}
	err = s.db.QueryRowContext(ctx,
		`SELECT group_index FROM group_type_mapping WHERE project_id = ? AND group_type = ?`,
		projectID, groupType,
	).Scan(&idx)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("%w: a project has at most %d group types", store.ErrConflict, store.MaxGroupTypes)
	}
	return idx, err
}

func (s *SQLiteStore) ListGroupTypes(ctx context.Context, projectID string) ([]store.GroupType, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT group_type, group_index, created_at FROM group_type_mapping WHERE project_id = ? ORDER BY group_index`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []store.GroupType{}
	for rows.Next() {
		var g store.GroupType
		var created int64
		if err := rows.Scan(&g.GroupType, &g.GroupIndex, &created); err != nil {
			return nil, err
		}
		g.CreatedAt = time.UnixMilli(created).UTC()
		out = append(out, g)
	}
	return out, rows.Err()
}

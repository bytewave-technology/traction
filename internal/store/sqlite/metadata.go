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

// --- Users & Sessions ---

func (s *SQLiteStore) CreateUser(ctx context.Context, u *store.User) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO users (id, email, name, password_hash, created_at) VALUES (?, ?, ?, ?, ?)`,
		u.ID, strings.ToLower(strings.TrimSpace(u.Email)), u.Name, u.PasswordHash, u.CreatedAt.UTC().UnixMilli(),
	)
	if isUniqueConstraintErr(err) {
		return store.ErrConflict
	}
	return err
}

func (s *SQLiteStore) GetUserByEmail(ctx context.Context, email string) (*store.User, error) {
	var u store.User
	var createdMs int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, email, name, password_hash, created_at FROM users WHERE email = ?`,
		strings.ToLower(strings.TrimSpace(email)),
	).Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &createdMs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.CreatedAt = time.UnixMilli(createdMs).UTC()
	return &u, nil
}

func (s *SQLiteStore) GetUserByID(ctx context.Context, id string) (*store.User, error) {
	var u store.User
	var createdMs int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, email, name, password_hash, created_at FROM users WHERE id = ?`,
		id,
	).Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &createdMs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.CreatedAt = time.UnixMilli(createdMs).UTC()
	return &u, nil
}

func (s *SQLiteStore) CreateSession(ctx context.Context, sess *store.Session) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (id, user_id, expires_at, created_at) VALUES (?, ?, ?, ?)`,
		sess.ID, sess.UserID, sess.ExpiresAt.UTC().UnixMilli(), sess.CreatedAt.UTC().UnixMilli(),
	)
	return err
}

func (s *SQLiteStore) GetSession(ctx context.Context, tokenHash string) (*store.Session, error) {
	var sess store.Session
	var expiresMs, createdMs int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, user_id, expires_at, created_at FROM sessions WHERE id = ?`,
		tokenHash,
	).Scan(&sess.ID, &sess.UserID, &expiresMs, &createdMs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	sess.ExpiresAt = time.UnixMilli(expiresMs).UTC()
	sess.CreatedAt = time.UnixMilli(createdMs).UTC()
	return &sess, nil
}

func (s *SQLiteStore) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, tokenHash)
	return err
}

func (s *SQLiteStore) DeleteExpiredSessions(ctx context.Context, before time.Time) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at < ?`, before.UTC().UnixMilli())
	return err
}

// --- Organizations & RBAC ---

func (s *SQLiteStore) CreateOrganization(ctx context.Context, org *store.Organization) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	nowMs := org.CreatedAt.UTC().UnixMilli()
	_, err = tx.ExecContext(ctx,
		`INSERT INTO organizations (id, name, slug, owner_id, plan_tier, monthly_event_limit, monthly_replay_limit, stripe_customer_id, stripe_subscription_id, subscription_status, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		org.ID, org.Name, org.Slug, org.OwnerID, org.PlanTier, org.MonthlyEventLimit, org.MonthlyReplayLimit,
		org.StripeCustomerID, org.StripeSubscriptionID, org.SubscriptionStatus, nowMs,
	)
	if isUniqueConstraintErr(err) {
		return store.ErrConflict
	}
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx,
		`INSERT INTO organization_members (organization_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`,
		org.ID, org.OwnerID, store.RoleOwner, nowMs,
	)
	if err != nil {
		return err
	}

	return tx.Commit()
}

func (s *SQLiteStore) GetOrganization(ctx context.Context, orgID string) (*store.Organization, error) {
	var o store.Organization
	var createdMs int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, slug, owner_id, plan_tier, monthly_event_limit, monthly_replay_limit, stripe_customer_id, stripe_subscription_id, subscription_status, created_at
		 FROM organizations WHERE id = ?`,
		orgID,
	).Scan(&o.ID, &o.Name, &o.Slug, &o.OwnerID, &o.PlanTier, &o.MonthlyEventLimit, &o.MonthlyReplayLimit,
		&o.StripeCustomerID, &o.StripeSubscriptionID, &o.SubscriptionStatus, &createdMs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	o.CreatedAt = time.UnixMilli(createdMs).UTC()
	return &o, nil
}

func (s *SQLiteStore) GetOrganizationByStripeCustomer(ctx context.Context, customerID string) (*store.Organization, error) {
	var o store.Organization
	var createdMs int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, slug, owner_id, plan_tier, monthly_event_limit, monthly_replay_limit, stripe_customer_id, stripe_subscription_id, subscription_status, created_at
		 FROM organizations WHERE stripe_customer_id = ?`,
		customerID,
	).Scan(&o.ID, &o.Name, &o.Slug, &o.OwnerID, &o.PlanTier, &o.MonthlyEventLimit, &o.MonthlyReplayLimit,
		&o.StripeCustomerID, &o.StripeSubscriptionID, &o.SubscriptionStatus, &createdMs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	o.CreatedAt = time.UnixMilli(createdMs).UTC()
	return &o, nil
}

func (s *SQLiteStore) ListUserOrganizations(ctx context.Context, userID string) ([]store.Organization, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT o.id, o.name, o.slug, o.owner_id, o.plan_tier, o.monthly_event_limit, o.monthly_replay_limit,
		        o.stripe_customer_id, o.stripe_subscription_id, o.subscription_status, o.created_at, m.role
		 FROM organizations o
		 JOIN organization_members m ON m.organization_id = o.id
		 WHERE m.user_id = ?
		 ORDER BY o.created_at ASC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	orgs := make([]store.Organization, 0)
	for rows.Next() {
		var o store.Organization
		var createdMs int64
		if err := rows.Scan(&o.ID, &o.Name, &o.Slug, &o.OwnerID, &o.PlanTier, &o.MonthlyEventLimit, &o.MonthlyReplayLimit,
			&o.StripeCustomerID, &o.StripeSubscriptionID, &o.SubscriptionStatus, &createdMs, &o.Role); err != nil {
			return nil, err
		}
		o.CreatedAt = time.UnixMilli(createdMs).UTC()
		orgs = append(orgs, o)
	}
	return orgs, rows.Err()
}

func (s *SQLiteStore) UpdateOrganizationBilling(ctx context.Context, orgID, planTier, stripeCustomerID, stripeSubID, status string, eventLimit, replayLimit int64) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE organizations
		 SET plan_tier = ?, stripe_customer_id = COALESCE(NULLIF(?, ''), stripe_customer_id),
		     stripe_subscription_id = ?, subscription_status = ?,
		     monthly_event_limit = ?, monthly_replay_limit = ?
		 WHERE id = ?`,
		planTier, stripeCustomerID, stripeSubID, status, eventLimit, replayLimit, orgID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) UpdateOrganizationStripeCustomer(ctx context.Context, orgID, stripeCustomerID string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE organizations SET stripe_customer_id = ? WHERE id = ?`,
		stripeCustomerID, orgID,
	)
	return err
}

func (s *SQLiteStore) GetMemberRole(ctx context.Context, orgID, userID string) (string, error) {
	var role string
	err := s.db.QueryRowContext(ctx,
		`SELECT role FROM organization_members WHERE organization_id = ? AND user_id = ?`,
		orgID, userID,
	).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", store.ErrNotFound
	}
	return role, err
}

func (s *SQLiteStore) ListOrganizationMembers(ctx context.Context, orgID string) ([]store.OrganizationMember, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT m.organization_id, m.user_id, u.email, u.name, m.role, m.created_at
		 FROM organization_members m
		 JOIN users u ON u.id = m.user_id
		 WHERE m.organization_id = ?
		 ORDER BY m.created_at ASC`,
		orgID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	members := make([]store.OrganizationMember, 0)
	for rows.Next() {
		var m store.OrganizationMember
		var createdMs int64
		if err := rows.Scan(&m.OrganizationID, &m.UserID, &m.Email, &m.Name, &m.Role, &createdMs); err != nil {
			return nil, err
		}
		m.CreatedAt = time.UnixMilli(createdMs).UTC()
		members = append(members, m)
	}
	return members, rows.Err()
}

func (s *SQLiteStore) UpsertOrganizationMember(ctx context.Context, orgID, userID, role string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO organization_members (organization_id, user_id, role, created_at)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT(organization_id, user_id) DO UPDATE SET role = excluded.role`,
		orgID, userID, role, time.Now().UTC().UnixMilli(),
	)
	return err
}

func (s *SQLiteStore) RemoveOrganizationMember(ctx context.Context, orgID, userID string) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM organization_members WHERE organization_id = ? AND user_id = ?`,
		orgID, userID,
	)
	return err
}

// --- Projects ---

func (s *SQLiteStore) CreateProject(ctx context.Context, p *store.Project) error {
	nowMs := p.CreatedAt.UTC().UnixMilli()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO projects (id, organization_id, name, public_write_key, secret_api_key, replay_enabled, allowed_domains, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.OrganizationID, p.Name, p.PublicWriteKey, p.SecretAPIKey, boolToInt(p.ReplayEnabled), p.AllowedDomains, nowMs,
	)
	if isUniqueConstraintErr(err) {
		return store.ErrConflict
	}
	if err != nil {
		return err
	}
	// Seed default environments (production shares the project's primary keys for compatibility).
	defaults := []struct {
		key, name string
		isDef     int
		order     int
		pub, sec  string
	}{
		{"production", "Production", 1, 0, p.PublicWriteKey, p.SecretAPIKey},
		{"staging", "Staging", 0, 1, newRandomKey("pk_stg"), newRandomKey("sk_stg")},
		{"development", "Development", 0, 2, newRandomKey("pk_dev"), newRandomKey("sk_dev")},
	}
	for _, d := range defaults {
		_, _ = s.db.ExecContext(ctx,
			`INSERT OR IGNORE INTO environments (id, project_id, key, name, public_write_key, secret_api_key, is_default, sort_order, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			"env_"+randomHex(8), p.ID, d.key, d.name, d.pub, d.sec, d.isDef, d.order, nowMs,
		)
	}
	return nil
}

func (s *SQLiteStore) GetProject(ctx context.Context, projectID string) (*store.Project, error) {
	var p store.Project
	var replayInt int
	var createdMs int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, organization_id, name, public_write_key, secret_api_key, replay_enabled, allowed_domains, created_at
		 FROM projects WHERE id = ?`,
		projectID,
	).Scan(&p.ID, &p.OrganizationID, &p.Name, &p.PublicWriteKey, &p.SecretAPIKey, &replayInt, &p.AllowedDomains, &createdMs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.ReplayEnabled = replayInt != 0
	p.CreatedAt = time.UnixMilli(createdMs).UTC()
	return &p, nil
}

func (s *SQLiteStore) GetProjectByPublicKey(ctx context.Context, publicKey string) (*store.Project, error) {
	return s.getProjectWhere(ctx, `public_write_key = ?`, publicKey)
}

func (s *SQLiteStore) GetProjectByAPIKey(ctx context.Context, apiKey string) (*store.Project, error) {
	return s.getProjectWhere(ctx, `public_write_key = ? OR secret_api_key = ?`, apiKey, apiKey)
}

func (s *SQLiteStore) getProjectWhere(ctx context.Context, where string, args ...any) (*store.Project, error) {
	var p store.Project
	var replayInt int
	var createdMs int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, organization_id, name, public_write_key, secret_api_key, replay_enabled, allowed_domains, created_at
		 FROM projects WHERE `+where,
		args...,
	).Scan(&p.ID, &p.OrganizationID, &p.Name, &p.PublicWriteKey, &p.SecretAPIKey, &replayInt, &p.AllowedDomains, &createdMs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.ReplayEnabled = replayInt != 0
	p.CreatedAt = time.UnixMilli(createdMs).UTC()
	return &p, nil
}

func (s *SQLiteStore) ListProjects(ctx context.Context, orgID string) ([]store.Project, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, organization_id, name, public_write_key, secret_api_key, replay_enabled, allowed_domains, created_at
		 FROM projects WHERE organization_id = ? ORDER BY created_at ASC`,
		orgID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	projects := make([]store.Project, 0)
	for rows.Next() {
		var p store.Project
		var replayInt int
		var createdMs int64
		if err := rows.Scan(&p.ID, &p.OrganizationID, &p.Name, &p.PublicWriteKey, &p.SecretAPIKey, &replayInt, &p.AllowedDomains, &createdMs); err != nil {
			return nil, err
		}
		p.ReplayEnabled = replayInt != 0
		p.CreatedAt = time.UnixMilli(createdMs).UTC()
		projects = append(projects, p)
	}
	return projects, rows.Err()
}

func (s *SQLiteStore) CountProjects(ctx context.Context, orgID string) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM projects WHERE organization_id = ?`, orgID).Scan(&count)
	return count, err
}

func (s *SQLiteStore) UpdateProject(ctx context.Context, p *store.Project) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE projects SET name = ?, replay_enabled = ?, allowed_domains = ? WHERE id = ? AND organization_id = ?`,
		p.Name, boolToInt(p.ReplayEnabled), p.AllowedDomains, p.ID, p.OrganizationID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) RotateProjectKeys(ctx context.Context, projectID, publicKey, secretKey string) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE projects SET public_write_key = ?, secret_api_key = ? WHERE id = ?`,
		publicKey, secretKey, projectID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return store.ErrNotFound
	}
	// Keep the default (production) environment keys in sync.
	_, _ = s.db.ExecContext(ctx,
		`UPDATE environments SET public_write_key = ?, secret_api_key = ? WHERE project_id = ? AND is_default = 1`,
		publicKey, secretKey, projectID,
	)
	return nil
}

func (s *SQLiteStore) DeleteProject(ctx context.Context, projectID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM projects WHERE id = ?`, projectID)
	return err
}

// --- Feature Flags ---

func (s *SQLiteStore) CreateFeatureFlag(ctx context.Context, f *store.FeatureFlag) error {
	rulesJSON := f.RulesJSON
	if rulesJSON == "" {
		b, err := json.Marshal(f.Rules)
		if err != nil {
			return fmt.Errorf("marshal rules: %w", err)
		}
		if string(b) == "null" {
			rulesJSON = "[]"
		} else {
			rulesJSON = string(b)
		}
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO feature_flags (id, project_id, key, description, enabled, rollout_percentage, rules_json, updated_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		f.ID, f.ProjectID, f.Key, f.Description, boolToInt(f.Enabled), f.RolloutPercentage, rulesJSON,
		f.UpdatedAt.UTC().UnixMilli(), f.CreatedAt.UTC().UnixMilli(),
	)
	if isUniqueConstraintErr(err) {
		return store.ErrConflict
	}
	return err
}

func (s *SQLiteStore) GetFeatureFlag(ctx context.Context, projectID, flagID string) (*store.FeatureFlag, error) {
	var f store.FeatureFlag
	var enabledInt int
	var updatedMs, createdMs int64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, project_id, key, description, enabled, rollout_percentage, rules_json, updated_at, created_at
		 FROM feature_flags WHERE project_id = ? AND id = ?`,
		projectID, flagID,
	).Scan(&f.ID, &f.ProjectID, &f.Key, &f.Description, &enabledInt, &f.RolloutPercentage, &f.RulesJSON, &updatedMs, &createdMs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	f.Enabled = enabledInt != 0
	f.UpdatedAt = time.UnixMilli(updatedMs).UTC()
	f.CreatedAt = time.UnixMilli(createdMs).UTC()
	f.Rules = parseFlagRules(f.RulesJSON)
	return &f, nil
}

func (s *SQLiteStore) ListFeatureFlags(ctx context.Context, projectID string) ([]store.FeatureFlag, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, key, description, enabled, rollout_percentage, rules_json, updated_at, created_at
		 FROM feature_flags WHERE project_id = ? ORDER BY created_at DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	flags := make([]store.FeatureFlag, 0)
	for rows.Next() {
		var f store.FeatureFlag
		var enabledInt int
		var updatedMs, createdMs int64
		if err := rows.Scan(&f.ID, &f.ProjectID, &f.Key, &f.Description, &enabledInt, &f.RolloutPercentage, &f.RulesJSON, &updatedMs, &createdMs); err != nil {
			return nil, err
		}
		f.Enabled = enabledInt != 0
		f.UpdatedAt = time.UnixMilli(updatedMs).UTC()
		f.CreatedAt = time.UnixMilli(createdMs).UTC()
		f.Rules = parseFlagRules(f.RulesJSON)
		flags = append(flags, f)
	}
	return flags, rows.Err()
}

func (s *SQLiteStore) UpdateFeatureFlag(ctx context.Context, f *store.FeatureFlag) error {
	rulesJSON := f.RulesJSON
	if rulesJSON == "" {
		b, err := json.Marshal(f.Rules)
		if err != nil {
			return err
		}
		if string(b) == "null" {
			rulesJSON = "[]"
		} else {
			rulesJSON = string(b)
		}
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE feature_flags
		 SET key = ?, description = ?, enabled = ?, rollout_percentage = ?, rules_json = ?, updated_at = ?
		 WHERE id = ? AND project_id = ?`,
		f.Key, f.Description, boolToInt(f.Enabled), f.RolloutPercentage, rulesJSON, f.UpdatedAt.UTC().UnixMilli(), f.ID, f.ProjectID,
	)
	if isUniqueConstraintErr(err) {
		return store.ErrConflict
	}
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) DeleteFeatureFlag(ctx context.Context, projectID, flagID string) error {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM feature_flags WHERE id = ? AND project_id = ?`,
		flagID, projectID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func parseFlagRules(raw string) []store.FlagRule {
	if raw == "" || raw == "[]" {
		return []store.FlagRule{}
	}
	var rules []store.FlagRule
	if err := json.Unmarshal([]byte(raw), &rules); err != nil || rules == nil {
		return []store.FlagRule{}
	}
	return rules
}

// --- Usage Metering ---

func (s *SQLiteStore) GetUsageMonthly(ctx context.Context, orgID, yearMonth string) (*store.UsageMonthly, error) {
	u := &store.UsageMonthly{
		OrganizationID: orgID,
		YearMonth:      yearMonth,
	}
	err := s.db.QueryRowContext(ctx,
		`SELECT events_count, replays_count FROM usage_monthly WHERE organization_id = ? AND year_month = ?`,
		orgID, yearMonth,
	).Scan(&u.EventsCount, &u.ReplaysCount)
	if errors.Is(err, sql.ErrNoRows) {
		return u, nil
	}
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (s *SQLiteStore) IncrementUsageMonthly(ctx context.Context, orgID, yearMonth string, eventsDelta, replaysDelta int64) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO usage_monthly (organization_id, year_month, events_count, replays_count)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT(organization_id, year_month) DO UPDATE SET
		   events_count = events_count + excluded.events_count,
		   replays_count = replays_count + excluded.replays_count`,
		orgID, yearMonth, eventsDelta, replaysDelta,
	)
	return err
}

// --- Managed Reverse Proxies ---

func (s *SQLiteStore) CreateManagedProxy(ctx context.Context, p *store.ManagedProxy) error {
	var verifiedMs int64
	if p.VerifiedAt != nil {
		verifiedMs = p.VerifiedAt.UTC().UnixMilli()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO managed_proxies (id, organization_id, domain, target_cname, status, last_error, verified_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.OrganizationID, strings.ToLower(strings.TrimSpace(p.Domain)),
		strings.ToLower(strings.TrimSpace(p.TargetCNAME)), p.Status, p.LastError,
		verifiedMs, p.CreatedAt.UTC().UnixMilli(),
	)
	if isUniqueConstraintErr(err) {
		return store.ErrConflict
	}
	return err
}

func (s *SQLiteStore) GetManagedProxy(ctx context.Context, orgID, proxyID string) (*store.ManagedProxy, error) {
	return s.scanManagedProxy(s.db.QueryRowContext(ctx,
		`SELECT id, organization_id, domain, target_cname, status, last_error, verified_at, created_at
		 FROM managed_proxies WHERE organization_id = ? AND id = ?`,
		orgID, proxyID,
	))
}

func (s *SQLiteStore) GetManagedProxyByDomain(ctx context.Context, domain string) (*store.ManagedProxy, error) {
	return s.scanManagedProxy(s.db.QueryRowContext(ctx,
		`SELECT id, organization_id, domain, target_cname, status, last_error, verified_at, created_at
		 FROM managed_proxies WHERE domain = ?`,
		strings.ToLower(strings.TrimSpace(domain)),
	))
}

func (s *SQLiteStore) scanManagedProxy(row *sql.Row) (*store.ManagedProxy, error) {
	var p store.ManagedProxy
	var verifiedMs, createdMs int64
	err := row.Scan(&p.ID, &p.OrganizationID, &p.Domain, &p.TargetCNAME, &p.Status, &p.LastError, &verifiedMs, &createdMs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if verifiedMs > 0 {
		t := time.UnixMilli(verifiedMs).UTC()
		p.VerifiedAt = &t
	}
	p.CreatedAt = time.UnixMilli(createdMs).UTC()
	return &p, nil
}

func (s *SQLiteStore) ListManagedProxies(ctx context.Context, orgID string) ([]store.ManagedProxy, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, organization_id, domain, target_cname, status, last_error, verified_at, created_at
		 FROM managed_proxies WHERE organization_id = ? ORDER BY created_at DESC`,
		orgID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]store.ManagedProxy, 0)
	for rows.Next() {
		var p store.ManagedProxy
		var verifiedMs, createdMs int64
		if err := rows.Scan(&p.ID, &p.OrganizationID, &p.Domain, &p.TargetCNAME, &p.Status, &p.LastError, &verifiedMs, &createdMs); err != nil {
			return nil, err
		}
		if verifiedMs > 0 {
			t := time.UnixMilli(verifiedMs).UTC()
			p.VerifiedAt = &t
		}
		p.CreatedAt = time.UnixMilli(createdMs).UTC()
		list = append(list, p)
	}
	return list, rows.Err()
}

func (s *SQLiteStore) CountManagedProxies(ctx context.Context, orgID string) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM managed_proxies WHERE organization_id = ?`, orgID).Scan(&count)
	return count, err
}

func (s *SQLiteStore) UpdateManagedProxyStatus(ctx context.Context, proxyID, status, lastError string, verifiedAt *time.Time) error {
	var verifiedMs int64
	if verifiedAt != nil {
		verifiedMs = verifiedAt.UTC().UnixMilli()
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE managed_proxies SET status = ?, last_error = ?, verified_at = CASE WHEN ? > 0 THEN ? ELSE verified_at END WHERE id = ?`,
		status, lastError, verifiedMs, verifiedMs, proxyID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) DeleteManagedProxy(ctx context.Context, orgID, proxyID string) error {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM managed_proxies WHERE organization_id = ? AND id = ?`,
		orgID, proxyID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return store.ErrNotFound
	}
	return nil
}

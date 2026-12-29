package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

var accessStatements = []string{
	`CREATE TABLE IF NOT EXISTS access_grants (
		id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		organization_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
		kind TEXT NOT NULL,
		name TEXT NOT NULL,
		client_id TEXT NOT NULL DEFAULT '',
		scopes_json TEXT NOT NULL DEFAULT '[]',
		project_ids_json TEXT NOT NULL DEFAULT '[]',
		token_hint TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL,
		expires_at INTEGER NOT NULL DEFAULT 0,
		last_used_at INTEGER NOT NULL DEFAULT 0,
		revoked_at INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE INDEX IF NOT EXISTS idx_access_grants_org ON access_grants(organization_id, created_at DESC)`,
	`CREATE TABLE IF NOT EXISTS access_tokens (
		token_hash TEXT PRIMARY KEY,
		grant_id TEXT NOT NULL REFERENCES access_grants(id) ON DELETE CASCADE,
		kind TEXT NOT NULL,
		expires_at INTEGER NOT NULL DEFAULT 0,
		used_at INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE INDEX IF NOT EXISTS idx_access_tokens_grant ON access_tokens(grant_id)`,
	`CREATE TABLE IF NOT EXISTS oauth_clients (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		redirect_uris_json TEXT NOT NULL,
		created_at INTEGER NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS oauth_codes (
		code_hash TEXT PRIMARY KEY,
		client_id TEXT NOT NULL,
		redirect_uri TEXT NOT NULL,
		challenge TEXT NOT NULL,
		grant_json TEXT NOT NULL,
		expires_at INTEGER NOT NULL,
		grant_id TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS agent_policies (
		organization_id TEXT PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
		mode TEXT NOT NULL
	)`,
	// The names are kept with each call: what an agent did stays readable
	// after its grant, or the project, is gone.
	`CREATE TABLE IF NOT EXISTS agent_activity (
		id TEXT PRIMARY KEY,
		organization_id TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
		grant_id TEXT NOT NULL,
		grant_name TEXT NOT NULL,
		user_id TEXT NOT NULL,
		user_email TEXT NOT NULL,
		project_id TEXT NOT NULL DEFAULT '',
		project_name TEXT NOT NULL DEFAULT '',
		tool TEXT NOT NULL,
		access TEXT NOT NULL,
		arguments_json TEXT NOT NULL DEFAULT '{}',
		status TEXT NOT NULL,
		message TEXT NOT NULL DEFAULT '',
		duration_ms INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_agent_activity_org ON agent_activity(organization_id, created_at DESC)`,
}

const grantColumns = `g.id, g.user_id, u.email, u.name, g.organization_id, g.kind, g.name, g.client_id, g.scopes_json,
	g.project_ids_json, g.token_hint, g.created_at, g.expires_at, g.last_used_at, g.revoked_at`

func scanGrant(row interface{ Scan(...any) error }) (*store.AccessGrant, error) {
	var g store.AccessGrant
	var scopes, projects string
	var created, expires, used, revoked int64
	err := row.Scan(&g.ID, &g.UserID, &g.UserEmail, &g.UserName, &g.OrganizationID, &g.Kind, &g.Name, &g.ClientID,
		&scopes, &projects, &g.TokenHint, &created, &expires, &used, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	// A list that cannot be read must not become "no limit".
	if err := json.Unmarshal([]byte(scopes), &g.Scopes); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(projects), &g.ProjectIDs); err != nil {
		return nil, err
	}
	g.CreatedAt = time.UnixMilli(created).UTC()
	g.ExpiresAt, g.LastUsedAt, g.RevokedAt = msToTime(expires), msToTime(used), msToTime(revoked)
	return &g, nil
}

func msToTime(ms int64) *time.Time {
	if ms <= 0 {
		return nil
	}
	t := time.UnixMilli(ms).UTC()
	return &t
}

func timeToMs(t *time.Time) int64 {
	if t == nil || t.IsZero() {
		return 0
	}
	return t.UTC().UnixMilli()
}

func insertGrantTx(ctx context.Context, tx *sql.Tx, g *store.AccessGrant, tokens []store.AccessToken) error {
	if g.ProjectIDs == nil {
		g.ProjectIDs = []string{}
	}
	if g.Scopes == nil {
		g.Scopes = []string{}
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO access_grants (id, user_id, organization_id, kind, name, client_id, scopes_json, project_ids_json, token_hint, created_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		g.ID, g.UserID, g.OrganizationID, g.Kind, g.Name, g.ClientID, marshalJSON(g.Scopes, "[]"), marshalJSON(g.ProjectIDs, "[]"),
		g.TokenHint, g.CreatedAt.UTC().UnixMilli(), timeToMs(g.ExpiresAt),
	); err != nil {
		return err
	}
	return insertTokensTx(ctx, tx, g.ID, tokens)
}

func insertTokensTx(ctx context.Context, tx *sql.Tx, grantID string, tokens []store.AccessToken) error {
	for _, t := range tokens {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO access_tokens (token_hash, grant_id, kind, expires_at) VALUES (?, ?, ?, ?)`,
			t.Hash, grantID, t.Kind, timeToMs(&t.ExpiresAt),
		); err != nil {
			return err
		}
	}
	return nil
}

func (s *SQLiteStore) CreateGrant(ctx context.Context, g *store.AccessGrant, tokens ...store.AccessToken) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := insertGrantTx(ctx, tx, g, tokens); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) GetGrant(ctx context.Context, id string) (*store.AccessGrant, error) {
	return scanGrant(s.db.QueryRowContext(ctx,
		`SELECT `+grantColumns+` FROM access_grants g JOIN users u ON u.id = g.user_id WHERE g.id = ?`, id))
}

func (s *SQLiteStore) GetGrantByToken(ctx context.Context, hash string, now time.Time, kinds ...string) (*store.AccessGrant, error) {
	if len(kinds) == 0 {
		return nil, store.ErrNotFound
	}
	nowMs := now.UTC().UnixMilli()
	args := []any{hash, nowMs, nowMs}
	for _, k := range kinds {
		args = append(args, k)
	}
	return scanGrant(s.db.QueryRowContext(ctx,
		`SELECT `+grantColumns+`
		 FROM access_tokens t JOIN access_grants g ON g.id = t.grant_id JOIN users u ON u.id = g.user_id
		 WHERE t.token_hash = ? AND t.used_at = 0 AND (t.expires_at = 0 OR t.expires_at > ?)
		   AND g.revoked_at = 0 AND (g.expires_at = 0 OR g.expires_at > ?)
		   AND t.kind IN (?`+strings.Repeat(", ?", len(kinds)-1)+`)`, args...))
}

func (s *SQLiteStore) ListGrants(ctx context.Context, orgID, userID string, now time.Time) ([]store.AccessGrant, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+grantColumns+` FROM access_grants g JOIN users u ON u.id = g.user_id
		 WHERE g.organization_id = ? AND (? = '' OR g.user_id = ?)
		   AND g.revoked_at = 0 AND (g.expires_at = 0 OR g.expires_at > ?)
		 ORDER BY g.created_at DESC`, orgID, userID, userID, now.UTC().UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]store.AccessGrant, 0)
	for rows.Next() {
		g, err := scanGrant(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *g)
	}
	return list, rows.Err()
}

func (s *SQLiteStore) RevokeGrant(ctx context.Context, id string, at time.Time) error {
	res, err := s.db.ExecContext(ctx, `UPDATE access_grants SET revoked_at = ? WHERE id = ? AND revoked_at = 0`, at.UTC().UnixMilli(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) TouchGrant(ctx context.Context, id string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE access_grants SET last_used_at = ? WHERE id = ?`, at.UTC().UnixMilli(), id)
	return err
}

func (s *SQLiteStore) RotateRefreshToken(ctx context.Context, hash, clientID string, now time.Time, grace time.Duration, grantExpires time.Time, tokens ...store.AccessToken) (*store.AccessGrant, error) {
	nowMs := now.UTC().UnixMilli()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// Spending it first takes the write lock, so two uses at once are ordered.
	res, err := tx.ExecContext(ctx,
		`UPDATE access_tokens SET used_at = ? WHERE token_hash = ? AND kind = ? AND used_at = 0`, nowMs, hash, store.TokenRefresh)
	if err != nil {
		return nil, err
	}
	first, _ := res.RowsAffected()

	var grantID string
	var expires, used int64
	err = tx.QueryRowContext(ctx, `SELECT grant_id, expires_at, used_at FROM access_tokens WHERE token_hash = ? AND kind = ?`,
		hash, store.TokenRefresh).Scan(&grantID, &expires, &used)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	g, err := scanGrant(tx.QueryRowContext(ctx,
		`SELECT `+grantColumns+` FROM access_grants g JOIN users u ON u.id = g.user_id WHERE g.id = ?`, grantID))
	if err != nil {
		return nil, err
	}
	if g.ClientID != clientID || !g.Active(now) || (expires > 0 && expires <= nowMs) {
		return nil, store.ErrNotFound
	}
	if first == 0 && nowMs-used > grace.Milliseconds() {
		if _, err := tx.ExecContext(ctx, `UPDATE access_grants SET revoked_at = ? WHERE id = ?`, nowMs, grantID); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return nil, store.ErrTokenReused
	}
	if err := insertTokensTx(ctx, tx, grantID, tokens); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE access_grants SET expires_at = ? WHERE id = ?`, grantExpires.UTC().UnixMilli(), grantID); err != nil {
		return nil, err
	}
	return g, tx.Commit()
}

func (s *SQLiteStore) CreateOAuthClient(ctx context.Context, c *store.OAuthClient) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO oauth_clients (id, name, redirect_uris_json, created_at) VALUES (?, ?, ?, ?)`,
		c.ID, c.Name, marshalJSON(c.RedirectURIs, "[]"), c.CreatedAt.UTC().UnixMilli())
	return err
}

func (s *SQLiteStore) GetOAuthClient(ctx context.Context, id string) (*store.OAuthClient, error) {
	c := store.OAuthClient{ID: id}
	var uris string
	var created int64
	err := s.db.QueryRowContext(ctx, `SELECT name, redirect_uris_json, created_at FROM oauth_clients WHERE id = ?`, id).Scan(&c.Name, &uris, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c.CreatedAt = time.UnixMilli(created).UTC()
	return &c, json.Unmarshal([]byte(uris), &c.RedirectURIs)
}

// codeGrant is the part of a grant a code carries.
type codeGrant struct {
	UserID         string   `json:"user_id"`
	OrganizationID string   `json:"organization_id"`
	Name           string   `json:"name"`
	Scopes         []string `json:"scopes"`
	ProjectIDs     []string `json:"project_ids"`
}

func (s *SQLiteStore) SaveOAuthCode(ctx context.Context, c *store.OAuthCode) error {
	g := codeGrant{c.Grant.UserID, c.Grant.OrganizationID, c.Grant.Name, c.Grant.Scopes, c.Grant.ProjectIDs}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO oauth_codes (code_hash, client_id, redirect_uri, challenge, grant_json, expires_at) VALUES (?, ?, ?, ?, ?, ?)`,
		c.Hash, c.ClientID, c.RedirectURI, c.Challenge, marshalJSON(g, "{}"), c.ExpiresAt.UTC().UnixMilli())
	return err
}

func (s *SQLiteStore) GetOAuthCode(ctx context.Context, hash string) (*store.OAuthCode, error) {
	c := store.OAuthCode{Hash: hash}
	var raw string
	var expires int64
	err := s.db.QueryRowContext(ctx, `SELECT client_id, redirect_uri, challenge, grant_json, expires_at FROM oauth_codes WHERE code_hash = ?`, hash).
		Scan(&c.ClientID, &c.RedirectURI, &c.Challenge, &raw, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var g codeGrant
	if err := json.Unmarshal([]byte(raw), &g); err != nil {
		return nil, err
	}
	c.Grant = store.AccessGrant{UserID: g.UserID, OrganizationID: g.OrganizationID, Name: g.Name, Scopes: g.Scopes, ProjectIDs: g.ProjectIDs, ClientID: c.ClientID}
	c.ExpiresAt = time.UnixMilli(expires).UTC()
	return &c, nil
}

func (s *SQLiteStore) SpendOAuthCode(ctx context.Context, hash string, now time.Time, g *store.AccessGrant, tokens ...store.AccessToken) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE oauth_codes SET grant_id = ? WHERE code_hash = ? AND grant_id = '' AND expires_at > ?`,
		g.ID, hash, now.UTC().UnixMilli())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var spent string
		err := tx.QueryRowContext(ctx, `SELECT grant_id FROM oauth_codes WHERE code_hash = ?`, hash).Scan(&spent)
		if err != nil || spent == "" {
			return store.ErrNotFound
		}
		if _, err := tx.ExecContext(ctx, `UPDATE access_grants SET revoked_at = ? WHERE id = ? AND revoked_at = 0`, now.UTC().UnixMilli(), spent); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		return store.ErrTokenReused
	}
	if err := insertGrantTx(ctx, tx, g, tokens); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) AgentPolicy(ctx context.Context, orgID string) (string, error) {
	var mode string
	err := s.db.QueryRowContext(ctx, `SELECT mode FROM agent_policies WHERE organization_id = ?`, orgID).Scan(&mode)
	if errors.Is(err, sql.ErrNoRows) {
		return "full", nil
	}
	return mode, err
}

func (s *SQLiteStore) SetAgentPolicy(ctx context.Context, orgID, mode string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO agent_policies (organization_id, mode) VALUES (?, ?) ON CONFLICT(organization_id) DO UPDATE SET mode = excluded.mode`, orgID, mode)
	return err
}

func (s *SQLiteStore) RecordAgentActivity(ctx context.Context, a *store.AgentActivity) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO agent_activity (id, organization_id, grant_id, grant_name, user_id, user_email, project_id, project_name, tool, access, arguments_json, status, message, duration_ms, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.OrganizationID, a.GrantID, a.GrantName, a.UserID, a.UserEmail, a.ProjectID, a.ProjectName, a.Tool, a.Access,
		a.Arguments, a.Status, a.Message, a.DurationMs, a.CreatedAt.UTC().UnixMilli())
	return err
}

func (s *SQLiteStore) ListAgentActivity(ctx context.Context, q store.ActivityQuery) ([]store.AgentActivity, error) {
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 50
	}
	where, args := `organization_id = ?`, []any{q.OrganizationID}
	if q.UserID != "" {
		where, args = where+` AND user_id = ?`, append(args, q.UserID)
	}
	if q.GrantID != "" {
		where, args = where+` AND grant_id = ?`, append(args, q.GrantID)
	}
	if q.ChangesOnly {
		where += ` AND access != 'read'`
	}
	if !q.Before.IsZero() {
		where, args = where+` AND created_at < ?`, append(args, q.Before.UTC().UnixMilli())
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, organization_id, grant_id, grant_name, user_id, user_email, project_id, project_name, tool, access, arguments_json, status, message, duration_ms, created_at
		 FROM agent_activity WHERE `+where+` ORDER BY created_at DESC, rowid DESC LIMIT ?`, append(args, q.Limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]store.AgentActivity, 0)
	for rows.Next() {
		var a store.AgentActivity
		var created int64
		if err := rows.Scan(&a.ID, &a.OrganizationID, &a.GrantID, &a.GrantName, &a.UserID, &a.UserEmail, &a.ProjectID, &a.ProjectName,
			&a.Tool, &a.Access, &a.Arguments, &a.Status, &a.Message, &a.DurationMs, &created); err != nil {
			return nil, err
		}
		a.CreatedAt = time.UnixMilli(created).UTC()
		list = append(list, a)
	}
	return list, rows.Err()
}

func (s *SQLiteStore) PruneAccess(ctx context.Context, now, activityBefore time.Time) error {
	nowMs := now.UTC().UnixMilli()
	weekAgo := now.AddDate(0, 0, -7).UTC().UnixMilli()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`DELETE FROM access_tokens WHERE expires_at > 0 AND expires_at < ?`, []any{nowMs}},
		{`DELETE FROM oauth_codes WHERE expires_at < ?`, []any{weekAgo}},
		{`DELETE FROM access_grants WHERE (revoked_at > 0 AND revoked_at < ?) OR (expires_at > 0 AND expires_at < ?)`, []any{weekAgo, weekAgo}},
		{`DELETE FROM oauth_clients WHERE created_at < ? AND id NOT IN (SELECT client_id FROM access_grants)`, []any{weekAgo}},
		{`DELETE FROM agent_activity WHERE created_at < ?`, []any{activityBefore.UTC().UnixMilli()}},
	} {
		if _, err := s.db.ExecContext(ctx, q.sql, q.args...); err != nil {
			return err
		}
	}
	return nil
}

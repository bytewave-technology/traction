package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

// --- Error Tracking & Source Maps ---

func (s *SQLiteStore) IngestErrorEvent(ctx context.Context, ev *store.ErrorEvent, errType, title, culprit, fingerprint string) (*store.ErrorIssue, bool, error) {
	now := ev.Timestamp.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	nowMs := now.UnixMilli()

	// Link to matching session replay if present.
	if ev.ReplayID == "" && ev.SessionID != "" {
		_ = s.db.QueryRowContext(ctx,
			`SELECT id FROM replays WHERE project_id = ? AND session_id = ? LIMIT 1`,
			ev.ProjectID, ev.SessionID,
		).Scan(&ev.ReplayID)
	}

	var issueID string
	var status string
	err := s.db.QueryRowContext(ctx,
		`SELECT id, status FROM error_issues WHERE project_id = ? AND fingerprint = ?`,
		ev.ProjectID, fingerprint,
	).Scan(&issueID, &status)

	isNew := false
	if errors.Is(err, sql.ErrNoRows) {
		isNew = true
		issueID = "err_" + randomHex(8)
		_, insErr := s.db.ExecContext(ctx,
			`INSERT INTO error_issues (id, project_id, fingerprint, type, title, culprit, status, release, first_seen_at, last_seen_at, occurrences)
			 VALUES (?, ?, ?, ?, ?, ?, 'open', ?, ?, ?, 1)`,
			issueID, ev.ProjectID, fingerprint, errType, title, culprit, ev.Release, nowMs, nowMs,
		)
		if insErr != nil {
			return nil, false, insErr
		}
	} else if err != nil {
		return nil, false, err
	} else {
		newStatus := status
		if status == "resolved" {
			newStatus = "open" // regression!
		}
		_, _ = s.db.ExecContext(ctx,
			`UPDATE error_issues SET occurrences = occurrences + 1, first_seen_at = MIN(first_seen_at, ?), last_seen_at = MAX(last_seen_at, ?), release = CASE WHEN ? != '' THEN ? ELSE release END, status = ? WHERE id = ?`,
			nowMs, nowMs, ev.Release, ev.Release, newStatus, issueID,
		)
	}

	ev.IssueID = issueID
	if ev.ID == "" {
		ev.ID = "eev_" + randomHex(8)
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO error_events (id, issue_id, project_id, message, stack_trace, frames_json, distinct_id, session_id, replay_id, url, browser, os, release, active_flags_json, context_json, timestamp)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ev.ID, issueID, ev.ProjectID, ev.Message, ev.StackTrace, marshalJSON(ev.Frames, "[]"),
		ev.DistinctID, ev.SessionID, ev.ReplayID, ev.URL, ev.Browser, ev.OS, ev.Release,
		marshalMap(ev.ActiveFlags), marshalMap(ev.Context), nowMs,
	)
	if err != nil {
		return nil, false, err
	}

	// Mark linked replay as has_errors.
	if ev.SessionID != "" {
		_, _ = s.db.ExecContext(ctx, `UPDATE replays SET has_errors = 1 WHERE project_id = ? AND session_id = ?`, ev.ProjectID, ev.SessionID)
	}

	issue, _, err := s.GetErrorIssue(ctx, ev.ProjectID, issueID)
	return issue, isNew, err
}

func (s *SQLiteStore) ListErrorIssues(ctx context.Context, projectID, status, search string, limit int) ([]store.ErrorIssue, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	where := `WHERE i.project_id = ?`
	args := []any{projectID}
	if status != "" && status != "all" {
		where += ` AND i.status = ?`
		args = append(args, status)
	}
	if q := strings.TrimSpace(search); q != "" {
		like := "%" + q + "%"
		where += ` AND (i.title LIKE ? OR i.type LIKE ? OR i.culprit LIKE ?)`
		args = append(args, like, like, like)
	}
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx,
		`SELECT i.id, i.project_id, i.fingerprint, i.type, i.title, i.culprit, i.status, i.release,
		        i.first_seen_at, i.last_seen_at, i.occurrences,
		        (SELECT COUNT(DISTINCT e.distinct_id) FROM error_events e WHERE e.issue_id = i.id AND e.distinct_id != '') AS users
		 FROM error_issues i `+where+` ORDER BY i.last_seen_at DESC LIMIT ?`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]store.ErrorIssue, 0)
	for rows.Next() {
		var iss store.ErrorIssue
		var firstMs, lastMs int64
		if err := rows.Scan(&iss.ID, &iss.ProjectID, &iss.Fingerprint, &iss.Type, &iss.Title, &iss.Culprit, &iss.Status, &iss.Release, &firstMs, &lastMs, &iss.Occurrences, &iss.AffectedUsers); err != nil {
			return nil, err
		}
		iss.FirstSeenAt = time.UnixMilli(firstMs).UTC()
		iss.LastSeenAt = time.UnixMilli(lastMs).UTC()
		out = append(out, iss)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) GetErrorIssue(ctx context.Context, projectID, issueID string) (*store.ErrorIssue, []store.ErrorEvent, error) {
	var iss store.ErrorIssue
	var firstMs, lastMs int64
	err := s.db.QueryRowContext(ctx,
		`SELECT i.id, i.project_id, i.fingerprint, i.type, i.title, i.culprit, i.status, i.release,
		        i.first_seen_at, i.last_seen_at, i.occurrences,
		        (SELECT COUNT(DISTINCT e.distinct_id) FROM error_events e WHERE e.issue_id = i.id AND e.distinct_id != '')
		 FROM error_issues i WHERE i.project_id = ? AND i.id = ?`,
		projectID, issueID,
	).Scan(&iss.ID, &iss.ProjectID, &iss.Fingerprint, &iss.Type, &iss.Title, &iss.Culprit, &iss.Status, &iss.Release, &firstMs, &lastMs, &iss.Occurrences, &iss.AffectedUsers)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, store.ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	iss.FirstSeenAt = time.UnixMilli(firstMs).UTC()
	iss.LastSeenAt = time.UnixMilli(lastMs).UTC()

	eRows, err := s.db.QueryContext(ctx,
		`SELECT id, issue_id, project_id, message, stack_trace, frames_json, distinct_id, session_id, replay_id, url, browser, os, release, active_flags_json, context_json, timestamp
		 FROM error_events WHERE project_id = ? AND issue_id = ? ORDER BY timestamp DESC LIMIT 50`,
		projectID, issueID,
	)
	if err != nil {
		return &iss, nil, err
	}
	defer eRows.Close()

	events := make([]store.ErrorEvent, 0)
	flagCorr := map[string]map[string]int64{}
	for eRows.Next() {
		var ev store.ErrorEvent
		var framesRaw, flagsRaw, ctxRaw string
		var tsMs int64
		if err := eRows.Scan(&ev.ID, &ev.IssueID, &ev.ProjectID, &ev.Message, &ev.StackTrace, &framesRaw, &ev.DistinctID, &ev.SessionID, &ev.ReplayID, &ev.URL, &ev.Browser, &ev.OS, &ev.Release, &flagsRaw, &ctxRaw, &tsMs); err != nil {
			continue
		}
		_ = json.Unmarshal([]byte(framesRaw), &ev.Frames)
		ev.ActiveFlags = unmarshalMap(flagsRaw)
		ev.Context = unmarshalMap(ctxRaw)
		ev.Timestamp = time.UnixMilli(tsMs).UTC()
		events = append(events, ev)

		for fk, fv := range ev.ActiveFlags {
			if flagCorr[fk] == nil {
				flagCorr[fk] = map[string]int64{}
			}
			flagCorr[fk][fmt.Sprint(fv)]++
		}
	}
	iss.FlagCorrelation = flagCorr
	return &iss, events, nil
}

func (s *SQLiteStore) UpdateErrorIssueStatus(ctx context.Context, projectID, issueID, status string) error {
	if status != "open" && status != "resolved" && status != "ignored" {
		return fmt.Errorf("invalid issue status %q", status)
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE error_issues SET status = ? WHERE project_id = ? AND id = ?`,
		status, projectID, issueID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) SaveSourceMap(ctx context.Context, sm *store.SourceMapRecord, content []byte) error {
	safeProj := safeIDRe.ReplaceAllString(sm.ProjectID, "_")
	safeRel := safeIDRe.ReplaceAllString(sm.Release, "_")
	safeFile := safeIDRe.ReplaceAllString(sm.Filename, "_")
	relPath := filepath.Join("_sourcemaps", safeProj, safeRel, safeFile+".map")
	fullPath := filepath.Join(s.replayDir, relPath)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(fullPath, content, 0o644); err != nil {
		return err
	}
	sm.StoragePath = relPath
	sm.SizeBytes = int64(len(content))
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO source_maps (id, project_id, release, filename, storage_path, size_bytes, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(project_id, release, filename) DO UPDATE SET
		   storage_path = excluded.storage_path, size_bytes = excluded.size_bytes, created_at = excluded.created_at`,
		sm.ID, sm.ProjectID, sm.Release, sm.Filename, sm.StoragePath, sm.SizeBytes, sm.CreatedAt.UTC().UnixMilli(),
	)
	return err
}

func (s *SQLiteStore) ListSourceMaps(ctx context.Context, projectID, release string) ([]store.SourceMapRecord, error) {
	q := `SELECT id, project_id, release, filename, storage_path, size_bytes, created_at FROM source_maps WHERE project_id = ?`
	args := []any{projectID}
	if release != "" {
		q += ` AND release = ?`
		args = append(args, release)
	}
	q += ` ORDER BY created_at DESC`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]store.SourceMapRecord, 0)
	for rows.Next() {
		var r store.SourceMapRecord
		var creMs int64
		if err := rows.Scan(&r.ID, &r.ProjectID, &r.Release, &r.Filename, &r.StoragePath, &r.SizeBytes, &creMs); err != nil {
			continue
		}
		r.CreatedAt = time.UnixMilli(creMs).UTC()
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) LoadSourceMapContent(ctx context.Context, projectID, release, filename string) ([]byte, error) {
	var path string
	err := s.db.QueryRowContext(ctx,
		`SELECT storage_path FROM source_maps WHERE project_id = ? AND release = ? AND filename = ?`,
		projectID, release, filename,
	).Scan(&path)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(s.replayDir, path))
}

// --- Surveys ---

func (s *SQLiteStore) ListSurveys(ctx context.Context, projectID string) ([]store.Survey, error) {
	return s.listSurveysWhere(ctx, `WHERE s.project_id = ?`, projectID)
}

func (s *SQLiteStore) ListActiveSurveys(ctx context.Context, projectID string) ([]store.Survey, error) {
	return s.listSurveysWhere(ctx, `WHERE s.project_id = ? AND s.active = 1`, projectID)
}

func (s *SQLiteStore) listSurveysWhere(ctx context.Context, where string, args ...any) ([]store.Survey, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT s.id, s.project_id, s.name, s.description, s.active, s.questions_json, s.targeting_json,
		        (SELECT COUNT(*) FROM survey_responses r WHERE r.survey_id = s.id) AS cnt,
		        s.created_at, s.updated_at
		 FROM surveys s `+where+` ORDER BY s.created_at DESC`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]store.Survey, 0)
	for rows.Next() {
		var sv store.Survey
		var actInt int
		var qRaw, tRaw string
		var creMs, updMs int64
		if err := rows.Scan(&sv.ID, &sv.ProjectID, &sv.Name, &sv.Description, &actInt, &qRaw, &tRaw, &sv.ResponseCount, &creMs, &updMs); err != nil {
			return nil, err
		}
		sv.Active = actInt != 0
		_ = json.Unmarshal([]byte(qRaw), &sv.Questions)
		_ = json.Unmarshal([]byte(tRaw), &sv.Targeting)
		sv.CreatedAt = time.UnixMilli(creMs).UTC()
		sv.UpdatedAt = time.UnixMilli(updMs).UTC()
		out = append(out, sv)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) GetSurvey(ctx context.Context, projectID, surveyID string) (*store.Survey, error) {
	list, err := s.listSurveysWhere(ctx, `WHERE s.project_id = ? AND s.id = ?`, projectID, surveyID)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, store.ErrNotFound
	}
	return &list[0], nil
}

func (s *SQLiteStore) CreateSurvey(ctx context.Context, sv *store.Survey) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO surveys (id, project_id, name, description, active, questions_json, targeting_json, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sv.ID, sv.ProjectID, sv.Name, sv.Description, boolToInt(sv.Active),
		marshalJSON(sv.Questions, "[]"), marshalJSON(sv.Targeting, "{}"),
		sv.CreatedAt.UTC().UnixMilli(), sv.UpdatedAt.UTC().UnixMilli(),
	)
	return err
}

func (s *SQLiteStore) UpdateSurvey(ctx context.Context, sv *store.Survey) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE surveys SET name = ?, description = ?, active = ?, questions_json = ?, targeting_json = ?, updated_at = ?
		 WHERE project_id = ? AND id = ?`,
		sv.Name, sv.Description, boolToInt(sv.Active), marshalJSON(sv.Questions, "[]"), marshalJSON(sv.Targeting, "{}"),
		sv.UpdatedAt.UTC().UnixMilli(), sv.ProjectID, sv.ID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) DeleteSurvey(ctx context.Context, projectID, surveyID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM surveys WHERE project_id = ? AND id = ?`, projectID, surveyID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) RecordSurveyResponse(ctx context.Context, r *store.SurveyResponse) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO survey_responses (id, survey_id, project_id, distinct_id, session_id, answers_json, active_flags_json, url, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.SurveyID, r.ProjectID, r.DistinctID, r.SessionID,
		marshalMap(r.Answers), marshalMap(r.ActiveFlags), r.URL, r.CreatedAt.UTC().UnixMilli(),
	)
	return err
}

func (s *SQLiteStore) ListSurveyResponses(ctx context.Context, projectID, surveyID string, limit int) ([]store.SurveyResponse, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, survey_id, project_id, distinct_id, session_id, answers_json, active_flags_json, url, created_at
		 FROM survey_responses WHERE project_id = ? AND survey_id = ? ORDER BY created_at DESC LIMIT ?`,
		projectID, surveyID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]store.SurveyResponse, 0)
	for rows.Next() {
		var r store.SurveyResponse
		var ansRaw, flagsRaw string
		var creMs int64
		if err := rows.Scan(&r.ID, &r.SurveyID, &r.ProjectID, &r.DistinctID, &r.SessionID, &ansRaw, &flagsRaw, &r.URL, &creMs); err != nil {
			continue
		}
		r.Answers = unmarshalMap(ansRaw)
		r.ActiveFlags = unmarshalMap(flagsRaw)
		r.CreatedAt = time.UnixMilli(creMs).UTC()
		out = append(out, r)
	}
	return out, rows.Err()
}

// --- Webhooks ---

func (s *SQLiteStore) ListWebhooks(ctx context.Context, projectID string) ([]store.Webhook, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, name, url, secret, format, events_json, enabled, last_status, last_error, last_fired_at, created_at
		 FROM webhooks WHERE project_id = ? ORDER BY created_at DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]store.Webhook, 0)
	for rows.Next() {
		var w store.Webhook
		var evRaw string
		var enInt int
		var firedMs, creMs int64
		if err := rows.Scan(&w.ID, &w.ProjectID, &w.Name, &w.URL, &w.Secret, &w.Format, &evRaw, &enInt, &w.LastStatus, &w.LastError, &firedMs, &creMs); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(evRaw), &w.Events)
		w.Enabled = enInt != 0
		if firedMs > 0 {
			t := time.UnixMilli(firedMs).UTC()
			w.LastFiredAt = &t
		}
		w.CreatedAt = time.UnixMilli(creMs).UTC()
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) CreateWebhook(ctx context.Context, w *store.Webhook) error {
	if w.Format == "" {
		w.Format = "json"
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO webhooks (id, project_id, name, url, secret, format, events_json, enabled, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		w.ID, w.ProjectID, w.Name, w.URL, w.Secret, w.Format, marshalJSON(w.Events, "[]"), boolToInt(w.Enabled), w.CreatedAt.UTC().UnixMilli(),
	)
	return err
}

func (s *SQLiteStore) UpdateWebhook(ctx context.Context, w *store.Webhook) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE webhooks SET name = ?, url = ?, secret = ?, format = ?, events_json = ?, enabled = ? WHERE project_id = ? AND id = ?`,
		w.Name, w.URL, w.Secret, w.Format, marshalJSON(w.Events, "[]"), boolToInt(w.Enabled), w.ProjectID, w.ID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) DeleteWebhook(ctx context.Context, projectID, hookID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM webhooks WHERE project_id = ? AND id = ?`, projectID, hookID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) RecordWebhookDelivery(ctx context.Context, hookID string, status int, lastErr string, firedAt time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE webhooks SET last_status = ?, last_error = ?, last_fired_at = ? WHERE id = ?`,
		status, lastErr, firedAt.UTC().UnixMilli(), hookID,
	)
	return err
}

// --- Retention Pruning, Online Backup & Session Timeline ---

func (s *SQLiteStore) PruneExpiredData(ctx context.Context, defaultRetentionDays int) (int64, int64, error) {
	if defaultRetentionDays <= 0 {
		return 0, 0, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM projects`)
	if err != nil {
		return 0, 0, err
	}
	var projIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			projIDs = append(projIDs, id)
		}
	}
	rows.Close()

	var totalEv, totalRep int64
	for _, pid := range projIDs {
		days := defaultRetentionDays
		if ps, err := s.GetProjectSettings(ctx, pid); err == nil && ps.RetentionDays > 0 {
			days = ps.RetentionDays
		}
		cutoffMs := time.Now().UTC().AddDate(0, 0, -days).UnixMilli()

		if res, err := s.db.ExecContext(ctx, `DELETE FROM events WHERE project_id = ? AND timestamp < ?`, pid, cutoffMs); err == nil {
			n, _ := res.RowsAffected()
			totalEv += n
		}
		_, _ = s.db.ExecContext(ctx, `DELETE FROM error_events WHERE project_id = ? AND timestamp < ?`, pid, cutoffMs)

		// Delete replay files before DB rows.
		rRows, err := s.db.QueryContext(ctx, `SELECT id, storage_path FROM replays WHERE project_id = ? AND started_at < ?`, pid, cutoffMs)
		if err == nil {
			var ids []string
			for rRows.Next() {
				var rid, sp string
				if err := rRows.Scan(&rid, &sp); err == nil {
					ids = append(ids, rid)
					_ = os.Remove(filepath.Join(s.replayDir, sp))
				}
			}
			rRows.Close()
			for _, rid := range ids {
				if _, err := s.db.ExecContext(ctx, `DELETE FROM replays WHERE id = ?`, rid); err == nil {
					totalRep++
				}
			}
		}
	}
	return totalEv, totalRep, nil
}

func (s *SQLiteStore) BackupDatabase(ctx context.Context, destPath string) error {
	if s.dbPath == ":memory:" {
		return fmt.Errorf("cannot backup in-memory database")
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	_ = os.Remove(destPath)
	safe := strings.ReplaceAll(destPath, "'", "''")
	_, err := s.db.ExecContext(ctx, fmt.Sprintf(`VACUUM INTO '%s'`, safe))
	return err
}

func (s *SQLiteStore) ListSessionTimeline(ctx context.Context, projectID, sessionID string) ([]store.Event, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, event_name, distinct_id, session_id, url, pathname, referrer,
		        utm_source, utm_medium, utm_campaign, device_type, browser, os, country, properties_json, timestamp
		 FROM events WHERE project_id = ? AND session_id = ? ORDER BY timestamp ASC LIMIT 500`,
		projectID, sessionID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]store.Event, 0)
	for rows.Next() {
		var e store.Event
		var tsMs int64
		if err := rows.Scan(&e.ID, &e.ProjectID, &e.EventName, &e.DistinctID, &e.SessionID, &e.URL, &e.Pathname, &e.Referrer,
			&e.UTMSource, &e.UTMMedium, &e.UTMCampaign, &e.DeviceType, &e.Browser, &e.OS, &e.Country, &e.PropertiesJSON, &tsMs); err != nil {
			continue
		}
		e.Timestamp = time.UnixMilli(tsMs).UTC()
		out = append(out, e)
	}
	return out, rows.Err()
}

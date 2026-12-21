package sqlite

import (
	"bufio"
	"compress/gzip"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

var safeIDRe = regexp.MustCompile(`[^a-zA-Z0-9_-]`)

var replayFileMu sync.Mutex

// AppendReplayEvents persists rrweb snapshots as concatenated gzip NDJSON streams on disk
// and updates replay metadata in SQLite. Returns (replay, isNewSession, error).
func (s *SQLiteStore) AppendReplayEvents(ctx context.Context, projectID, sessionID, distinctID string, events []json.RawMessage, hasErrors bool, startedAt, endedAt time.Time) (*store.Replay, bool, error) {
	if len(events) == 0 {
		return nil, false, fmt.Errorf("empty replay events")
	}

	safeProj := safeIDRe.ReplaceAllString(projectID, "_")
	safeSess := safeIDRe.ReplaceAllString(sessionID, "_")
	if safeSess == "" {
		safeSess = randomHex(8)
	}

	relPath := filepath.Join(safeProj, safeSess+".ndjson.gz")
	fullPath := filepath.Join(s.replayDir, relPath)

	replayFileMu.Lock()
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		replayFileMu.Unlock()
		return nil, false, fmt.Errorf("mkdir replay dir: %w", err)
	}
	f, err := os.OpenFile(fullPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		replayFileMu.Unlock()
		return nil, false, fmt.Errorf("open replay file: %w", err)
	}
	gz := gzip.NewWriter(f)
	for _, ev := range events {
		if _, err := gz.Write(ev); err != nil {
			_ = gz.Close()
			_ = f.Close()
			replayFileMu.Unlock()
			return nil, false, err
		}
		if _, err := gz.Write([]byte("\n")); err != nil {
			_ = gz.Close()
			_ = f.Close()
			replayFileMu.Unlock()
			return nil, false, err
		}
	}
	if err := gz.Close(); err != nil {
		_ = f.Close()
		replayFileMu.Unlock()
		return nil, false, err
	}
	if err := f.Close(); err != nil {
		replayFileMu.Unlock()
		return nil, false, err
	}
	replayFileMu.Unlock()

	now := time.Now().UTC()
	if startedAt.IsZero() {
		startedAt = now
	}
	if endedAt.IsZero() || endedAt.Before(startedAt) {
		endedAt = startedAt
	}

	// Check if replay row already exists for (project_id, session_id)
	var existing store.Replay
	var existStartMs, existEndMs, existCreatedMs int64
	var existErrInt int
	err = s.db.QueryRowContext(ctx,
		`SELECT id, project_id, session_id, distinct_id, started_at, ended_at, duration_ms, events_count, has_errors, storage_path, created_at
		 FROM replays WHERE project_id = ? AND session_id = ?`,
		projectID, sessionID,
	).Scan(&existing.ID, &existing.ProjectID, &existing.SessionID, &existing.DistinctID, &existStartMs, &existEndMs,
		&existing.DurationMs, &existing.EventsCount, &existErrInt, &existing.StoragePath, &existCreatedMs)

	if errors.Is(err, sql.ErrNoRows) {
		rep := &store.Replay{
			ID:          "rep_" + randomHex(10),
			ProjectID:   projectID,
			SessionID:   sessionID,
			DistinctID:  distinctID,
			StartedAt:   startedAt.UTC(),
			EndedAt:     endedAt.UTC(),
			DurationMs:  endedAt.Sub(startedAt).Milliseconds(),
			EventsCount: len(events),
			HasErrors:   hasErrors,
			StoragePath: relPath,
			CreatedAt:   now,
		}
		_, insErr := s.db.ExecContext(ctx,
			`INSERT INTO replays (id, project_id, session_id, distinct_id, started_at, ended_at, duration_ms, events_count, has_errors, storage_path, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			rep.ID, rep.ProjectID, rep.SessionID, rep.DistinctID,
			rep.StartedAt.UnixMilli(), rep.EndedAt.UnixMilli(), rep.DurationMs,
			rep.EventsCount, boolToInt(rep.HasErrors), rep.StoragePath, rep.CreatedAt.UnixMilli(),
		)
		if insErr != nil {
			return nil, false, insErr
		}
		return rep, true, nil
	}
	if err != nil {
		return nil, false, err
	}

	newStart := time.UnixMilli(existStartMs).UTC()
	if startedAt.Before(newStart) {
		newStart = startedAt.UTC()
	}
	newEnd := time.UnixMilli(existEndMs).UTC()
	if endedAt.After(newEnd) {
		newEnd = endedAt.UTC()
	}
	newDur := newEnd.Sub(newStart).Milliseconds()
	newCount := existing.EventsCount + len(events)
	newErr := (existErrInt != 0) || hasErrors

	_, err = s.db.ExecContext(ctx,
		`UPDATE replays
		 SET started_at = ?, ended_at = ?, duration_ms = ?, events_count = ?, has_errors = ?
		 WHERE id = ?`,
		newStart.UnixMilli(), newEnd.UnixMilli(), newDur, newCount, boolToInt(newErr), existing.ID,
	)
	if err != nil {
		return nil, false, err
	}

	existing.StartedAt = newStart
	existing.EndedAt = newEnd
	existing.DurationMs = newDur
	existing.EventsCount = newCount
	existing.HasErrors = newErr
	existing.CreatedAt = time.UnixMilli(existCreatedMs).UTC()
	return &existing, false, nil
}

func (s *SQLiteStore) ListReplays(ctx context.Context, projectID string, start, end time.Time, limit int) ([]store.Replay, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, session_id, distinct_id, started_at, ended_at, duration_ms, events_count, has_errors, storage_path, created_at
		 FROM replays
		 WHERE project_id = ? AND started_at >= ? AND started_at <= ?
		 ORDER BY started_at DESC
		 LIMIT ?`,
		projectID, start.UTC().UnixMilli(), end.UTC().UnixMilli(), limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	replays := make([]store.Replay, 0)
	for rows.Next() {
		var r store.Replay
		var startMs, endMs, createdMs int64
		var errInt int
		if err := rows.Scan(&r.ID, &r.ProjectID, &r.SessionID, &r.DistinctID, &startMs, &endMs,
			&r.DurationMs, &r.EventsCount, &errInt, &r.StoragePath, &createdMs); err != nil {
			return nil, err
		}
		r.StartedAt = time.UnixMilli(startMs).UTC()
		r.EndedAt = time.UnixMilli(endMs).UTC()
		r.CreatedAt = time.UnixMilli(createdMs).UTC()
		r.HasErrors = errInt != 0
		replays = append(replays, r)
	}
	return replays, rows.Err()
}

func (s *SQLiteStore) GetReplay(ctx context.Context, projectID, replayID string) (*store.Replay, error) {
	var r store.Replay
	var startMs, endMs, createdMs int64
	var errInt int
	err := s.db.QueryRowContext(ctx,
		`SELECT id, project_id, session_id, distinct_id, started_at, ended_at, duration_ms, events_count, has_errors, storage_path, created_at
		 FROM replays
		 WHERE project_id = ? AND id = ?`,
		projectID, replayID,
	).Scan(&r.ID, &r.ProjectID, &r.SessionID, &r.DistinctID, &startMs, &endMs,
		&r.DurationMs, &r.EventsCount, &errInt, &r.StoragePath, &createdMs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	r.StartedAt = time.UnixMilli(startMs).UTC()
	r.EndedAt = time.UnixMilli(endMs).UTC()
	r.CreatedAt = time.UnixMilli(createdMs).UTC()
	r.HasErrors = errInt != 0
	return &r, nil
}

func (s *SQLiteStore) ReadReplayEvents(ctx context.Context, replay *store.Replay) ([]json.RawMessage, error) {
	fullPath := filepath.Join(s.replayDir, replay.StoragePath)
	f, err := os.Open(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return []json.RawMessage{}, nil
		}
		return nil, err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	// Support multi-stream concatenated gzip chunks appended over the life of a session.
	gz.Multistream(true)

	events := make([]json.RawMessage, 0, replay.EventsCount)
	reader := bufio.NewReaderSize(gz, 256*1024)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			trimmed := trimNewlines(line)
			if len(trimmed) > 0 {
				cp := make([]byte, len(trimmed))
				copy(cp, trimmed)
				events = append(events, json.RawMessage(cp))
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	return events, nil
}

func trimNewlines(b []byte) []byte {
	for len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == '\r' || b[len(b)-1] == ' ') {
		b = b[:len(b)-1]
	}
	return b
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

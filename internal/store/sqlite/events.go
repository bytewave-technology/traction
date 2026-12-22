package sqlite

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

func (s *SQLiteStore) InsertEventsBatch(ctx context.Context, events []store.Event) error {
	if len(events) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx,
		`INSERT INTO events (
			id, project_id, event_name, distinct_id, session_id,
			url, pathname, referrer, utm_source, utm_medium, utm_campaign,
			device_type, browser, os, country, properties_json, timestamp,
			group_0, group_1, group_2, group_3, group_4
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO NOTHING`, // An event sent again is stored once.
	)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, e := range events {
		props := e.PropertiesJSON
		if props == "" {
			props = "{}"
		}
		if _, err := stmt.ExecContext(ctx,
			e.ID, e.ProjectID, e.EventName, e.DistinctID, e.SessionID,
			e.URL, e.Pathname, e.Referrer, e.UTMSource, e.UTMMedium, e.UTMCampaign,
			e.DeviceType, e.Browser, e.OS, e.Country, props, e.Timestamp.UTC().UnixMilli(),
			e.Groups[0], e.Groups[1], e.Groups[2], e.Groups[3], e.Groups[4],
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (s *SQLiteStore) QueryEvents(ctx context.Context, q store.EventQuery) (*store.EventListResult, error) {
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 50
	}
	if q.Offset < 0 {
		q.Offset = 0
	}

	where := []string{"project_id = ?", "timestamp >= ?", "timestamp <= ?"}
	args := []any{q.ProjectID, q.Start.UTC().UnixMilli(), q.End.UTC().UnixMilli()}

	if q.EventName != "" {
		where = append(where, "event_name = ?")
		args = append(args, q.EventName)
	}
	if q.DistinctID != "" {
		where = append(where, "distinct_id LIKE ?")
		args = append(args, "%"+q.DistinctID+"%")
	}
	if q.Search != "" {
		where = append(where, "(event_name LIKE ? OR distinct_id LIKE ? OR pathname LIKE ? OR properties_json LIKE ?)")
		like := "%" + q.Search + "%"
		args = append(args, like, like, like, like)
	}

	whereClause := strings.Join(where, " AND ")

	var total int64
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM events WHERE "+whereClause, args...).Scan(&total); err != nil {
		return nil, err
	}

	queryArgs := append(append([]any{}, args...), q.Limit, q.Offset)
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id, event_name, distinct_id, session_id,
		        url, pathname, referrer, utm_source, utm_medium, utm_campaign,
		        device_type, browser, os, country, properties_json, timestamp
		 FROM events
		 WHERE `+whereClause+`
		 ORDER BY timestamp DESC
		 LIMIT ? OFFSET ?`,
		queryArgs...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := make([]store.Event, 0)
	for rows.Next() {
		var e store.Event
		var tsMs int64
		if err := rows.Scan(
			&e.ID, &e.ProjectID, &e.EventName, &e.DistinctID, &e.SessionID,
			&e.URL, &e.Pathname, &e.Referrer, &e.UTMSource, &e.UTMMedium, &e.UTMCampaign,
			&e.DeviceType, &e.Browser, &e.OS, &e.Country, &e.PropertiesJSON, &tsMs,
		); err != nil {
			return nil, err
		}
		e.Timestamp = time.UnixMilli(tsMs).UTC()
		events = append(events, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &store.EventListResult{Events: events, Total: total}, nil
}

func (s *SQLiteStore) ListEventNames(ctx context.Context, projectID string, start, end time.Time) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT event_name, COUNT(*) AS cnt
		 FROM events
		 WHERE project_id = ? AND timestamp >= ? AND timestamp <= ?
		 GROUP BY event_name
		 ORDER BY cnt DESC
		 LIMIT 100`,
		projectID, start.UTC().UnixMilli(), end.UTC().UnixMilli(),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	names := make([]string, 0)
	for rows.Next() {
		var name string
		var cnt int64
		if err := rows.Scan(&name, &cnt); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

func startOfISOWeek(t time.Time) time.Time {
	t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	weekday := int(t.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	return t.AddDate(0, 0, -(weekday - 1))
}

func calcDeltaPct(current, prev float64) float64 {
	if prev == 0 {
		if current == 0 {
			return 0
		}
		return 100
	}
	return round1(((current - prev) / prev) * 100.0)
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func median(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	cp := append([]float64(nil), vals...)
	sort.Float64s(cp)
	mid := len(cp) / 2
	if len(cp)%2 == 0 {
		return (cp[mid-1] + cp[mid]) / 2
	}
	return cp[mid]
}

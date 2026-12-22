package server

import (
	"testing"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

func TestRangesStartAtTheProjectsMidnight(t *testing.T) {
	saoPaulo, err := store.ParseTimezone("America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}
	// 01:00Z on 1 January is still 31 December, 22:00, in São Paulo.
	now := time.Date(2027, 1, 1, 1, 0, 0, 0, time.UTC)
	for r, want := range map[string][2]string{
		"7d":   {"2026-12-26T00:00:00Z", "2026-12-25T03:00:00Z"},
		"2w":   {"2026-12-19T00:00:00Z", "2026-12-18T03:00:00Z"},
		"1m":   {"2026-12-02T00:00:00Z", "2026-12-02T03:00:00Z"},
		"1y":   {"2026-01-02T00:00:00Z", "2026-01-01T03:00:00Z"},
		"mtd":  {"2027-01-01T00:00:00Z", "2026-12-01T03:00:00Z"},
		"ytd":  {"2027-01-01T00:00:00Z", "2026-01-01T03:00:00Z"},
		"24h":  {"2026-12-31T01:00:00Z", "2026-12-31T01:00:00Z"},
		"what": {"2026-12-03T00:00:00Z", "2026-12-02T03:00:00Z"},
	} {
		for i, loc := range []*time.Location{time.UTC, saoPaulo} {
			start, end := parseTimeRange(store.Calendar{Loc: loc, WeekStart: time.Monday}, r, now)
			if got := start.UTC().Format(time.RFC3339); got != want[i] || !end.Equal(now) {
				t.Errorf("%s in %s starts at %s, want %s (ends %s)", r, loc, got, want[i], end)
			}
		}
	}
}

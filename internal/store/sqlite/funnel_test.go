package sqlite_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

func TestFunnelCountsALaterVisitThatConverted(t *testing.T) {
	bundle, projID := setupTestBundle(t)
	ctx := context.Background()
	now := time.Now().UTC()
	ev := func(id, name, who string, ago time.Duration) store.Event {
		return store.Event{ID: id, ProjectID: projID, EventName: name, DistinctID: who, SessionID: "s_" + id, Timestamp: now.Add(-ago)}
	}
	day := 24 * time.Hour
	if err := bundle.Events.InsertEventsBatch(ctx, []store.Event{
		// Looked around three weeks ago, came back yesterday and signed up.
		ev("1", "$pageview", "ana", 21*day), ev("2", "$pageview", "ana", day), ev("3", "signup", "ana", day-time.Minute),
		// Signed up, but too long after the only visit.
		ev("4", "$pageview", "bob", 21*day), ev("5", "signup", "bob", day),
		// Never signed up. One of them was recorded.
		ev("6", "$pageview", "cid", 2*day), ev("7", "$pageview", "dan", 2*day),
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := bundle.Replays.AppendReplayEvents(ctx, projID, "s_7", "dan", []json.RawMessage{json.RawMessage(`{}`)}, false, now.Add(-2*day), now.Add(-2*day+time.Minute)); err != nil {
		t.Fatal(err)
	}
	report, err := bundle.Analytics.QueryFunnel(ctx, store.FunnelQuery{
		ProjectID: projID, Steps: []string{"$pageview", "signup"}, Start: now.Add(-30 * day), End: now, WindowSeconds: 7 * 86400,
	})
	if err != nil {
		t.Fatal(err)
	}
	steps := report.Overall.Steps
	if steps[0].UsersCount != 4 || steps[1].UsersCount != 1 {
		t.Fatalf("want 4 visitors and 1 signup, got %d and %d", steps[0].UsersCount, steps[1].UsersCount)
	}
	if steps[1].MedianTimeSeconds != 60 {
		t.Fatalf("want 60 seconds from the visit that converted, got %v", steps[1].MedianTimeSeconds)
	}
	if got := report.DropOffIDs[1]; !slices.Equal(got, []string{"s_7"}) {
		t.Fatalf("want only the recorded visit, got %v", got)
	}
}

func TestDeletingADashboardDeletesItsInsights(t *testing.T) {
	bundle, projID := setupTestBundle(t)
	ctx := context.Background()
	now := time.Now().UTC()
	if err := bundle.Analytics.CreateDashboard(ctx, &store.Dashboard{ID: "d1", ProjectID: projID, Name: "Growth", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	for id, dash := range map[string]string{"i1": "d1", "i2": ""} {
		if err := bundle.Analytics.CreateInsight(ctx, &store.Insight{ID: id, ProjectID: projID, DashboardID: dash, Name: id, Kind: "trends", ColSpan: 1, CreatedAt: now, UpdatedAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	if err := bundle.Analytics.DeleteDashboard(ctx, projID, "d1"); err != nil {
		t.Fatal(err)
	}
	if _, err := bundle.Analytics.GetInsight(ctx, projID, "i1"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the dashboard's insight is still there: %v", err)
	}
	if _, err := bundle.Analytics.GetInsight(ctx, projID, "i2"); err != nil {
		t.Fatalf("an insight of no dashboard went with it: %v", err)
	}
}

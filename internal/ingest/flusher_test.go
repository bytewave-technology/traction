package ingest

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

type mockEventStore struct {
	mu      sync.Mutex
	batches [][]store.Event
	total   int
}

func (m *mockEventStore) InsertEventsBatch(ctx context.Context, events []store.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := make([]store.Event, len(events))
	copy(cp, events)
	m.batches = append(m.batches, cp)
	m.total += len(cp)
	return nil
}

func (m *mockEventStore) QueryWebAnalytics(ctx context.Context, projectID string, start, end time.Time) (*store.WebAnalyticsReport, error) {
	return nil, nil
}
func (m *mockEventStore) QueryEvents(ctx context.Context, q store.EventQuery) (*store.EventListResult, error) {
	return nil, nil
}
func (m *mockEventStore) ListEventNames(ctx context.Context, projectID string, start, end time.Time) ([]string, error) {
	return nil, nil
}
func (m *mockEventStore) QueryFunnel(ctx context.Context, projectID string, steps []string, start, end time.Time) (*store.FunnelReport, error) {
	return nil, nil
}
func (m *mockEventStore) QueryRetention(ctx context.Context, projectID string, start, end time.Time, weeks int) (*store.RetentionReport, error) {
	return nil, nil
}

func TestBatchFlusherThresholdAndGracefulShutdown(t *testing.T) {
	ms := &mockEventStore{}
	// Long flush interval so threshold + shutdown drain are explicitly tested.
	flusher := NewBatchFlusher(ms, 50, 10*time.Second)

	events := make([]store.Event, 125)
	for i := range events {
		events[i] = store.Event{
			ID:        "ev_" + time.Now().Format("150405.000"),
			ProjectID: "prj_test",
			EventName: "$pageview",
			Timestamp: time.Now().UTC(),
		}
	}

	accepted := flusher.Enqueue(events)
	if accepted != 125 {
		t.Fatalf("expected 125 accepted events, got %d", accepted)
	}

	// Wait briefly for the first two 50-event threshold batches to flush automatically.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		ms.mu.Lock()
		tot := ms.total
		ms.mu.Unlock()
		if tot >= 100 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	ms.mu.Lock()
	if ms.total != 100 {
		ms.mu.Unlock()
		t.Fatalf("expected 100 events flushed on threshold before shutdown, got %d", ms.total)
	}
	ms.mu.Unlock()

	// Graceful shutdown must drain the remaining 25 buffered events immediately.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := flusher.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown failed: %v", err)
	}

	ms.mu.Lock()
	defer ms.mu.Unlock()
	if ms.total != 125 {
		t.Fatalf("expected all 125 events flushed after graceful shutdown, got %d", ms.total)
	}
	if flusher.Stats().TotalFlushed != 125 {
		t.Fatalf("expected stats TotalFlushed=125, got %d", flusher.Stats().TotalFlushed)
	}
}

func TestBatchFlusherIntervalFlush(t *testing.T) {
	ms := &mockEventStore{}
	flusher := NewBatchFlusher(ms, 500, 60*time.Millisecond)
	defer flusher.Shutdown(context.Background())

	flusher.Enqueue([]store.Event{
		{ID: "ev_1", ProjectID: "prj_1", EventName: "signup", Timestamp: time.Now().UTC()},
		{ID: "ev_2", ProjectID: "prj_1", EventName: "signup", Timestamp: time.Now().UTC()},
	})

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		ms.mu.Lock()
		tot := ms.total
		ms.mu.Unlock()
		if tot == 2 {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for interval flush")
}

func TestCookielessDistinctID(t *testing.T) {
	day1 := time.Date(2026, 5, 10, 10, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 5, 11, 10, 0, 0, 0, time.UTC)

	idA := CookielessDistinctID("prj_1", "203.0.113.10", "Mozilla/5.0", day1)
	idB := CookielessDistinctID("prj_1", "203.0.113.10", "Mozilla/5.0", day1)
	idNextDay := CookielessDistinctID("prj_1", "203.0.113.10", "Mozilla/5.0", day2)
	idOtherProj := CookielessDistinctID("prj_2", "203.0.113.10", "Mozilla/5.0", day1)

	if idA != idB {
		t.Fatalf("expected stable same-day cookieless ID, got %s vs %s", idA, idB)
	}
	if idA == idNextDay {
		t.Fatalf("expected cookieless ID to rotate across UTC days")
	}
	if idA == idOtherProj {
		t.Fatalf("expected cookieless ID to be scoped per project")
	}
}

package metering_test

import (
	"context"
	"testing"
	"time"

	"github.com/traction-analytics/traction/internal/metering"
	"github.com/traction-analytics/traction/internal/store"
	"github.com/traction-analytics/traction/internal/store/sqlite"
)

func orgWithLimits(t *testing.T, events, replays int64) (*store.Bundle, *store.Organization) {
	t.Helper()
	bundle, err := sqlite.Open(":memory:", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bundle.Close() })
	ctx := context.Background()
	now := time.Now().UTC()
	u := &store.User{ID: "usr_1", Email: "a@test.dev", Name: "A", PasswordHash: "x", CreatedAt: now}
	if err := bundle.Meta.CreateUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	org := &store.Organization{
		ID: "org_1", Name: "T", Slug: "t", OwnerID: u.ID, PlanTier: store.PlanFree, SubscriptionStatus: "active",
		MonthlyEventLimit: events, MonthlyReplayLimit: replays, CreatedAt: now,
	}
	if err := bundle.Meta.CreateOrganization(ctx, org); err != nil {
		t.Fatal(err)
	}
	return bundle, org
}

func TestEventQuotaIsEnforcedAndKeptAcrossRestarts(t *testing.T) {
	bundle, org := orgWithLimits(t, 10, 2)
	ctx := context.Background()
	m := metering.NewMeter(bundle.Meta, false)

	check := func(n int64, wantAllowed bool, wantCurrent int64) {
		t.Helper()
		ok, cur, limit, err := m.CheckAndRecordEvents(ctx, org, n)
		if err != nil || ok != wantAllowed || cur != wantCurrent || limit != 10 {
			t.Fatalf("record %d: allowed=%v current=%d limit=%d err=%v; want allowed=%v current=%d", n, ok, cur, limit, err, wantAllowed, wantCurrent)
		}
	}
	check(6, true, 6)
	check(5, false, 6) // a refused batch counts nothing
	check(4, true, 10)
	check(1, false, 10)

	// Replays: only a new session counts.
	for i, tc := range []struct {
		isNew   bool
		allowed bool
		current int64
	}{{true, true, 1}, {false, true, 1}, {true, true, 2}, {true, false, 2}} {
		ok, cur, _, err := m.CheckAndRecordReplay(ctx, org, tc.isNew)
		if err != nil || ok != tc.allowed || cur != tc.current {
			t.Fatalf("replay %d: allowed=%v current=%d err=%v", i, ok, cur, err)
		}
	}

	// Shutdown writes the month down; a new meter starts from it.
	if err := m.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	u, err := bundle.Meta.GetUsageMonthly(ctx, org.ID, metering.CurrentYearMonth())
	if err != nil || u.EventsCount != 10 || u.ReplaysCount != 2 {
		t.Fatalf("stored usage = %+v, %v", u, err)
	}
	m2 := metering.NewMeter(bundle.Meta, false)
	defer m2.Shutdown(ctx)
	if ok, cur, _, _ := m2.CheckAndRecordEvents(ctx, org, 1); ok || cur != 10 {
		t.Errorf("after restart: allowed=%v current=%d; the quota must hold", ok, cur)
	}
	got, _ := m2.GetUsage(ctx, org.ID, "")
	if got.EventsCount != 10 {
		t.Errorf("usage after restart = %+v", got)
	}
}

func TestSelfHostedHasNoQuota(t *testing.T) {
	bundle, org := orgWithLimits(t, 1, 1)
	ctx := context.Background()
	m := metering.NewMeter(bundle.Meta, true)
	defer m.Shutdown(ctx)
	if ok, cur, _, _ := m.CheckAndRecordEvents(ctx, org, 50); !ok || cur != 50 {
		t.Errorf("self-hosted refused events: current=%d", cur)
	}
	for i := 0; i < 3; i++ {
		if ok, _, _, _ := m.CheckAndRecordReplay(ctx, org, true); !ok {
			t.Errorf("self-hosted refused replay %d", i)
		}
	}
	// Still counted, for the usage page.
	if u, _ := m.GetUsage(ctx, org.ID, ""); u.EventsCount != 50 || u.ReplaysCount != 3 {
		t.Errorf("usage = %+v", u)
	}
}

func TestFlushAddsOnlyWhatIsNew(t *testing.T) {
	bundle, org := orgWithLimits(t, 0, 0)
	ctx := context.Background()
	m := metering.NewMeter(bundle.Meta, false)
	defer m.Shutdown(ctx)
	_, _, _, _ = m.CheckAndRecordEvents(ctx, org, 7)
	if err := m.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	if err := m.Flush(ctx); err != nil { // nothing new: nothing added twice
		t.Fatal(err)
	}
	_, _, _, _ = m.CheckAndRecordEvents(ctx, org, 3)
	if err := m.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	if u, _ := bundle.Meta.GetUsageMonthly(ctx, org.ID, metering.CurrentYearMonth()); u.EventsCount != 10 {
		t.Errorf("stored events = %d, want 10", u.EventsCount)
	}
}

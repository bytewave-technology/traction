package sqlite_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/traction-analytics/traction/internal/store"
	"github.com/traction-analytics/traction/internal/store/sqlite"
)

func setupTestBundle(t *testing.T) (*store.Bundle, string) {
	t.Helper()
	bundle, err := sqlite.Open(":memory:", t.TempDir())
	if err != nil {
		t.Fatalf("open sqlite memory: %v", err)
	}
	t.Cleanup(func() { _ = bundle.Close() })

	ctx := context.Background()
	now := time.Now().UTC()
	u := &store.User{ID: "usr_1", Email: "a@test.dev", Name: "Alice", PasswordHash: "x", CreatedAt: now}
	if err := bundle.Meta.CreateUser(ctx, u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	org := &store.Organization{
		ID: "org_1", Name: "Test", Slug: "test", OwnerID: u.ID,
		PlanTier: store.PlanFree, MonthlyEventLimit: 100000, MonthlyReplayLimit: 500,
		SubscriptionStatus: "active", CreatedAt: now,
	}
	if err := bundle.Meta.CreateOrganization(ctx, org); err != nil {
		t.Fatalf("create org: %v", err)
	}
	proj := &store.Project{
		ID: "prj_1", OrganizationID: org.ID, Name: "Prod",
		PublicWriteKey: "pk_test_1", SecretAPIKey: "sk_test_1",
		ReplayEnabled: true, CreatedAt: now,
	}
	if err := bundle.Meta.CreateProject(ctx, proj); err != nil {
		t.Fatalf("create project: %v", err)
	}
	return bundle, proj.ID
}

func TestFunnelCalculation(t *testing.T) {
	bundle, projID := setupTestBundle(t)
	ctx := context.Background()
	base := time.Now().UTC().Add(-2 * time.Hour)

	events := []store.Event{
		// User 1: completes all 3 steps in order
		{ID: "e1", ProjectID: projID, EventName: "$pageview", DistinctID: "u1", Timestamp: base},
		{ID: "e2", ProjectID: projID, EventName: "signup_started", DistinctID: "u1", Timestamp: base.Add(30 * time.Second)},
		{ID: "e3", ProjectID: projID, EventName: "checkout_done", DistinctID: "u1", Timestamp: base.Add(90 * time.Second)},

		// User 2: completes step 1 and step 2 only
		{ID: "e4", ProjectID: projID, EventName: "$pageview", DistinctID: "u2", Timestamp: base.Add(1 * time.Minute)},
		{ID: "e5", ProjectID: projID, EventName: "signup_started", DistinctID: "u2", Timestamp: base.Add(2 * time.Minute)},

		// User 3: completes step 1 only, plus out-of-order checkout_done BEFORE pageview (must NOT count as step 3)
		{ID: "e6", ProjectID: projID, EventName: "checkout_done", DistinctID: "u3", Timestamp: base.Add(-10 * time.Minute)},
		{ID: "e7", ProjectID: projID, EventName: "$pageview", DistinctID: "u3", Timestamp: base.Add(3 * time.Minute)},

		// User 4: completes all 3 steps
		{ID: "e8", ProjectID: projID, EventName: "$pageview", DistinctID: "u4", Timestamp: base.Add(4 * time.Minute)},
		{ID: "e9", ProjectID: projID, EventName: "signup_started", DistinctID: "u4", Timestamp: base.Add(5 * time.Minute)},
		{ID: "e10", ProjectID: projID, EventName: "checkout_done", DistinctID: "u4", Timestamp: base.Add(6 * time.Minute)},
	}

	if err := bundle.Events.InsertEventsBatch(ctx, events); err != nil {
		t.Fatalf("insert events: %v", err)
	}

	full, err := bundle.Analytics.QueryFunnel(ctx, store.FunnelQuery{
		ProjectID: projID,
		Steps:     []string{"$pageview", "signup_started", "checkout_done"},
		Start:     base.Add(-1 * time.Hour),
		End:       time.Now().UTC(),
		OrderMode: "strict",
	})
	if err != nil {
		t.Fatalf("query funnel: %v", err)
	}
	report := full.Overall
	if len(report.Steps) != 3 {
		t.Fatalf("expected 3 funnel steps, got %d", len(report.Steps))
	}

	if report.Steps[0].UsersCount != 4 || report.Steps[0].ConversionRate != 100.0 {
		t.Fatalf("unexpected step 0: %+v", report.Steps[0])
	}
	if report.Steps[1].UsersCount != 3 || report.Steps[1].ConversionRate != 75.0 || report.Steps[1].DropOffRate != 25.0 {
		t.Fatalf("unexpected step 1: %+v", report.Steps[1])
	}
	if report.Steps[2].UsersCount != 2 || report.Steps[2].ConversionRate != 50.0 {
		t.Fatalf("unexpected step 2: %+v", report.Steps[2])
	}
	if report.OverallConversion != 50.0 {
		t.Fatalf("expected overall conversion 50.0%%, got %.1f%%", report.OverallConversion)
	}
}

func TestRetentionCohorts(t *testing.T) {
	bundle, projID := setupTestBundle(t)
	ctx := context.Background()

	// Construct events across 3 consecutive Monday-aligned weeks
	now := time.Now().UTC()
	weekday := int(now.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	thisMonday := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, time.UTC).AddDate(0, 0, -(weekday - 1))
	w0 := thisMonday.AddDate(0, 0, -14)
	w1 := thisMonday.AddDate(0, 0, -7)
	w2 := thisMonday

	var events []store.Event
	add := func(uid string, ts time.Time) {
		events = append(events, store.Event{
			ID:         fmt.Sprintf("ev_%s_%d", uid, ts.UnixNano()),
			ProjectID:  projID,
			EventName:  "$pageview",
			DistinctID: uid,
			Timestamp:  ts,
		})
	}

	// Cohort W0: 4 users (u1..u4)
	// W+1 retained: u1, u2 (50%)
	// W+2 retained: u1 (25%)
	add("u1", w0)
	add("u2", w0)
	add("u3", w0)
	add("u4", w0)
	add("u1", w1)
	add("u2", w1)
	add("u1", w2)

	// Cohort W1: 2 new users (u5, u6)
	// W+1 retained: u5 (50%)
	add("u5", w1)
	add("u6", w1)
	add("u5", w2)

	if err := bundle.Events.InsertEventsBatch(ctx, events); err != nil {
		t.Fatalf("insert retention events: %v", err)
	}

	rep, err := bundle.Analytics.QueryRetention(ctx, store.RetentionQuery{
		ProjectID:   projID,
		Start:       w0.AddDate(0, 0, -7),
		End:         w2.Add(24 * time.Hour),
		Granularity: "week",
		Periods:     8,
	})
	if err != nil {
		t.Fatalf("query retention: %v", err)
	}
	if len(rep.Cohorts) != 2 {
		t.Fatalf("expected 2 cohorts, got %d (%+v)", len(rep.Cohorts), rep.Cohorts)
	}

	c0 := rep.Cohorts[0]
	if c0.CohortSize != 4 || len(c0.Retention) < 3 {
		t.Fatalf("unexpected cohort 0: %+v", c0)
	}
	if c0.Retention[0] != 100.0 || c0.Retention[1] != 50.0 || c0.Retention[2] != 25.0 {
		t.Fatalf("expected [100, 50, 25] for cohort 0, got %+v", c0.Retention)
	}

	c1 := rep.Cohorts[1]
	if c1.CohortSize != 2 || len(c1.Retention) < 2 {
		t.Fatalf("unexpected cohort 1: %+v", c1)
	}
	if c1.Retention[0] != 100.0 || c1.Retention[1] != 50.0 {
		t.Fatalf("expected [100, 50] for cohort 1, got %+v", c1.Retention)
	}
}

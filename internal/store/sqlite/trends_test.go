package sqlite_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

// workspaceBundle has two workspaces in prj_a: ws_1 (pro) with u1, an
// internal account, and u2; ws_2 (free) with u3.
func workspaceBundle(t *testing.T) (*store.Bundle, time.Time) {
	t.Helper()
	bundle := explorerBundle(t, ":memory:")
	ctx := context.Background()
	now := time.Now().UTC().Add(-time.Hour)

	idx, err := bundle.Identity.GroupTypeIndex(ctx, "prj_a", "workspace")
	if err != nil || idx != 0 {
		t.Fatalf("group type index = %d, %v", idx, err)
	}
	for key, plan := range map[string]string{"ws_1": "pro", "ws_2": "free"} {
		if err := bundle.Identity.UpsertGroup(ctx, &store.Group{ProjectID: "prj_a", GroupType: "workspace", GroupKey: key, Properties: map[string]any{"plan": plan}, UpdatedAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	for did, email := range map[string]string{"u1": "a@hangar.io", "u2": "b@client.com", "u3": "c@client.com"} {
		if _, err := bundle.Identity.UpsertPerson(ctx, "prj_a", did, map[string]any{"email": email}, now); err != nil {
			t.Fatal(err)
		}
	}

	var evs []store.Event
	add := func(did, ws, name, path string) {
		ev := store.Event{
			ID: fmt.Sprintf("ev_t%d", len(evs)), ProjectID: "prj_a", EventName: name,
			DistinctID: did, SessionID: "s_" + did, Pathname: path, PropertiesJSON: `{}`,
			Timestamp: now.Add(time.Duration(len(evs)) * time.Second),
		}
		ev.Groups[0] = ws
		evs = append(evs, ev)
	}
	add("u1", "ws_1", "signup", "/")
	add("u1", "ws_1", "deploy", "/")
	add("u1", "ws_1", "deploy", "/")
	add("u2", "ws_1", "signup", "/")
	add("u2", "ws_1", "deploy", "/")
	add("u3", "ws_2", "signup", "/")
	add("u2", "ws_1", "$pageview", "/w/ws_1/p/9")
	add("u3", "ws_2", "$pageview", "/w/ws_2/p/1")
	if err := bundle.Events.InsertEventsBatch(ctx, evs); err != nil {
		t.Fatal(err)
	}
	return bundle, now
}

func trends(t *testing.T, b *store.Bundle, q store.TrendsQuery) *store.TrendsReport {
	t.Helper()
	q.ProjectID = "prj_a"
	q.End = time.Now().UTC()
	q.Start = q.End.AddDate(0, 0, -7)
	rep, err := b.Analytics.QueryTrends(context.Background(), q)
	if err != nil {
		t.Fatalf("trends: %v", err)
	}
	return rep
}

func totals(rep *store.TrendsReport) map[string]float64 {
	out := map[string]float64{}
	for _, s := range rep.Series {
		key := s.Label
		if s.BreakdownValue != "" {
			key += " " + s.BreakdownValue
		}
		if s.Compare != "" {
			key += " " + s.Compare
		}
		out[key] = s.Total
	}
	return out
}

func TestTrendsCountWorkspacesFormulasAndFilters(t *testing.T) {
	b, _ := workspaceBundle(t)
	ctx := context.Background()

	got := totals(trends(t, b, store.TrendsQuery{Series: []store.TrendSeries{
		{Event: "signup"},
		{Event: "signup", Math: "unique_groups", MathGroupType: "workspace"},
		{Event: "deploy", Math: "unique_users"},
		{Event: "signup", Math: "unique_users"},
	}, Formulas: []string{"C / D * 100"}}))
	want := map[string]float64{"A": 3, "B": 2, "C": 2, "D": 3, "C / D * 100": 66.67}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v (all: %v)", k, got[k], v, got)
		}
	}

	// Internal accounts out.
	ps, _ := b.Identity.GetProjectSettings(ctx, "prj_a")
	ps.TestAccountFilters = []store.PropertyFilter{{Source: "person", Property: "email", Operator: "not_contains", Value: "@hangar.io"}}
	ps.PathCleaningRules = []store.PathCleaningRule{{Regex: `/w/[^/]+/p/[^/]+`, Alias: "/w/:workspace/p/:project"}}
	if err := b.Identity.UpsertProjectSettings(ctx, ps); err != nil {
		t.Fatal(err)
	}
	if got := totals(trends(t, b, store.TrendsQuery{Series: []store.TrendSeries{{Event: "signup"}}, FilterTestAccounts: true})); got["A"] != 2 {
		t.Errorf("signups without test accounts = %v, want 2", got["A"])
	}

	// Group property filter and breakdown.
	if got := totals(trends(t, b, store.TrendsQuery{
		Series:  []store.TrendSeries{{Event: "signup"}},
		Filters: []store.PropertyFilter{{Source: "group", GroupType: "workspace", Property: "plan", Operator: "equals", Value: "pro"}},
	})); got["A"] != 2 {
		t.Errorf("signups in pro workspaces = %v, want 2", got["A"])
	}
	if got := totals(trends(t, b, store.TrendsQuery{Series: []store.TrendSeries{{Event: "signup"}}, Breakdown: "group:workspace:plan"})); got["A pro"] != 2 || got["A free"] != 1 {
		t.Errorf("signups by plan = %v", got)
	}

	// Path cleaning folds both workspace URLs into one path; a regex filter
	// keeps one of them.
	if got := totals(trends(t, b, store.TrendsQuery{Series: []store.TrendSeries{{Event: "$pageview"}}, Breakdown: "$pathname"})); got["A /w/:workspace/p/:project"] != 2 || len(got) != 1 {
		t.Errorf("pageviews by cleaned path = %v", got)
	}
	if got := totals(trends(t, b, store.TrendsQuery{
		Series:  []store.TrendSeries{{Event: "$pageview"}},
		Filters: []store.PropertyFilter{{Property: "$pathname", Operator: "regex", Value: "^/w/ws_1"}},
	})); got["A"] != 1 {
		t.Errorf("pageviews matching regex = %v, want 1", got["A"])
	}

	// The previous week had nothing.
	rep := trends(t, b, store.TrendsQuery{Series: []store.TrendSeries{{Event: "signup"}}, CompareToPrevious: true})
	if got := totals(rep); got["A"] != 3 || got["A previous"] != 0 {
		t.Errorf("compare = %v", got)
	}
	for _, s := range rep.Series {
		if len(s.Points) != len(rep.Buckets) {
			t.Errorf("series %s %s has %d points for %d buckets", s.Label, s.Compare, len(s.Points), len(rep.Buckets))
		}
	}

	// Bad input is the caller's error.
	for _, q := range []store.TrendsQuery{
		{Series: []store.TrendSeries{{Event: "signup"}}, Formulas: []string{"A / C"}},
		{Series: []store.TrendSeries{{Event: "signup"}}, Filters: []store.PropertyFilter{{Property: "x", Operator: "regex", Value: "("}}},
		{Series: []store.TrendSeries{{Event: "signup", Math: "unique_groups"}}},
	} {
		q.ProjectID, q.End = "prj_a", time.Now().UTC()
		q.Start = q.End.AddDate(0, 0, -7)
		if _, err := b.Analytics.QueryTrends(ctx, q); err == nil {
			t.Errorf("query %+v should fail", q)
		}
	}
}

func TestFunnelAndRetentionByWorkspace(t *testing.T) {
	b, _ := workspaceBundle(t)
	ctx := context.Background()
	end := time.Now().UTC()
	start := end.AddDate(0, 0, -7)

	f, err := b.Analytics.QueryFunnel(ctx, store.FunnelQuery{
		ProjectID: "prj_a", Steps: []string{"signup", "deploy"}, Start: start, End: end,
		OrderMode: "strict", GroupType: "workspace",
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.Overall.Steps[0].UsersCount != 2 || f.Overall.Steps[1].UsersCount != 1 {
		t.Errorf("workspace funnel = %+v", f.Overall.Steps)
	}

	f, err = b.Analytics.QueryFunnel(ctx, store.FunnelQuery{
		ProjectID: "prj_a", Steps: []string{"signup", "deploy"}, Start: start, End: end,
		OrderMode: "strict", Breakdown: "person:email",
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.Overall.Steps[0].UsersCount != 3 || f.Overall.Steps[1].UsersCount != 2 || len(f.Breakdowns) != 3 {
		t.Errorf("person funnel = %+v, %d breakdowns", f.Overall.Steps, len(f.Breakdowns))
	}

	r, err := b.Analytics.QueryRetention(ctx, store.RetentionQuery{
		ProjectID: "prj_a", Start: start, End: end, Granularity: "day", Periods: 3,
		StartEvent: "signup", GroupType: "workspace",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Cohorts) != 1 || r.Cohorts[0].CohortSize != 2 {
		t.Errorf("workspace retention = %+v", r.Cohorts)
	}
}

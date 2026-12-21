package sqlite_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

func TestWebAnalyticsFiltersAndPreviousPeriod(t *testing.T) {
	b := explorerBundle(t, ":memory:")
	ctx := context.Background()
	start := time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC)
	end := start.Add(6*24*time.Hour + 12*time.Hour) // seven days, today at noon

	n := 0
	ev := func(who, session, name, path, country string, at time.Time) store.Event {
		n++
		return store.Event{ID: "w" + string(rune('a'+n)), ProjectID: "prj_a", EventName: name, DistinctID: who, SessionID: session,
			Pathname: path, Country: country, PropertiesJSON: "{}", Timestamp: at}
	}
	day := 24 * time.Hour
	if err := b.Events.InsertEventsBatch(ctx, []store.Event{
		// This week: ana reads two pages and signs up, bo bounces on /pricing.
		ev("ana", "s1", "$pageview", "/", "BR", start.Add(time.Hour)),
		ev("ana", "s1", "$pageview", "/pricing", "BR", start.Add(time.Hour+time.Minute)),
		ev("ana", "s1", "signup", "/pricing", "BR", start.Add(time.Hour+2*time.Minute)),
		ev("bo", "s2", "$pageview", "/pricing", "US", start.Add(2*day)),
		// Last week, on the matching first day.
		ev("cy", "s3", "$pageview", "/", "BR", start.Add(-7*day+time.Hour)),
	}); err != nil {
		t.Fatal(err)
	}
	query := func(f ...store.WebFilter) *store.WebAnalyticsReport {
		t.Helper()
		r, err := b.Events.QueryWebAnalytics(ctx, store.WebQuery{ProjectID: "prj_a", Start: start, End: end, Filters: f})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}

	all := query()
	if k := all.KPIs; k.UniqueVisitors != 2 || k.Pageviews != 3 || k.TotalEvents != 4 || k.BounceRate != 50 || k.AvgSessionSeconds != 60 || !k.HasPrevious || k.VisitorsDeltaPct != 100 {
		t.Errorf("kpis = %+v", k)
	}
	if len(all.Timeseries) != 7 || len(all.Previous) != 7 {
		t.Fatalf("buckets = %d and %d, want 7 and 7", len(all.Timeseries), len(all.Previous))
	}
	if all.Timeseries[0].Visitors != 1 || all.Previous[0].Visitors != 1 {
		t.Errorf("first day = %+v, previous %+v", all.Timeseries[0], all.Previous[0])
	}
	if len(all.TopEvents) != 1 || all.TopEvents[0].Name != "signup" || all.TopEvents[0].Percentage != 50 {
		t.Errorf("top events = %+v", all.TopEvents)
	}

	// A page filter counts that page only, but measures the visits whole: ana
	// did not bounce.
	pricing := query(store.WebFilter{Field: "page", Value: "/pricing"})
	if k := pricing.KPIs; k.UniqueVisitors != 2 || k.Pageviews != 2 || k.BounceRate != 50 || k.AvgSessionSeconds != 60 {
		t.Errorf("/pricing = %+v", k)
	}
	if k := query(store.WebFilter{Field: "page", Value: "/pricing"}, store.WebFilter{Field: "country", Value: "US"}).KPIs; k.UniqueVisitors != 1 || k.BounceRate != 100 || k.HasPrevious {
		t.Errorf("/pricing in US = %+v", k)
	}
	// The label of a missing value filters on the missing value.
	if k := query(store.WebFilter{Field: "referrer", Value: "Direct / None"}).KPIs; k.UniqueVisitors != 2 {
		t.Errorf("direct = %+v", k)
	}

	if _, err := b.Events.QueryWebAnalytics(ctx, store.WebQuery{ProjectID: "prj_a", Start: start, End: end, Filters: []store.WebFilter{{Field: "url; DROP"}}}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("unknown filter: %v", err)
	}
}

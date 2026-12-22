package sqlite_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

func setCalendar(t *testing.T, b *store.Bundle, zone, weekStart string) store.Calendar {
	t.Helper()
	ctx := context.Background()
	ps, err := b.Identity.GetProjectSettings(ctx, "prj_a")
	if err != nil {
		t.Fatal(err)
	}
	ps.Timezone, ps.WeekStart = zone, weekStart
	if err := b.Identity.UpsertProjectSettings(ctx, ps); err != nil {
		t.Fatal(err)
	}
	return ps.Calendar()
}

func pageviews(t *testing.T, b *store.Bundle, url string, at ...string) {
	t.Helper()
	var evs []store.Event
	for i, a := range at {
		ts, err := time.Parse(time.RFC3339, a)
		if err != nil {
			t.Fatal(err)
		}
		evs = append(evs, store.Event{ID: fmt.Sprintf("%s_%s_%d", url, a, i), ProjectID: "prj_a", EventName: "$pageview", DistinctID: "ana",
			SessionID: "s", URL: url, Pathname: "/", PropertiesJSON: "{}", Timestamp: ts})
	}
	if err := b.Events.InsertEventsBatch(context.Background(), evs); err != nil {
		t.Fatal(err)
	}
}

// trendsBetween keeps the query's own dates, which trends replaces.
func trendsBetween(t *testing.T, b *store.Bundle, q store.TrendsQuery) *store.TrendsReport {
	t.Helper()
	q.ProjectID = "prj_a"
	rep, err := b.Analytics.QueryTrends(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

// points are the buckets with something in them.
func points(r *store.TrendsReport) map[string]float64 {
	out := map[string]float64{}
	for k, v := range r.Series[0].Points {
		if v != 0 {
			out[k] = v
		}
	}
	return out
}

func TestReportsFollowTheProjectsCalendar(t *testing.T) {
	b := explorerBundle(t, ":memory:")
	ctx := context.Background()
	// 2026-12-20 is a Sunday. 01:30Z on the 20th is still Saturday in São Paulo.
	pageviews(t, b, "https://a.com/", "2026-12-20T01:30:00Z", "2026-12-20T12:00:00Z", "2026-12-21T02:59:59Z", "2026-12-21T03:00:00Z")

	run := func(cal store.Calendar, interval string) (map[string]float64, []string) {
		t.Helper()
		r := trendsBetween(t, b, store.TrendsQuery{Interval: interval, Start: cal.StartOfDay(2026, 12, 14), End: time.Date(2026, 12, 22, 15, 0, 0, 0, time.UTC),
			Series: []store.TrendSeries{{Event: "$pageview"}}})
		return points(r), r.Buckets
	}
	for _, tc := range []struct {
		zone, week, interval string
		want                 map[string]float64
	}{
		{"", "", "day", map[string]float64{"2026-12-20": 2, "2026-12-21": 2}},
		{"America/Sao_Paulo", "monday", "day", map[string]float64{"2026-12-19": 1, "2026-12-20": 2, "2026-12-21": 1}},
		{"America/Sao_Paulo", "monday", "week", map[string]float64{"2026-12-14": 3, "2026-12-21": 1}},
		{"America/Sao_Paulo", "sunday", "week", map[string]float64{"2026-12-13": 1, "2026-12-20": 3}},
		{"America/Sao_Paulo", "sunday", "month", map[string]float64{"2026-12-01": 4}},
		{"Asia/Kolkata", "monday", "hour", map[string]float64{"2026-12-20 07:00": 1, "2026-12-20 17:00": 1, "2026-12-21 08:00": 2}},
	} {
		got, buckets := run(setCalendar(t, b, tc.zone, tc.week), tc.interval)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s %s by %s = %v, want %v", tc.zone, tc.week, tc.interval, got, tc.want)
		}
		if tc.interval == "week" && len(buckets) != 2 {
			t.Errorf("weeks = %v", buckets)
		}
	}

	cal := setCalendar(t, b, "America/Sao_Paulo", "sunday")
	start, end := cal.StartOfDay(2026, 12, 18), time.Date(2026, 12, 22, 1, 0, 0, 0, time.UTC)
	web, err := b.Events.QueryWebAnalytics(ctx, store.WebQuery{ProjectID: "prj_a", Start: start, End: end})
	if err != nil {
		t.Fatal(err)
	}
	var days []string
	for _, d := range web.Timeseries {
		days = append(days, fmt.Sprintf("%s=%d", d.Timestamp, d.Pageviews))
	}
	if got, want := strings.Join(days, " "), "2026-12-18T00:00:00-03:00=0 2026-12-19T00:00:00-03:00=1 2026-12-20T00:00:00-03:00=2 2026-12-21T00:00:00-03:00=1"; got != want {
		t.Errorf("web days = %s\nwant %s", got, want)
	}
	if len(web.Previous) != len(web.Timeseries) {
		t.Errorf("previous has %d days, want %d", len(web.Previous), len(web.Timeseries))
	}

	sticky, err := b.Analytics.QueryStickiness(ctx, "prj_a", "", start, end)
	if err != nil {
		t.Fatal(err)
	}
	if sticky.Buckets[2].Users != 1 {
		t.Errorf("ana was active on 3 days in São Paulo: %+v", sticky.Buckets)
	}
	ret, err := b.Analytics.QueryRetention(ctx, store.RetentionQuery{ProjectID: "prj_a", Start: start, End: end, Granularity: "week", Periods: 4})
	if err != nil {
		t.Fatal(err)
	}
	if len(ret.Cohorts) != 1 || ret.Cohorts[0].CohortWeek != "2026-12-13" || !reflect.DeepEqual(ret.Cohorts[0].Counts, []int64{1, 1}) {
		t.Errorf("retention = %+v", ret.Cohorts)
	}
}

// New York sets clocks forward on 2026-03-08 and back on 2026-11-01.
func TestDaysAcrossAClockChange(t *testing.T) {
	b := explorerBundle(t, ":memory:")
	cal := setCalendar(t, b, "America/New_York", "monday")
	pageviews(t, b, "https://a.com/",
		"2026-03-08T04:59:00Z", // the 7th, 23:59 in winter time
		"2026-03-09T03:59:00Z", // the 8th, 23:59 in summer time
		"2026-11-01T05:30:00Z", // 01:30, summer time
		"2026-11-01T06:30:00Z", // 01:30 again, winter time
		"2026-11-02T04:59:00Z") // the 1st, 23:59

	year := trendsBetween(t, b, store.TrendsQuery{Interval: "day", Start: cal.StartOfDay(2026, 3, 1), End: cal.StartOfDay(2026, 11, 10), Series: []store.TrendSeries{{Event: "$pageview"}}})
	if got, want := points(year), (map[string]float64{"2026-03-07": 1, "2026-03-08": 1, "2026-11-01": 3}); !reflect.DeepEqual(got, want) {
		t.Errorf("days = %v, want %v", got, want)
	}
	if len(year.Buckets) != 255 {
		t.Errorf("%d days, want 255", len(year.Buckets))
	}

	for _, tc := range []struct {
		month time.Month
		day   int
		hours int
	}{{3, 8, 23}, {11, 1, 24}} {
		web, err := b.Events.QueryWebAnalytics(context.Background(), store.WebQuery{ProjectID: "prj_a",
			Start: cal.StartOfDay(2026, tc.month, tc.day), End: cal.StartOfDay(2026, tc.month, tc.day+1).Add(-time.Millisecond)})
		if err != nil {
			t.Fatal(err)
		}
		var sum int64
		for _, h := range web.Timeseries {
			sum += h.Pageviews
		}
		if len(web.Timeseries) != tc.hours || sum != web.KPIs.Pageviews {
			t.Errorf("%d/%d: %d hours with %d pageviews, want %d hours with %d", tc.month, tc.day, len(web.Timeseries), sum, tc.hours, web.KPIs.Pageviews)
		}
	}
	// A week that has 25 hours in one of its days is still 7 days.
	web, err := b.Events.QueryWebAnalytics(context.Background(), store.WebQuery{ProjectID: "prj_a", Start: cal.StartOfDay(2026, 10, 27), End: cal.StartOfDay(2026, 11, 3).Add(-time.Millisecond)})
	if err != nil {
		t.Fatal(err)
	}
	if len(web.Timeseries) != 7 || len(web.Previous) != 7 {
		t.Errorf("week = %d and %d days", len(web.Timeseries), len(web.Previous))
	}
}

func TestStartOfDayWhereMidnightIsMissing(t *testing.T) {
	// São Paulo set clocks forward at midnight until 2018.
	loc, _ := store.ParseTimezone("America/Sao_Paulo")
	got := store.Calendar{Loc: loc}.StartOfDay(2018, 11, 4).UTC()
	if want := time.Date(2018, 11, 4, 3, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("got %s, want %s", got, want)
	}
	// Havana sets them back from 01:00 to midnight: the day starts at the first.
	loc, _ = store.ParseTimezone("America/Havana")
	got = store.Calendar{Loc: loc}.StartOfDay(2026, 11, 1).UTC()
	if want := time.Date(2026, 11, 1, 4, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestTimezoneIsChecked(t *testing.T) {
	b := explorerBundle(t, ":memory:")
	for _, zone := range []string{"Mars/Olympus", "Local", "../etc/passwd"} {
		if err := b.Identity.UpsertProjectSettings(context.Background(), &store.ProjectSettings{ProjectID: "prj_a", Timezone: zone}); !errors.Is(err, store.ErrInvalid) {
			t.Errorf("%s: %v", zone, err)
		}
	}
	if err := b.Identity.UpsertProjectSettings(context.Background(), &store.ProjectSettings{ProjectID: "prj_a"}); err != nil {
		t.Fatal(err)
	}
	if ps, _ := b.Identity.GetProjectSettings(context.Background(), "prj_a"); ps.Timezone != "UTC" || ps.WeekStart != "monday" {
		t.Errorf("defaults = %q %q", ps.Timezone, ps.WeekStart)
	}
}

func TestHostFilterAndBreakdown(t *testing.T) {
	b := explorerBundle(t, ":memory:")
	pageviews(t, b, "https://tryhangar.io/pricing?ref=console.tryhangar.io", "2026-12-20T10:00:00Z", "2026-12-20T11:00:00Z")
	pageviews(t, b, "https://console.tryhangar.io/w/1", "2026-12-20T10:00:00Z")
	pageviews(t, b, "http://user:pw@LOCALHOST:5173", "2026-12-20T10:00:00Z")
	at := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	if err := b.Events.InsertEventsBatch(context.Background(), []store.Event{
		{ID: "srv", ProjectID: "prj_a", EventName: "$pageview", DistinctID: "bo", PropertiesJSON: `{"$host":"api.tryhangar.io"}`, Timestamp: at},
		{ID: "none", ProjectID: "prj_a", EventName: "$pageview", DistinctID: "cy", PropertiesJSON: `{}`, Timestamp: at},
	}); err != nil {
		t.Fatal(err)
	}
	q := store.TrendsQuery{Start: at.AddDate(0, 0, -1), End: at.Add(time.Hour), Series: []store.TrendSeries{{Event: "$pageview"}}}
	total := func(op string, value any) float64 {
		t.Helper()
		q := q
		q.Filters = []store.PropertyFilter{{Property: "$host", Operator: op, Value: value}}
		return trendsBetween(t, b, q).Series[0].Total
	}
	if n := total("equals", []any{"tryhangar.io"}); n != 2 {
		t.Errorf("tryhangar.io = %v, want 2", n)
	}
	// Events without a host stay, as in PostHog.
	if n := total("not_contains", "localhost"); n != 5 {
		t.Errorf("not localhost = %v, want 5", n)
	}
	q.Breakdown = "$host"
	got := map[string]float64{}
	for _, s := range trendsBetween(t, b, q).Series {
		got[s.BreakdownValue] = s.Total
	}
	want := map[string]float64{"tryhangar.io": 2, "console.tryhangar.io": 1, "localhost:5173": 1, "api.tryhangar.io": 1, "(none)": 1}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("by host = %v, want %v", got, want)
	}

	res, err := b.Analytics.ExecuteReadOnlySQL(context.Background(), "prj_a", `SELECT local_time(timestamp, 'America/Sao_Paulo') FROM events WHERE id = 'srv'`, 0)
	if err != nil || res.Rows[0][0] != "2026-12-20 09:00:00" {
		t.Errorf("local_time = %+v, %v", res, err)
	}
}

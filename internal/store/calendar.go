package store

import (
	"fmt"
	"strings"
	"time"
	_ "time/tzdata" // a binary on a machine without time zone files still knows them all
)

// Calendar is how a project cuts time into days, weeks and months.
//
// Queries count in "wall time": what the clock showed in the project's time
// zone, written as if it were UTC. Days, weeks and months of wall time are
// always whole, so the arithmetic on them ignores daylight saving.
type Calendar struct {
	Loc       *time.Location
	WeekStart time.Weekday
}

// ParseTimezone reads an IANA name such as "America/Sao_Paulo". Empty is UTC.
func ParseTimezone(name string) (*time.Location, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return time.UTC, nil
	}
	// "Local" would be the time zone of the server.
	loc, err := time.LoadLocation(name)
	if err != nil || strings.EqualFold(name, "local") {
		return nil, fmt.Errorf("%w: unknown time zone %q", ErrInvalid, name)
	}
	return loc, nil
}

// Calendar gives the project's calendar: UTC and weeks from Monday unless its
// settings say otherwise.
func (ps *ProjectSettings) Calendar() Calendar {
	c := Calendar{Loc: time.UTC, WeekStart: time.Monday}
	if loc, err := ParseTimezone(ps.Timezone); err == nil {
		c.Loc = loc
	}
	if ps.WeekStart == "sunday" {
		c.WeekStart = time.Sunday
	}
	return c
}

// Wall is the wall time of a moment.
func (c Calendar) Wall(t time.Time) time.Time {
	t = t.In(c.Loc)
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
}

// StartOfDay is the first moment of a date in the project's time zone. Out of
// range days and months carry over, as in time.Date.
func (c Calendar) StartOfDay(year int, month time.Month, day int) time.Time {
	want := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	t := time.Date(want.Year(), want.Month(), want.Day(), 0, 0, 0, 0, c.Loc)
	// Where clocks change at midnight, that hour is missing or happens twice.
	if t.Day() != want.Day() {
		return t.Add(time.Hour)
	}
	if before := t.Add(-time.Hour); before.Day() == want.Day() {
		return before
	}
	return t
}

// WallDay, WallWeek and WallMonth are the start of the day, week and month a
// wall time is in.
func (c Calendar) WallDay(w time.Time) time.Time {
	return time.Date(w.Year(), w.Month(), w.Day(), 0, 0, 0, 0, time.UTC)
}

func (c Calendar) WallWeek(w time.Time) time.Time {
	return c.WallDay(w).AddDate(0, 0, -(int(w.Weekday()-c.WeekStart)+7)%7)
}

func (c Calendar) WallMonth(w time.Time) time.Time {
	return time.Date(w.Year(), w.Month(), 1, 0, 0, 0, 0, time.UTC)
}

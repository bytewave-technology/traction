// Package demo fills a project with the traffic of Fieldnote, a made-up
// collaborative notes app, so every screen can be explored before the first
// real event arrives.
//
// It writes through the same store interfaces ingestion uses, and all of it
// belongs to one project: deleting that project removes everything.
package demo

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"time"

	"github.com/traction-analytics/traction/internal/auth"
	"github.com/traction-analytics/traction/internal/store"
)

// ProjectName is what the sample project is called.
const ProjectName = "Fieldnote (sample)"

const (
	days    = 63
	baseURL = "https://fieldnote.app"
	release = "web@4.12.0"
)

type user struct {
	id, name, email, plan, role string
	workspace                   string
	country, device             string
	browser, os                 string
	variant                     string // of onboarding-checklist, once exposed
}

type session struct {
	id     string
	user   *user
	events []store.Event
}

type seeder struct {
	ctx       context.Context
	b         *store.Bundle
	projectID string
	actorID   string
	envID     string
	rng       *rand.Rand
	now       time.Time
	groupIdx  int

	events   []store.Event
	sessions []*session
	recorded []*session
}

// Seed fills projectID. The same data comes out every time, relative to now.
func Seed(ctx context.Context, b *store.Bundle, projectID, actorID string) error {
	envs, err := b.Flags.ListEnvironments(ctx, projectID)
	if err != nil {
		return err
	}
	if len(envs) == 0 {
		return fmt.Errorf("project %s has no environments", projectID)
	}
	s := &seeder{
		ctx: ctx, b: b, projectID: projectID, actorID: actorID, envID: envs[0].ID,
		rng: rand.New(rand.NewSource(20)), now: time.Now().UTC(),
	}
	if s.groupIdx, err = b.Identity.GroupTypeIndex(ctx, projectID, "workspace"); err != nil {
		return err
	}
	for _, step := range []func() error{
		s.traffic, s.flags, s.replays, s.errors, s.experiment, s.surveys, s.library,
	} {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// --- Traffic ---

type weighted struct {
	v string
	w int
}

func (s *seeder) pick(opts []weighted) string {
	total := 0
	for _, o := range opts {
		total += o.w
	}
	n := s.rng.Intn(total)
	for _, o := range opts {
		if n < o.w {
			return o.v
		}
		n -= o.w
	}
	return opts[0].v
}

func (s *seeder) chance(p float64) bool { return s.rng.Float64() < p }

var (
	countries = []weighted{{"US", 34}, {"BR", 17}, {"DE", 11}, {"GB", 9}, {"IN", 8}, {"FR", 6}, {"CA", 5}, {"NL", 4}, {"PT", 3}, {"JP", 3}}
	devices   = []weighted{{"desktop", 71}, {"mobile", 25}, {"tablet", 4}}
	landings  = []weighted{{"/", 52}, {"/pricing", 13}, {"/blog/meeting-notes-that-work", 15}, {"/templates", 11}, {"/changelog", 5}, {"/docs/getting-started", 4}}
	marketing = []weighted{{"/", 20}, {"/pricing", 32}, {"/templates", 20}, {"/docs/getting-started", 14}, {"/changelog", 8}, {"/customers", 6}}
	appPages  = []weighted{{"/app", 40}, {"/app/docs", 34}, {"/app/search", 11}, {"/app/settings", 8}, {"/app/settings/members", 7}}
	plans     = []weighted{{"free", 74}, {"team", 20}, {"business", 6}}
	roles     = []weighted{{"engineering", 34}, {"product", 26}, {"design", 18}, {"marketing", 14}, {"operations", 8}}

	sources = []struct {
		referrer, source, medium, campaign string
		w                                  int
	}{
		{"", "", "", "", 34},
		{"google.com", "", "", "", 27},
		{"github.com", "", "", "", 9},
		{"news.ycombinator.com", "", "", "", 7},
		{"x.com", "x", "social", "launch-week", 7},
		{"google.com", "google", "cpc", "brand", 6},
		{"linkedin.com", "linkedin", "social", "launch-week", 5},
		{"", "newsletter", "email", "november-digest", 5},
	}

	firstNames = []string{"Ana", "Bruno", "Clara", "Diego", "Elena", "Felix", "Grace", "Hugo", "Iris", "Jonas", "Kira", "Lucas", "Maya", "Nico", "Olivia", "Pedro", "Quinn", "Rosa", "Samir", "Tess", "Uma", "Victor", "Wren", "Yuki", "Zoe"}
	lastNames  = []string{"Almeida", "Becker", "Costa", "Dubois", "Evans", "Fischer", "Garcia", "Haas", "Ito", "Jensen", "Klein", "Lima", "Moreau", "Novak", "Okafor", "Patel", "Rossi", "Silva", "Tanaka", "Weber"}
	companies  = []string{"Northwind", "Brightline", "Kitehouse", "Lumen Labs", "Oakridge", "Papercut", "Quarry", "Riverbed", "Saltbox", "Tidewater", "Umbra", "Verdant", "Westlake", "Yonder", "Zephyr", "Copperleaf", "Driftwood", "Emberly", "Foxglove", "Granite"}
)

func (s *seeder) client(country string) (device, browser, os string) {
	device = s.pick(devices)
	switch device {
	case "desktop":
		os = s.pick([]weighted{{"macOS", 52}, {"Windows", 39}, {"Linux", 9}})
		browser = s.pick([]weighted{{"Chrome", 64}, {"Safari", 15}, {"Firefox", 11}, {"Edge", 10}})
		if os != "macOS" && browser == "Safari" {
			browser = "Chrome"
		}
	default:
		os = s.pick([]weighted{{"iOS", 58}, {"Android", 42}})
		browser = map[string]string{"iOS": "Safari", "Android": "Chrome"}[os]
	}
	return
}

func (s *seeder) traffic() error {
	s.events = make([]store.Event, 0, 48_000)
	workspaces := map[string]map[string]any{}
	var people []*user
	joined := map[*user]time.Time{}

	for d := days; d >= 0; d-- {
		day := s.now.AddDate(0, 0, -d)
		growth := float64(days-d) / float64(days)
		volume := 22 + 34*math.Pow(growth, 1.25)
		if wd := day.Weekday(); wd == time.Saturday || wd == time.Sunday {
			volume *= 0.52
		}
		if d == 24 || d == 23 { // launch week
			volume *= 1.7
		}
		visitors := int(volume * (0.9 + 0.2*s.rng.Float64()))
		if d == 0 { // today is not over yet
			visitors = int(float64(visitors) * float64(s.now.Hour()*60+s.now.Minute()) / 1440)
		}

		for i := 0; i < visitors; i++ {
			start := s.timeOn(day)
			u := &user{country: s.pick(countries)}
			u.device, u.browser, u.os = s.client(u.country)
			signsUp := s.chance(0.31)
			if signsUp {
				s.makePerson(u, workspaces, len(people))
			} else {
				u.id = "anon_" + s.hex(10)
			}
			s.firstVisit(u, start, signsUp)
			if signsUp {
				people = append(people, u)
				joined[u] = start
			}
		}
	}

	// People who signed up come back, less and less often.
	for _, u := range people {
		stick := 0.10 + 0.35*s.rng.Float64()
		if u.plan != "free" {
			stick += 0.25
		}
		age := int(s.now.Sub(joined[u]).Hours() / 24)
		for d := 1; d <= age; d++ {
			day := joined[u].AddDate(0, 0, d)
			p := stick * (0.35 + 0.65*math.Exp(-float64(d)/16))
			if wd := day.Weekday(); wd == time.Saturday || wd == time.Sunday {
				p *= 0.3
			}
			if s.chance(p) {
				if at := s.timeOn(day); at.Before(s.now) {
					s.appVisit(u, at)
				}
			}
		}
	}

	for len(s.events) > 0 {
		n := min(len(s.events), 5000)
		if err := s.b.Events.InsertEventsBatch(s.ctx, s.events[:n]); err != nil {
			return err
		}
		s.events = s.events[n:]
	}

	for key, props := range workspaces {
		if err := s.b.Identity.UpsertGroup(s.ctx, &store.Group{
			ProjectID: s.projectID, GroupType: "workspace", GroupKey: key, Properties: props, UpdatedAt: s.now,
		}); err != nil {
			return err
		}
	}
	lastSeen := map[string]time.Time{}
	for _, ss := range s.sessions {
		if at := ss.events[len(ss.events)-1].Timestamp; at.After(lastSeen[ss.user.id]) {
			lastSeen[ss.user.id] = at
		}
	}
	for _, u := range people {
		props := map[string]any{"email": u.email, "name": u.name, "plan": u.plan, "role": u.role, "country": u.country, "workspace": u.workspace}
		if _, err := s.b.Identity.UpsertPerson(s.ctx, s.projectID, u.id, props, joined[u]); err != nil {
			return err
		}
		if _, err := s.b.Identity.UpsertPerson(s.ctx, s.projectID, u.id, nil, lastSeen[u.id]); err != nil {
			return err
		}
	}
	return nil
}

// timeOn is a moment of day, most often in working hours, never in the future.
func (s *seeder) timeOn(day time.Time) time.Time {
	h := 14 + s.rng.NormFloat64()*4.2
	h = math.Max(0, math.Min(23.9, h))
	t := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC).Add(time.Duration(h * float64(time.Hour)))
	if t.After(s.now) {
		dayStart := time.Date(s.now.Year(), s.now.Month(), s.now.Day(), 0, 0, 0, 0, time.UTC)
		t = dayStart.Add(time.Duration(s.rng.Float64() * float64(s.now.Sub(dayStart))))
	}
	return t
}

func (s *seeder) makePerson(u *user, workspaces map[string]map[string]any, n int) {
	first, last := firstNames[s.rng.Intn(len(firstNames))], lastNames[s.rng.Intn(len(lastNames))]
	company := companies[s.rng.Intn(len(companies))]
	slug := ""
	for _, r := range company {
		if r != ' ' {
			slug += string(r | 0x20)
		}
	}
	key := fmt.Sprintf("ws_%s_%d", slug, n%6)
	if ws, ok := workspaces[key]; ok {
		u.plan = ws["plan"].(string)
		ws["seats"] = ws["seats"].(int) + 1
	} else {
		u.plan = s.pick(plans)
		workspaces[key] = map[string]any{"group_key": key, "name": company, "plan": u.plan, "seats": 1}
	}
	u.workspace = key
	u.id = "usr_" + s.hex(10)
	u.name = first + " " + last
	u.email = fmt.Sprintf("%s.%s@%s.example", string(first[0]|0x20)+first[1:], string(last[0]|0x20)+last[1:], slug)
	u.role = s.pick(roles)
}

func (s *seeder) hex(n int) string {
	const digits = "0123456789abcdef"
	b := make([]byte, n)
	for i := range b {
		b[i] = digits[s.rng.Intn(16)]
	}
	return string(b)
}

func (s *seeder) open(u *user) *session {
	ss := &session{id: "ses_" + s.hex(16), user: u}
	s.sessions = append(s.sessions, ss)
	return ss
}

type origin struct{ referrer, source, medium, campaign string }

func (s *seeder) add(ss *session, at time.Time, name, path string, from origin, props map[string]any) {
	if at.After(s.now) {
		at = s.now
	}
	raw := "{}"
	if len(props) > 0 {
		b, _ := json.Marshal(props)
		raw = string(b)
	}
	u := ss.user
	ev := store.Event{
		ID: auth.NewID("ev"), ProjectID: s.projectID, EventName: name, DistinctID: u.id, SessionID: ss.id,
		URL: baseURL + path, Pathname: path, Referrer: from.referrer,
		UTMSource: from.source, UTMMedium: from.medium, UTMCampaign: from.campaign,
		DeviceType: u.device, Browser: u.browser, OS: u.os, Country: u.country,
		PropertiesJSON: raw, Timestamp: at,
	}
	if u.workspace != "" {
		ev.Groups[s.groupIdx] = u.workspace
	}
	ss.events = append(ss.events, ev)
	s.events = append(s.events, ev)
}

func (s *seeder) gap(minSec, maxSec int) time.Duration {
	return time.Duration(minSec*1000+s.rng.Intn((maxSec-minSec)*1000)) * time.Millisecond
}

func (s *seeder) source() origin {
	total := 0
	for _, x := range sources {
		total += x.w
	}
	n := s.rng.Intn(total)
	for _, x := range sources {
		if n < x.w {
			return origin{x.referrer, x.source, x.medium, x.campaign}
		}
		n -= x.w
	}
	return origin{}
}

func (s *seeder) firstVisit(u *user, at time.Time, signsUp bool) {
	ss, from := s.open(u), s.source()
	s.add(ss, at, "$pageview", s.pick(landings), from, nil)
	if !signsUp && s.chance(0.44) {
		return // bounced
	}
	for i := s.rng.Intn(3); i >= 0; i-- {
		at = at.Add(s.gap(8, 70))
		s.add(ss, at, "$pageview", s.pick(marketing), from, nil)
	}
	if !signsUp {
		if s.chance(0.22) {
			at = at.Add(s.gap(5, 40))
			s.add(ss, at, "$pageview", "/signup", from, nil)
			s.add(ss, at.Add(s.gap(3, 20)), "signup_started", "/signup", from, map[string]any{"method": s.pick([]weighted{{"google", 6}, {"email", 4}})})
		}
		return
	}
	method := s.pick([]weighted{{"google", 62}, {"email", 30}, {"github", 8}})
	at = at.Add(s.gap(5, 40))
	s.add(ss, at, "$pageview", "/signup", from, nil)
	at = at.Add(s.gap(3, 20))
	s.add(ss, at, "signup_started", "/signup", from, map[string]any{"method": method})
	at = at.Add(s.gap(12, 60))
	s.add(ss, at, "signup_completed", "/signup", from, map[string]any{"method": method, "plan": u.plan})
	at = at.Add(s.gap(2, 6))
	s.add(ss, at, "$pageview", "/app", from, nil)

	activation := 0.47
	if s.now.Sub(at) < experimentAge {
		u.variant = "false"
		if treated(u) {
			u.variant = "true"
			activation = 0.66
		}
		s.add(ss, at.Add(300*time.Millisecond), "$feature_flag_called", "/app", from, map[string]any{
			"$feature_flag": "onboarding-checklist", "$feature_flag_response": u.variant, "$feature_flag_version": 3,
		})
	}
	if !s.chance(activation) {
		return
	}
	at = at.Add(s.gap(15, 90))
	s.add(ss, at, "document_created", "/app/docs", from, map[string]any{"template": s.pick([]weighted{{"blank", 5}, {"meeting-notes", 3}, {"roadmap", 2}}), "plan": u.plan})
	if s.chance(0.46) {
		at = at.Add(s.gap(20, 120))
		s.add(ss, at, "$pageview", "/app/settings/members", from, nil)
		at = at.Add(s.gap(6, 30))
		s.add(ss, at, "teammate_invited", "/app/settings/members", from, map[string]any{"count": 1 + s.rng.Intn(4), "plan": u.plan})
		if u.plan != "free" && s.chance(0.7) {
			s.checkout(ss, u, at.Add(s.gap(20, 100)), from)
		}
	}
}

// treated splits people in half by the last digit of their id.
func treated(u *user) bool {
	c := u.id[len(u.id)-1]
	return c >= '0' && c < '8'
}

func (s *seeder) checkout(ss *session, u *user, at time.Time, from origin) {
	amount := map[string]float64{"team": 48, "business": 192}[u.plan]
	s.add(ss, at, "$pageview", "/app/settings/billing", from, nil)
	at = at.Add(s.gap(8, 40))
	s.add(ss, at, "checkout_started", "/app/settings/billing", from, map[string]any{"plan": u.plan, "amount": amount})
	if s.chance(0.78) {
		s.add(ss, at.Add(s.gap(25, 90)), "subscription_started", "/app/settings/billing", from, map[string]any{"plan": u.plan, "amount": amount, "currency": "USD"})
	}
}

func (s *seeder) appVisit(u *user, at time.Time) {
	ss, from := s.open(u), origin{}
	s.add(ss, at, "$pageview", "/app", from, nil)
	if s.chance(0.35) {
		key := s.pick([]weighted{{"ai-summaries", 5}, {"new-editor", 5}, {"realtime-cursors", 3}})
		s.add(ss, at.Add(200*time.Millisecond), "$feature_flag_called", "/app", from, map[string]any{
			"$feature_flag": key, "$feature_flag_response": s.pick([]weighted{{"true", 6}, {"false", 4}}), "$feature_flag_version": 2,
		})
	}
	for i := 1 + s.rng.Intn(5); i > 0; i-- {
		at = at.Add(s.gap(6, 75))
		s.add(ss, at, "$pageview", s.pick(appPages), from, nil)
		at = at.Add(s.gap(4, 45))
		switch n := s.rng.Intn(100); {
		case n < 34:
			s.add(ss, at, "document_edited", "/app/docs", from, map[string]any{"words": 20 + s.rng.Intn(600), "plan": u.plan})
		case n < 48:
			s.add(ss, at, "document_created", "/app/docs", from, map[string]any{"template": s.pick([]weighted{{"blank", 6}, {"meeting-notes", 3}, {"roadmap", 1}}), "plan": u.plan})
		case n < 62:
			s.add(ss, at, "comment_added", "/app/docs", from, map[string]any{"plan": u.plan})
		case n < 72:
			s.add(ss, at, "search_performed", "/app/search", from, map[string]any{"results": s.rng.Intn(40)})
		case n < 78:
			s.add(ss, at, "ai_summary_generated", "/app/docs", from, map[string]any{"latency_ms": 400 + s.rng.Intn(2600), "plan": u.plan})
		case n < 81:
			s.add(ss, at, "teammate_invited", "/app/settings/members", from, map[string]any{"count": 1 + s.rng.Intn(3), "plan": u.plan})
		case n < 82 && u.plan != "free":
			s.checkout(ss, u, at, from)
		}
	}
}

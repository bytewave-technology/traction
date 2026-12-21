package demo

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/traction-analytics/traction/internal/auth"
	"github.com/traction-analytics/traction/internal/store"
)

const experimentAge = 19 * 24 * time.Hour

// --- Flags & experiment ---

func (s *seeder) flag(f store.FeatureFlag, cfg store.FlagConfig, ageDays int, reason string) (*store.FeatureFlag, error) {
	at := s.now.AddDate(0, 0, -ageDays)
	f.ID, f.ProjectID, f.CreatedAt, f.UpdatedAt = auth.NewID("flg"), s.projectID, at, at
	if f.Type == "" {
		f.Type = store.FlagTypeBoolean
	}
	if cfg.RolloutBps == 0 {
		cfg.RolloutBps = 10000
	}
	return &f, s.b.Flags.CreateFlag(s.ctx, &f, &cfg, s.actorID, reason)
}

func (s *seeder) flags() error {
	for _, x := range []struct {
		f      store.FeatureFlag
		cfg    store.FlagConfig
		age    int
		reason string
	}{
		{
			store.FeatureFlag{Key: "new-editor", Name: "New editor", Description: "Block editor rewrite. Ramping by plan before general release.", Tags: []string{"editor"}},
			store.FlagConfig{Enabled: true, RolloutBps: 4000, Rules: []store.FlagRuleGroup{{
				Description: "Paying teams first", VariantKey: "true", RolloutBps: 10000,
				Conditions: []store.FlagCondition{{Property: "plan", Operator: "in", Value: "team,business"}},
			}}}, 41, "Start the editor rollout",
		},
		{
			store.FeatureFlag{Key: "ai-summaries", Name: "AI summaries", Description: "Turn off to stop all calls to the model provider.", IsKillSwitch: true, Tags: []string{"ai", "ops"}},
			store.FlagConfig{Enabled: true}, 33, "Ship AI summaries to everyone",
		},
		{
			store.FeatureFlag{Key: "realtime-cursors", Name: "Realtime cursors", Description: "Show teammates' cursors in shared documents.", HashAttribute: "distinct_id", Tags: []string{"editor", "beta"}},
			store.FlagConfig{Enabled: true, RolloutBps: 2500}, 16, "Beta at 25%",
		},
		{
			store.FeatureFlag{Key: "pricing-page-copy", Name: "Pricing page copy", Description: "Headline shown above the plans.", Type: store.FlagTypeString, Variants: []store.FlagVariant{
				{Key: "control", Name: "Control", Value: "Simple pricing for every team"},
				{Key: "per-workspace", Name: "Per workspace", Value: "One price per workspace. No seat math."},
			}, Tags: []string{"growth"}},
			store.FlagConfig{Enabled: false, DefaultVariantKey: "per-workspace", OffVariantKey: "control"}, 9, "Draft for the next pricing test",
		},
	} {
		if _, err := s.flag(x.f, x.cfg, x.age, x.reason); err != nil {
			return err
		}
	}
	return s.b.Flags.CreateSegment(s.ctx, &store.FlagSegment{
		ID: auth.NewID("seg"), ProjectID: s.projectID, Key: "internal-team", Name: "Internal team",
		Description: "Everyone at Fieldnote", UpdatedAt: s.now, CreatedAt: s.now,
		Conditions: []store.FlagCondition{{Property: "email", Operator: "ends_with", Value: "@fieldnote.app"}},
	})
}

func (s *seeder) experiment() error {
	f, err := s.flag(store.FeatureFlag{
		Key: "onboarding-checklist", Name: "Onboarding checklist", Tags: []string{"growth", "experiment"},
		Description: "Three-step checklist on the first visit to the app.",
	}, store.FlagConfig{Enabled: true, RolloutBps: 5000}, 20, "Created for the onboarding experiment")
	if err != nil {
		return err
	}
	metric := func(name, event, desc string, guardrail bool) (string, error) {
		m := &store.Metric{
			ID: auth.NewID("met"), ProjectID: s.projectID, Name: name, Description: desc, Type: store.MetricTypeBinomial,
			EventName: event, WindowHours: 168, Direction: store.MetricDirIncrease, IsGuardrail: guardrail,
			CreatedAt: s.now, UpdatedAt: s.now,
		}
		return m.ID, s.b.Experiments.CreateMetric(s.ctx, m)
	}
	activation, err := metric("Activation", "document_created", "Created a document within 7 days of signing up", false)
	if err != nil {
		return err
	}
	invites, err := metric("Invited a teammate", "teammate_invited", "Sent at least one invitation within 7 days", false)
	if err != nil {
		return err
	}
	started := s.now.Add(-experimentAge)
	return s.b.Experiments.CreateExperiment(s.ctx, &store.Experiment{
		ID: auth.NewID("exp"), ProjectID: s.projectID, EnvironmentID: s.envID, FlagID: f.ID,
		Name:       "Onboarding checklist",
		Hypothesis: "A short checklist on the first visit gets more new people to create a document.",
		Status:     store.ExperimentStatusRunning,
		Variants: []store.ExperimentVariant{
			{Key: "false", Name: "Control", IsControl: true, WeightBps: 5000},
			{Key: "true", Name: "Checklist", WeightBps: 5000},
		},
		Metrics:       []store.ExperimentMetricRef{{MetricID: activation, Role: "primary"}, {MetricID: invites, Role: "secondary"}},
		MinSampleSize: 200, MinDays: 14, SignificanceLevel: 0.05,
		StartedAt: &started, CreatedAt: started, UpdatedAt: started,
	})
}

// --- Errors ---

func (s *seeder) errors() error {
	issues := []struct {
		typ, msg, file, fn string
		line, col          int
		n, spreadDays      int
		path               string
		active             map[string]any
	}{
		{"TypeError", "Cannot read properties of undefined (reading 'blocks')", "src/editor/BlockTree.tsx", "renderBlocks", 148, 22, 64, 12, "/app/docs", map[string]any{"new-editor": "true"}},
		{"ChunkLoadError", "Loading chunk 42 failed", "src/app/routes.tsx", "loadRoute", 31, 9, 27, 30, "/app", map[string]any{"new-editor": "false"}},
		{"ApiError", "429 Too Many Requests: summary quota exceeded", "src/ai/client.ts", "requestSummary", 77, 13, 19, 9, "/app/docs", map[string]any{"ai-summaries": "true"}},
		{"RangeError", "Invalid time value", "src/lib/dates.ts", "formatRelative", 22, 17, 8, 21, "/app/search", map[string]any{}},
		{"SyntaxError", "Unexpected end of JSON input", "src/lib/storage.ts", "restoreDraft", 54, 24, 5, 40, "/app/docs", map[string]any{}},
	}
	var pool []*session
	for _, ss := range s.sessions {
		if ss.user.workspace != "" && len(ss.events) > 3 {
			pool = append(pool, ss)
		}
	}
	if len(pool) == 0 {
		return nil
	}
	for i, is := range issues {
		var recent []*session
		since := s.now.AddDate(0, 0, -is.spreadDays)
		for _, ss := range pool {
			if ss.events[0].Timestamp.After(since) {
				recent = append(recent, ss)
			}
		}
		if len(recent) == 0 {
			recent = pool
		}
		frames := []store.ErrorFrame{
			{Filename: is.file, Function: is.fn, Line: is.line, Col: is.col},
			{Filename: "src/app/ErrorBoundary.tsx", Function: "render", Line: 40, Col: 12},
			{Filename: "node_modules/react-dom/index.js", Function: "beginWork", Line: 11240, Col: 18},
		}
		stack := fmt.Sprintf("%s: %s", is.typ, is.msg)
		for _, f := range frames {
			stack += fmt.Sprintf("\n    at %s (%s:%d:%d)", f.Function, f.Filename, f.Line, f.Col)
		}
		sum := sha256.Sum256([]byte(is.typ + is.msg))
		for n := 0; n < is.n; n++ {
			ss := recent[s.rng.Intn(len(recent))]
			if i == 0 && n < len(s.recorded) && n%3 == 0 {
				ss = s.recorded[n]
			}
			last := ss.events[len(ss.events)-1]
			if _, _, err := s.b.Observability.IngestErrorEvent(s.ctx, &store.ErrorEvent{
				ID: auth.NewID("eev"), ProjectID: s.projectID, Message: is.msg, StackTrace: stack, Frames: frames,
				DistinctID: ss.user.id, SessionID: ss.id, URL: baseURL + is.path, Browser: ss.user.browser, OS: ss.user.os,
				Release: release, ActiveFlags: is.active, Context: map[string]any{"workspace": ss.user.workspace},
				Timestamp: last.Timestamp,
			}, is.typ, is.msg, fmt.Sprintf("%s:%d", is.file, is.line), hex.EncodeToString(sum[:12])); err != nil {
				return err
			}
		}
	}
	return nil
}

// --- Surveys ---

func (s *seeder) surveys() error {
	sv := &store.Survey{
		ID: auth.NewID("srv"), ProjectID: s.projectID, Name: "How likely are you to recommend Fieldnote?",
		Description: "Quarterly NPS", Active: true, CreatedAt: s.now.AddDate(0, 0, -20), UpdatedAt: s.now,
		Questions: []store.SurveyQuestion{
			{ID: "score", Type: "nps", Question: "How likely are you to recommend Fieldnote to a colleague?", Required: true},
			{ID: "why", Type: "open_text", Question: "What's the main reason for your score?"},
		},
		Targeting: store.SurveyTargeting{URLContains: "/app"},
	}
	if err := s.b.Observability.CreateSurvey(s.ctx, sv); err != nil {
		return err
	}
	good := []string{"Our whole team finally writes things down.", "Search is instant. That alone is worth it.", "The new editor is lovely.", "Meeting notes template saves me an hour a week.", ""}
	bad := []string{"Wish the mobile app worked offline.", "The new editor crashed on a long document.", "Need better permissions per folder.", ""}
	n := 0
	for i := len(s.sessions) - 1; i >= 0 && n < 74; i -= 7 {
		ss := s.sessions[i]
		if ss.user.workspace == "" {
			i += 6
			continue
		}
		score := []int{10, 9, 10, 9, 8, 10, 7, 9, 8, 6, 9, 4}[s.rng.Intn(12)]
		why := good[s.rng.Intn(len(good))]
		if score < 8 {
			why = bad[s.rng.Intn(len(bad))]
		}
		if err := s.b.Observability.RecordSurveyResponse(s.ctx, &store.SurveyResponse{
			ID: auth.NewID("rsp"), SurveyID: sv.ID, ProjectID: s.projectID, DistinctID: ss.user.id, SessionID: ss.id,
			Answers: map[string]any{"score": score, "why": why}, ActiveFlags: map[string]any{},
			URL: baseURL + "/app", CreatedAt: ss.events[0].Timestamp,
		}); err != nil {
			return err
		}
		n++
	}
	return nil
}

// --- Cohorts, event descriptions & a dashboard ---

func (s *seeder) library() error {
	for _, c := range []store.Cohort{
		{Name: "Paying customers", Description: "On the Team or Business plan", Definition: store.CohortDefinition{Match: "any", Conditions: []store.CohortCondition{
			{Kind: "property", Property: "plan", Operator: "equals", Value: "team"},
			{Kind: "property", Property: "plan", Operator: "equals", Value: "business"},
		}}},
		{Name: "Power users", Description: "Edited 5 or more documents in the last 14 days", Definition: store.CohortDefinition{Match: "all", Conditions: []store.CohortCondition{
			{Kind: "event", Event: "document_edited", MinCount: 5, Days: 14},
		}}},
	} {
		c.ID, c.ProjectID, c.CreatedAt, c.UpdatedAt = auth.NewID("coh"), s.projectID, s.now, s.now
		if err := s.b.Identity.CreateCohort(s.ctx, &c); err != nil {
			return err
		}
	}

	for name, desc := range map[string]string{
		"signup_started":       "Opened the sign-up form and chose a method",
		"signup_completed":     "Account created",
		"document_created":     "Created a document. This is our activation event.",
		"document_edited":      "Saved an edit, at most once a minute per document",
		"teammate_invited":     "Sent one or more invitations",
		"checkout_started":     "Opened the payment form",
		"subscription_started": "First successful payment",
	} {
		if err := s.b.Analytics.UpsertEventMeta(s.ctx, &store.EventMeta{ProjectID: s.projectID, EventName: name, Description: desc, Tags: []string{}, Verified: true}); err != nil {
			return err
		}
	}

	dash := &store.Dashboard{
		ID: auth.NewID("dsh"), ProjectID: s.projectID, Name: "Growth", Pinned: true,
		Description: "Acquisition, activation and revenue at a glance", CreatedAt: s.now, UpdatedAt: s.now,
	}
	if err := s.b.Analytics.CreateDashboard(s.ctx, dash); err != nil {
		return err
	}
	type cfg = map[string]any
	ev := func(event, math string) cfg { return cfg{"event": event, "math": math} }
	for i, in := range []store.Insight{
		{Name: "Signups per day", Kind: "trends", ColSpan: 2, QueryConfig: cfg{"range": "30d", "interval": "day", "display": "line", "compare_to_previous": true, "series": []any{ev("signup_completed", "unique_users")}}},
		{Name: "Documents per writer", Kind: "trends", QueryConfig: cfg{"range": "30d", "interval": "day", "display": "number", "compare_to_previous": true, "formulas": []any{"A / B"}, "series": []any{ev("document_created", "total"), ev("document_created", "unique_users")}}},
		{Name: "New revenue by plan", Kind: "trends", QueryConfig: cfg{"range": "30d", "interval": "week", "display": "bar", "breakdown": "plan", "series": []any{cfg{"event": "subscription_started", "math": "sum", "math_property": "amount"}}}},
		{Name: "From visit to activation", Kind: "funnel", QueryConfig: cfg{"range": "30d", "steps": []any{"$pageview", "signup_started", "signup_completed", "document_created", "teammate_invited"}, "window_seconds": 604800, "order_mode": "strict"}},
		{Name: "Weekly retention", Kind: "retention", QueryConfig: cfg{"range": "90d", "granularity": "week", "periods": 8, "start_event": "signup_completed"}},
	} {
		in.ID, in.ProjectID, in.DashboardID, in.SortOrder = auth.NewID("ins"), s.projectID, dash.ID, i
		in.CreatedAt, in.UpdatedAt = s.now, s.now
		if in.ColSpan == 0 {
			in.ColSpan = 1
		}
		if err := s.b.Analytics.CreateInsight(s.ctx, &in); err != nil {
			return err
		}
	}
	return nil
}

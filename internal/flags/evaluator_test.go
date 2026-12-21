package flags

import (
	"fmt"
	"testing"

	"github.com/traction-analytics/traction/internal/store"
)

func TestEvaluateFlagPrecedenceAndTrace(t *testing.T) {
	prereq := store.FeatureFlag{
		ID:            "flg_pre",
		Key:           "new-shell",
		Type:          store.FlagTypeBoolean,
		HashAttribute: "distinct_id",
		Variants: []store.FlagVariant{
			{Key: "false", Value: false},
			{Key: "true", Value: true},
		},
		Config: &store.FlagConfig{
			Enabled:           true,
			DefaultVariantKey: "true",
			OffVariantKey:     "false",
			RolloutBps:        10000,
		},
	}

	target := store.FeatureFlag{
		ID:            "flg_main",
		Key:           "checkout-theme",
		Type:          store.FlagTypeString,
		Salt:          "salt_abc",
		HashAttribute: "distinct_id",
		Variants: []store.FlagVariant{
			{Key: "control", Value: "light", Payload: map[string]any{"btn": "blue"}},
			{Key: "dark", Value: "dark", Payload: map[string]any{"btn": "emerald"}},
			{Key: "vip", Value: "gold", Payload: map[string]any{"btn": "amber"}},
		},
		Config: &store.FlagConfig{
			Enabled:           true,
			DefaultVariantKey: "control",
			OffVariantKey:     "control",
			RolloutBps:        10000,
			Prerequisites:     []store.FlagPrerequisite{{FlagKey: "new-shell", VariantKey: "true"}},
			Overrides:         []store.FlagOverride{{Attribute: "email", Value: "vip@acme.io", VariantKey: "vip"}},
			Rules: []store.FlagRuleGroup{
				{
					Description: "Beta orgs or semver >= 2.0",
					OrGroups: [][]store.FlagCondition{
						{{Property: "plan", Operator: "in", Value: []string{"pro", "enterprise"}}, {Property: "country", Operator: "not_equals", Value: "XX"}},
						{{Property: "app_version", Operator: "semver_gte", Value: "2.0.0"}},
					},
					VariantKey: "dark",
					RolloutBps: 10000,
				},
			},
			Version: 3,
		},
	}
	all := map[string]store.FeatureFlag{
		"new-shell":      prereq,
		"checkout-theme": target,
	}

	// Override beats rules.
	ov := EvaluateFlag(target, all, nil, EvalContext{
		DistinctID: "u1",
		Properties: map[string]any{"email": "vip@acme.io", "plan": "pro"},
	}, nil, true)
	if ov.Reason != "OVERRIDE" || ov.Variant != "vip" || ov.Value != "gold" || len(ov.Trace) == 0 {
		t.Fatalf("expected OVERRIDE -> vip with trace, got %+v", ov)
	}

	// OR branch 2 (semver) matches.
	sv := EvaluateFlag(target, all, nil, EvalContext{
		DistinctID: "u2",
		Properties: map[string]any{"app_version": "2.4.1"},
	}, nil, true)
	if sv.Reason != "RULE_MATCH" || sv.Variant != "dark" || sv.Value != "dark" {
		t.Fatalf("expected semver rule match -> dark, got %+v", sv)
	}

	// Prerequisite failure blocks evaluation.
	prereq.Config.Enabled = false
	all["new-shell"] = prereq
	pf := EvaluateFlag(target, all, nil, EvalContext{
		DistinctID: "u1",
		Properties: map[string]any{"email": "vip@acme.io"},
	}, nil, true)
	if pf.Reason != "PREREQUISITE_FAILED" || pf.Variant != "control" {
		t.Fatalf("expected PREREQUISITE_FAILED -> control, got %+v", pf)
	}
}

func TestEvaluateFlagStickinessAndSegments(t *testing.T) {
	seg := store.FlagSegment{
		Key:         "beta_users",
		IncludedIDs: []string{"founder_1"},
		ExcludedIDs: []string{"blocked_1"},
		Conditions:  []store.FlagCondition{{Property: "email", Operator: "ends_with", Value: "@internal.io"}},
	}
	segs := map[string]store.FlagSegment{"beta_users": seg}

	flag := store.FeatureFlag{
		Key:           "sticky-flag",
		Type:          store.FlagTypeBoolean,
		Salt:          "s1",
		HashAttribute: "distinct_id",
		Variants:      []store.FlagVariant{{Key: "false", Value: false}, {Key: "true", Value: true}},
		Config: &store.FlagConfig{
			Enabled:           true,
			DefaultVariantKey: "true",
			OffVariantKey:     "false",
			RolloutBps:        1000, // 10%
		},
	}

	enabledAt10 := map[string]bool{}
	for i := 0; i < 1000; i++ {
		uid := fmt.Sprintf("user_%d", i)
		if EvaluateFlag(flag, nil, segs, EvalContext{DistinctID: uid}, nil, false).Enabled {
			enabledAt10[uid] = true
		}
	}
	// Increasing rollout from 10% to 25% must NEVER turn off anyone who was enabled at 10%.
	flag.Config.RolloutBps = 2500
	for uid := range enabledAt10 {
		if !EvaluateFlag(flag, nil, segs, EvalContext{DistinctID: uid}, nil, false).Enabled {
			t.Fatalf("stickiness violated for user %s when ramping 10%% -> 25%%", uid)
		}
	}

	// Segment inclusion / exclusion.
	flag.Config.RolloutBps = 0
	flag.Config.Rules = []store.FlagRuleGroup{{
		Conditions: []store.FlagCondition{{Operator: "in_segment", Value: "beta_users"}},
		VariantKey: "true",
	}}
	if !EvaluateFlag(flag, nil, segs, EvalContext{DistinctID: "founder_1"}, nil, false).Enabled {
		t.Fatalf("expected included segment user to match")
	}
	if EvaluateFlag(flag, nil, segs, EvalContext{DistinctID: "blocked_1", Properties: map[string]any{"email": "a@internal.io"}}, nil, false).Enabled {
		t.Fatalf("expected excluded segment user to fail")
	}
}

func TestEvaluateFlagCycleSafeAndInvalidRegex(t *testing.T) {
	a := store.FeatureFlag{
		Key: "a", Type: store.FlagTypeBoolean,
		Variants: []store.FlagVariant{{Key: "false", Value: false}, {Key: "true", Value: true}},
		Config:   &store.FlagConfig{Enabled: true, Prerequisites: []store.FlagPrerequisite{{FlagKey: "b"}}},
	}
	b := store.FeatureFlag{
		Key: "b", Type: store.FlagTypeBoolean,
		Variants: []store.FlagVariant{{Key: "false", Value: false}, {Key: "true", Value: true}},
		Config: &store.FlagConfig{
			Enabled:       true,
			Prerequisites: []store.FlagPrerequisite{{FlagKey: "a"}},
			Rules:         []store.FlagRuleGroup{{Conditions: []store.FlagCondition{{Property: "name", Operator: "regex", Value: "[invalid"}}}},
		},
	}
	all := map[string]store.FeatureFlag{"a": a, "b": b}
	res := EvaluateFlag(a, all, nil, EvalContext{DistinctID: "u1", Properties: map[string]any{"name": "x"}}, nil, false)
	if res.Reason != "PREREQUISITE_FAILED" {
		t.Fatalf("expected cycle detection to fail safely, got %+v", res)
	}
}

func TestEvaluateFlagNamespaceExclusion(t *testing.T) {
	rng := [2]int{0, 5000}
	flag := store.FeatureFlag{
		Key:            "exp-checkout",
		Type:           store.FlagTypeBoolean,
		Salt:           "s_ns",
		HashAttribute:  "distinct_id",
		NamespaceID:    "ns_1",
		NamespaceKey:   "checkout",
		NamespaceRange: &rng,
		Variants:       []store.FlagVariant{{Key: "false", Value: false}, {Key: "true", Value: true}},
		Config: &store.FlagConfig{
			Enabled:           true,
			DefaultVariantKey: "true",
			OffVariantKey:     "false",
			RolloutBps:        10000,
		},
	}

	var insideID, outsideID string
	for i := 0; i < 500; i++ {
		uid := fmt.Sprintf("user_ns_%d", i)
		b := DeterministicBucketBps("ns:ns_1", "checkout", uid)
		if b < 5000 && insideID == "" {
			insideID = uid
		}
		if b >= 5000 && outsideID == "" {
			outsideID = uid
		}
		if insideID != "" && outsideID != "" {
			break
		}
	}
	if insideID == "" || outsideID == "" {
		t.Fatal("failed to find inside and outside namespace users")
	}

	inRes := EvaluateFlag(flag, nil, nil, EvalContext{DistinctID: insideID}, nil, true)
	if !inRes.Enabled || inRes.Reason == "NAMESPACE_EXCLUDED" {
		t.Fatalf("expected inside user to evaluate enabled, got %+v", inRes)
	}
	outRes := EvaluateFlag(flag, nil, nil, EvalContext{DistinctID: outsideID}, nil, true)
	if outRes.Enabled || outRes.Reason != "NAMESPACE_EXCLUDED" || outRes.Variant != "false" {
		t.Fatalf("expected outside user to be NAMESPACE_EXCLUDED off, got %+v", outRes)
	}
}

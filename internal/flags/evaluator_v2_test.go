package flags

import (
	"fmt"
	"testing"

	"github.com/traction-analytics/traction/internal/store"
)

func TestEvaluateFlagV2PrecedenceAndTrace(t *testing.T) {
	prereq := store.FeatureFlagV2{
		ID:            "flg_pre",
		Key:           "new-shell",
		Type:          store.FlagTypeBoolean,
		HashAttribute: "distinct_id",
		Variants: []store.FlagVariant{
			{Key: "false", Value: false},
			{Key: "true", Value: true},
		},
		Config: &store.FlagConfigV2{
			Enabled:           true,
			DefaultVariantKey: "true",
			OffVariantKey:     "false",
			RolloutBps:        10000,
		},
	}

	target := store.FeatureFlagV2{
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
		Config: &store.FlagConfigV2{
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
	all := map[string]store.FeatureFlagV2{
		"new-shell":      prereq,
		"checkout-theme": target,
	}

	// Override beats rules.
	ov := EvaluateFlagV2(target, all, nil, EvalContext{
		DistinctID: "u1",
		Properties: map[string]any{"email": "vip@acme.io", "plan": "pro"},
	}, nil, true)
	if ov.Reason != "OVERRIDE" || ov.Variant != "vip" || ov.Value != "gold" || len(ov.Trace) == 0 {
		t.Fatalf("expected OVERRIDE -> vip with trace, got %+v", ov)
	}

	// OR branch 2 (semver) matches.
	sv := EvaluateFlagV2(target, all, nil, EvalContext{
		DistinctID: "u2",
		Properties: map[string]any{"app_version": "2.4.1"},
	}, nil, true)
	if sv.Reason != "RULE_MATCH" || sv.Variant != "dark" || sv.Value != "dark" {
		t.Fatalf("expected semver rule match -> dark, got %+v", sv)
	}

	// Prerequisite failure blocks evaluation.
	prereq.Config.Enabled = false
	all["new-shell"] = prereq
	pf := EvaluateFlagV2(target, all, nil, EvalContext{
		DistinctID: "u1",
		Properties: map[string]any{"email": "vip@acme.io"},
	}, nil, true)
	if pf.Reason != "PREREQUISITE_FAILED" || pf.Variant != "control" {
		t.Fatalf("expected PREREQUISITE_FAILED -> control, got %+v", pf)
	}
}

func TestEvaluateFlagV2StickinessAndSegments(t *testing.T) {
	seg := store.FlagSegment{
		Key:         "beta_users",
		IncludedIDs: []string{"founder_1"},
		ExcludedIDs: []string{"blocked_1"},
		Conditions:  []store.FlagCondition{{Property: "email", Operator: "ends_with", Value: "@internal.io"}},
	}
	segs := map[string]store.FlagSegment{"beta_users": seg}

	flag := store.FeatureFlagV2{
		Key:           "sticky-flag",
		Type:          store.FlagTypeBoolean,
		Salt:          "s1",
		HashAttribute: "distinct_id",
		Variants:      []store.FlagVariant{{Key: "false", Value: false}, {Key: "true", Value: true}},
		Config: &store.FlagConfigV2{
			Enabled:           true,
			DefaultVariantKey: "true",
			OffVariantKey:     "false",
			RolloutBps:        1000, // 10%
		},
	}

	enabledAt10 := map[string]bool{}
	for i := 0; i < 1000; i++ {
		uid := fmt.Sprintf("user_%d", i)
		if EvaluateFlagV2(flag, nil, segs, EvalContext{DistinctID: uid}, nil, false).Enabled {
			enabledAt10[uid] = true
		}
	}
	// Increasing rollout from 10% to 25% must NEVER turn off anyone who was enabled at 10%.
	flag.Config.RolloutBps = 2500
	for uid := range enabledAt10 {
		if !EvaluateFlagV2(flag, nil, segs, EvalContext{DistinctID: uid}, nil, false).Enabled {
			t.Fatalf("stickiness violated for user %s when ramping 10%% -> 25%%", uid)
		}
	}

	// Segment inclusion / exclusion.
	flag.Config.RolloutBps = 0
	flag.Config.Rules = []store.FlagRuleGroup{{
		Conditions: []store.FlagCondition{{Operator: "in_segment", Value: "beta_users"}},
		VariantKey: "true",
	}}
	if !EvaluateFlagV2(flag, nil, segs, EvalContext{DistinctID: "founder_1"}, nil, false).Enabled {
		t.Fatalf("expected included segment user to match")
	}
	if EvaluateFlagV2(flag, nil, segs, EvalContext{DistinctID: "blocked_1", Properties: map[string]any{"email": "a@internal.io"}}, nil, false).Enabled {
		t.Fatalf("expected excluded segment user to fail")
	}
}

func TestEvaluateFlagV2CycleSafeAndInvalidRegex(t *testing.T) {
	a := store.FeatureFlagV2{
		Key: "a", Type: store.FlagTypeBoolean,
		Variants: []store.FlagVariant{{Key: "false", Value: false}, {Key: "true", Value: true}},
		Config:   &store.FlagConfigV2{Enabled: true, Prerequisites: []store.FlagPrerequisite{{FlagKey: "b"}}},
	}
	b := store.FeatureFlagV2{
		Key: "b", Type: store.FlagTypeBoolean,
		Variants: []store.FlagVariant{{Key: "false", Value: false}, {Key: "true", Value: true}},
		Config: &store.FlagConfigV2{
			Enabled:       true,
			Prerequisites: []store.FlagPrerequisite{{FlagKey: "a"}},
			Rules:         []store.FlagRuleGroup{{Conditions: []store.FlagCondition{{Property: "name", Operator: "regex", Value: "[invalid"}}}},
		},
	}
	all := map[string]store.FeatureFlagV2{"a": a, "b": b}
	res := EvaluateFlagV2(a, all, nil, EvalContext{DistinctID: "u1", Properties: map[string]any{"name": "x"}}, nil, false)
	if res.Reason != "PREREQUISITE_FAILED" {
		t.Fatalf("expected cycle detection to fail safely, got %+v", res)
	}
}

package flags

import (
	"fmt"
	"testing"

	"github.com/traction-analytics/traction/internal/store"
)

func TestEvaluateFlagDeterministicRollout(t *testing.T) {
	flag := store.FeatureFlag{
		Key:               "new-billing-ui",
		Enabled:           true,
		RolloutPercentage: 50,
	}

	// Deterministic stability: same user always gets the exact same evaluation.
	first := EvaluateFlag(flag, "user_stable_42", nil)
	for i := 0; i < 100; i++ {
		if EvaluateFlag(flag, "user_stable_42", nil) != first {
			t.Fatalf("feature flag rollout is not deterministic")
		}
	}

	// Distribution sanity across 2,000 users at 50% rollout (expect ~45%-55%).
	enabledCount := 0
	const total = 2000
	for i := 0; i < total; i++ {
		if EvaluateFlag(flag, fmt.Sprintf("user_%d", i), nil) {
			enabledCount++
		}
	}
	ratio := float64(enabledCount) / float64(total)
	if ratio < 0.42 || ratio > 0.58 {
		t.Fatalf("expected ~50%% rollout distribution, got %.2f%% (%d/%d)", ratio*100, enabledCount, total)
	}
}

func TestEvaluateFlagDisabledAndRules(t *testing.T) {
	disabled := store.FeatureFlag{
		Key:               "dark-mode-v2",
		Enabled:           false,
		RolloutPercentage: 100,
	}
	if EvaluateFlag(disabled, "user_1", map[string]any{"email": "a@acme.io"}) {
		t.Fatalf("disabled flag must always evaluate false")
	}

	targeted := store.FeatureFlag{
		Key:               "enterprise-export",
		Enabled:           true,
		RolloutPercentage: 100,
		Rules: []store.FlagRule{
			{Property: "email", Operator: "ends_with", Value: "@acme.io"},
			{Property: "plan", Operator: "equals", Value: "team"},
			{Property: "region", Operator: "contains", Value: "us-"},
		},
	}

	if !EvaluateFlag(targeted, "u1", map[string]any{
		"email":  "eng@acme.io",
		"plan":   "team",
		"region": "us-east-1",
	}) {
		t.Fatalf("expected matching user properties to enable flag")
	}

	if EvaluateFlag(targeted, "u2", map[string]any{
		"email":  "eng@other.com",
		"plan":   "team",
		"region": "us-east-1",
	}) {
		t.Fatalf("expected non-matching ends_with rule to return false")
	}

	if EvaluateFlag(targeted, "u3", map[string]any{
		"email": "eng@acme.io",
		"plan":  "free",
	}) {
		t.Fatalf("expected non-matching equals rule to return false")
	}
}

package sqlite_test

import (
	"context"
	"testing"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

func TestExperimentCountsOnlyWhoWasDrawn(t *testing.T) {
	bundle, projID := setupTestBundle(t)
	ctx := context.Background()
	start := time.Now().UTC().Add(-time.Hour)
	var events []store.Event
	seen := func(who, variant, reason string, after time.Duration) {
		props := `{"$feature_flag":"checkout","$feature_flag_response":"` + variant + `"`
		if reason != "" {
			props += `,"$feature_flag_reason":"` + reason + `"`
		}
		events = append(events, store.Event{ID: who + variant + reason, ProjectID: projID, EventName: "$feature_flag_called", DistinctID: who, Timestamp: start.Add(after), PropertiesJSON: props + "}"})
	}
	seen("ana", "control", "DEFAULT_ROLLOUT", time.Minute)
	seen("bob", "treatment", "RULE_MATCH", time.Minute)
	seen("old_sdk", "control", "", time.Minute)
	seen("elsewhere", "control", "NAMESPACE_EXCLUDED", time.Minute)
	seen("outside", "control", "NOT_IN_ROLLOUT", time.Minute)
	seen("tester", "treatment", "OVERRIDE", time.Minute)
	// Saw the off variant before the flag was on, then drew the other one.
	seen("early", "control", "DISABLED", time.Minute)
	seen("early", "treatment", "DEFAULT_ROLLOUT", 2*time.Minute)
	if err := bundle.Events.InsertEventsBatch(ctx, events); err != nil {
		t.Fatal(err)
	}
	h, err := bundle.Experiments.QueryExperimentHealth(ctx, &store.Experiment{
		ProjectID: projID, StartedAt: &start, Variants: []store.ExperimentVariant{{Key: "control"}, {Key: "treatment"}},
	}, "checkout")
	if err != nil {
		t.Fatal(err)
	}
	if h.TotalUsers != 4 || h.CountsByVariant["control"] != 2 || h.CountsByVariant["treatment"] != 2 || h.MultipleExposed != 0 {
		t.Fatalf("want ana and old_sdk against bob and early, got %+v", h)
	}
}

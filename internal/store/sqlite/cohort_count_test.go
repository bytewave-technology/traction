package sqlite_test

import (
	"context"
	"testing"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

func TestCohortCountsPeopleNotTheirIDs(t *testing.T) {
	bundle, projID := setupTestBundle(t)
	ctx := context.Background()
	for _, who := range []string{"ana", "bob"} {
		if _, err := bundle.Identity.UpsertPerson(ctx, projID, who, map[string]any{"plan": "pro"}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := bundle.Identity.AliasDistinctID(ctx, projID, "anon_1", "ana"); err != nil {
		t.Fatal(err)
	}
	def := store.CohortDefinition{Match: "all", Conditions: []store.CohortCondition{{Kind: "property", Property: "plan", Operator: "equals", Value: "pro"}}}
	if n, err := bundle.Identity.CountCohort(ctx, projID, def); err != nil || n != 2 {
		t.Fatalf("want 2 people, got %d (%v)", n, err)
	}
	if ids, _ := bundle.Identity.EvaluateCohortMembers(ctx, projID, def); !ids["anon_1"] || !ids["bob"] {
		t.Fatalf("every ID of a member must still match, got %v", ids)
	}
}

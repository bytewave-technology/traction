package flags

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/traction-analytics/traction/internal/store"
)

// The server, the Go SDK and the Node SDK each decide flags on their own.
// sdk/testdata/flag-cases.json is what all three must answer.
func TestSharedFlagCases(t *testing.T) {
	raw, err := os.ReadFile("../../sdk/testdata/flag-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Bundle store.FlagDefinitionsBundle `json:"bundle"`
		Cases  []struct {
			Flag       string                    `json:"flag"`
			DistinctID string                    `json:"distinct_id"`
			Properties map[string]any            `json:"properties"`
			Groups     map[string]map[string]any `json:"groups"`
			Want       struct {
				Variant string `json:"variant"`
				Value   any    `json:"value"`
				Enabled bool   `json:"enabled"`
				Reason  string `json:"reason"`
			} `json:"want"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	for _, c := range file.Cases {
		// The server finds a cohort's people in the database.
		plan, _ := c.Properties["plan"].(string)
		trial, _ := c.Properties["trial"].(bool)
		got := EvaluateAll(&file.Bundle, EvalContext{
			DistinctID: c.DistinctID, Properties: c.Properties, Groups: c.Groups,
			CohortIDs: map[string]bool{"paying": plan == "team" || plan == "business" || trial},
		}, false)[c.Flag]
		if got.Variant != c.Want.Variant || got.Enabled != c.Want.Enabled || got.Reason != c.Want.Reason || !reflect.DeepEqual(got.Value, c.Want.Value) {
			t.Errorf("%s for %s %v %v: got %s %v %v %s, want %+v", c.Flag, c.DistinctID, c.Properties, c.Groups, got.Variant, got.Value, got.Enabled, got.Reason, c.Want)
		}
	}
}

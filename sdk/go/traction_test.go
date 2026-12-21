package traction

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestSharedFlagCases(t *testing.T) {
	raw, err := os.ReadFile("../testdata/flag-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Bundle definitionsBundle `json:"bundle"`
		Cases  []struct {
			Flag       string         `json:"flag"`
			DistinctID string         `json:"distinct_id"`
			Properties map[string]any `json:"properties"`
			Groups     map[string]any `json:"groups"`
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
	c := &Client{flags: map[string]flagDef{}, bundle: file.Bundle, exposed: map[string]struct{}{}}
	for _, f := range file.Bundle.Flags {
		c.flags[f.Key] = f
	}
	for _, tc := range file.Cases {
		if tc.Groups != nil {
			tc.Properties["$groups"] = tc.Groups
		}
		got, ok := c.evalLocal(tc.Flag, tc.DistinctID, tc.Properties)
		if !ok || got.variant != tc.Want.Variant || got.enabled != tc.Want.Enabled || got.reason != tc.Want.Reason || !reflect.DeepEqual(got.value, tc.Want.Value) {
			t.Errorf("%s for %s %v: got %+v, want %+v", tc.Flag, tc.DistinctID, tc.Properties, got, tc.Want)
		}
	}
	if last := c.queue[len(c.queue)-1]; last.Properties["$feature_flag_reason"] != file.Cases[len(file.Cases)-1].Want.Reason {
		t.Errorf("the exposure must say why the person got the variant, got %v", last.Properties)
	}
}

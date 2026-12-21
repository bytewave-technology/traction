package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

// A rule can read a workspace's properties: the ones Traction keeps from
// $groupidentify, or the ones the caller sends in group_properties. A plain
// person rule never matches on them.
func TestFlagRulesReadGroupProperties(t *testing.T) {
	ts, cookie, proj, _ := setupFullTestServer(t)
	projID := proj["id"].(string)
	key := proj["public_write_key"].(string)

	resp := doAuthed(t, "GET", ts.URL+"/api/projects/"+projID+"/environments", cookie, nil)
	var envs struct {
		Environments []store.Environment `json:"environments"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&envs)
	resp.Body.Close()

	resp = doAuthed(t, "POST", ts.URL+"/api/projects/"+projID+"/flags", cookie, map[string]any{
		"key": "ci", "type": "boolean", "hash_attribute": "group:workspace",
		"config": map[string]any{
			"environment_id": envs.Environments[0].ID, "enabled": true, "rollout_bps": 0,
			"rules": []map[string]any{{
				"description": "Pro workspaces",
				"conditions":  []map[string]any{{"source": "group:workspace", "property": "plan", "operator": "equals", "value": "pro"}},
				"rollout_bps": 10000,
			}},
		},
	})
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create flag = %d", resp.StatusCode)
	}

	batch, _ := json.Marshal(map[string]any{"api_key": key, "batch": []map[string]any{{
		"event": "$groupidentify", "distinct_id": "$workspace_ws_pro", "timestamp": time.Now().UTC().Format(time.RFC3339Nano),
		"properties": map[string]any{"$group_type": "workspace", "$group_key": "ws_pro", "$group_set": map[string]any{"plan": "pro"}},
	}}})
	r, _ := http.Post(ts.URL+"/batch/", "application/json", bytes.NewReader(batch))
	r.Body.Close()

	ask := func(body map[string]any) bool {
		t.Helper()
		body["token"] = key
		raw, _ := json.Marshal(body)
		resp, err := http.Post(ts.URL+"/flags/?v=2", "application/json", bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out struct {
			FeatureFlags map[string]any `json:"featureFlags"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return out.FeatureFlags["ci"] == true
	}

	deadline := time.Now().Add(3 * time.Second)
	for !ask(map[string]any{"distinct_id": "usr_1", "groups": map[string]any{"workspace": "ws_pro"}}) {
		if time.Now().After(deadline) {
			t.Fatal("a workspace Traction knows as pro does not get the flag")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if ask(map[string]any{"distinct_id": "usr_1", "groups": map[string]any{"workspace": "ws_free"}}) {
		t.Error("a workspace with no plan gets the flag")
	}
	if !ask(map[string]any{"distinct_id": "usr_2", "groups": map[string]any{"workspace": "ws_new"},
		"group_properties": map[string]any{"workspace": map[string]any{"plan": "pro"}}}) {
		t.Error("group_properties sent with the request are not read")
	}
	if ask(map[string]any{"distinct_id": "usr_1", "groups": map[string]any{"workspace": "ws_pro"},
		"group_properties": map[string]any{"workspace": map[string]any{"plan": "free"}}}) {
		t.Error("what the request says of the workspace should win over what is stored")
	}
	if ask(map[string]any{"distinct_id": "usr_3", "person_properties": map[string]any{"plan": "pro"}}) {
		t.Error("a person's plan matched a workspace rule")
	}

	// The rule editor offers the workspace once a request named it.
	resp = doAuthed(t, "GET", ts.URL+"/api/projects/"+projID+"/group-types", cookie, nil)
	var types struct {
		GroupTypes []struct {
			GroupType string `json:"group_type"`
		} `json:"group_types"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&types)
	resp.Body.Close()
	if len(types.GroupTypes) == 0 || types.GroupTypes[0].GroupType != "workspace" {
		t.Errorf("group types = %+v", types.GroupTypes)
	}
}

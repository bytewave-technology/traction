package server_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

// Without cookies, a browser that signed out has the ID it had before signing
// in, which now leads to that person: their flags must not come with it.
func TestSignedOutVisitorDoesNotGetThePersonsFlags(t *testing.T) {
	th := newTestHarness(t, true)
	signup := doJSON(t, th.handler, http.MethodPost, "/api/auth/signup", map[string]any{
		"email": "a@example.com", "password": "password123", "name": "A",
	}, nil)
	var body struct {
		DefaultProject store.Project `json:"default_project"`
	}
	_ = json.Unmarshal(signup.Body.Bytes(), &body)
	proj, cookies := body.DefaultProject, signup.Result().Cookies()

	var envs struct {
		Environments []store.Environment `json:"environments"`
	}
	_ = json.Unmarshal(doJSON(t, th.handler, http.MethodGet, "/api/projects/"+proj.ID+"/environments", nil, cookies).Body.Bytes(), &envs)
	created := doJSON(t, th.handler, http.MethodPost, "/api/projects/"+proj.ID+"/flags", map[string]any{
		"key": "pro-only",
		"config": map[string]any{
			"environment_id": envs.Environments[0].ID, "enabled": true,
			"default_variant_key": "true", "off_variant_key": "false", "rollout_bps": 0,
			"rules": []map[string]any{{
				"conditions":  []map[string]any{{"property": "plan", "operator": "equals", "value": "pro"}},
				"variant_key": "true", "rollout_bps": 10000,
			}},
		},
	}, cookies)
	if created.Code != http.StatusCreated {
		t.Fatalf("create flag: %d %s", created.Code, created.Body.String())
	}

	flagFor := func(distinctID string) bool {
		res := doJSON(t, th.handler, http.MethodPost, "/ingest/flags", map[string]any{
			"public_write_key": proj.PublicWriteKey, "distinct_id": distinctID,
		}, nil)
		var out struct {
			Flags map[string]bool `json:"flags"`
		}
		_ = json.Unmarshal(res.Body.Bytes(), &out)
		return out.Flags["pro-only"]
	}

	doJSON(t, th.handler, http.MethodPost, "/ingest/batch", map[string]any{
		"api_key": proj.PublicWriteKey,
		"events":  []map[string]any{{"event": "$pageview", "pathname": "/"}, {"event": "$identify", "distinct_id": "ana", "properties": map[string]any{"plan": "pro"}}},
	}, nil)
	deadline := time.Now().Add(5 * time.Second)
	for !flagFor("ana") {
		if time.Now().After(deadline) {
			t.Fatal("the signed-in person never got their flag")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if flagFor("") {
		t.Fatal("a signed-out visitor got the flag of the person who signed in from the same browser")
	}
}

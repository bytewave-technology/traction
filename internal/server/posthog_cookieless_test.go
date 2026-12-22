package server_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// posthog-js without consent sends every visitor under one ID,
// "$posthog_cookieless", and leaves telling them apart to the server.
func TestPostHogCookielessVisitorsAreCountedApart(t *testing.T) {
	ts, cookie, proj, _ := setupFullTestServer(t)
	projID := proj["id"].(string)
	key := proj["public_write_key"].(string)
	now := time.Now().UTC().Format(time.RFC3339Nano)

	send := func(ip string, events ...map[string]any) {
		t.Helper()
		for _, ev := range events {
			ev["timestamp"] = now
			ev["properties"].(map[string]any)["token"] = key
		}
		body, _ := json.Marshal(events)
		req, _ := http.NewRequest("POST", ts.URL+"/e/", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "Mozilla/5.0 Chrome/140.0")
		req.Header.Set("X-Forwarded-For", ip)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		// posthog-js sends again whatever is not answered with 200.
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("/e/ = %d", resp.StatusCode)
		}
	}
	view := func(path string) map[string]any {
		return map[string]any{"event": "$pageview", "properties": map[string]any{
			"distinct_id": "$posthog_cookieless", "$cookieless_mode": true, "$device_id": nil,
			"$lib": "web", "$pathname": path, "$current_url": "https://shop.test" + path,
		}}
	}
	home, pricing := view("/"), view("/pricing")
	home["uuid"], pricing["uuid"] = "01a29c1e-0000-7000-8000-000000000001", "01a29c1e-0000-7000-8000-000000000002"
	send("203.0.113.1", home, pricing)
	send("203.0.113.1", home, pricing) // The answer got lost: the same two again.
	send("203.0.113.2", view("/"))
	// Two people sign in, each still naming the shared ID as who they were.
	for ip, user := range map[string]string{"203.0.113.3": "usr_1", "203.0.113.4": "usr_2"} {
		send(ip, map[string]any{"event": "$identify", "distinct_id": user, "properties": map[string]any{
			"distinct_id": user, "$anon_distinct_id": "$posthog_cookieless", "$lib": "web",
		}})
	}
	// A server says whose address it acts for: it places nobody, and is not kept.
	send("203.0.113.5", map[string]any{"event": "deploy_live", "distinct_id": "usr_1", "properties": map[string]any{
		"$lib": "hangar-api", "$ip": "198.51.100.77",
	}})

	sql := func(q string) [][]any {
		t.Helper()
		resp := doAuthed(t, "POST", ts.URL+"/api/projects/"+projID+"/sql", cookie, map[string]any{"query": q})
		defer resp.Body.Close()
		var out struct {
			Rows  [][]any `json:"rows"`
			Error string  `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		if out.Error != "" {
			t.Fatalf("sql: %s", out.Error)
		}
		return out.Rows
	}
	deadline := time.Now().Add(3 * time.Second)
	for len(sql(`SELECT id FROM events`)) < 6 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}

	visitors := sql(`SELECT distinct_id, COUNT(*) FROM events WHERE event_name = '$pageview' GROUP BY distinct_id ORDER BY 2 DESC`)
	if len(visitors) != 2 || visitors[0][1].(float64) != 2 || visitors[1][1].(float64) != 1 {
		t.Errorf("visitors = %v, want one with 2 views and one with 1", visitors)
	}
	for _, v := range visitors {
		if !strings.HasPrefix(v[0].(string), "anon_") {
			t.Errorf("visitor ID %v", v[0])
		}
	}
	if n := sql(`SELECT COUNT(*) FROM persons`); n[0][0].(float64) != 2 {
		t.Errorf("persons = %v, want usr_1 and usr_2 apart", n)
	}
	if n := sql(`SELECT COUNT(*) FROM events WHERE properties_json LIKE '%posthog_cookieless%' OR properties_json LIKE '%198.51.100.77%'`); n[0][0].(float64) != 0 {
		t.Errorf("%v events keep the shared ID or an address", n[0][0])
	}

	// Flags: two visitors behind the shared ID are not one person to a rollout.
	ask := func(ip string) map[string]any {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"token": key, "distinct_id": "$posthog_cookieless"})
		req, _ := http.NewRequest("POST", ts.URL+"/flags/?v=2", bytes.NewReader(body))
		req.Header.Set("User-Agent", "Mozilla/5.0 Chrome/140.0")
		req.Header.Set("X-Forwarded-For", ip)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out struct {
			FeatureFlags map[string]any `json:"featureFlags"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return out.FeatureFlags
	}
	resp := doAuthed(t, "GET", ts.URL+"/api/projects/"+projID+"/environments", cookie, nil)
	var envs struct {
		Environments []struct {
			ID string `json:"id"`
		} `json:"environments"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&envs)
	resp.Body.Close()
	resp = doAuthed(t, "POST", ts.URL+"/api/projects/"+projID+"/flags", cookie, map[string]any{
		"key": "half", "type": "boolean",
		"config": map[string]any{
			"environment_id": envs.Environments[0].ID, "enabled": true, "rollout_bps": 5000,
			"default_variant_key": "true", "off_variant_key": "false",
		},
	})
	resp.Body.Close()
	on := 0
	for i := 1; i <= 40; i++ {
		if ask(fmt.Sprintf("203.0.113.%d", i))["half"] == true {
			on++
		}
	}
	if on == 0 || on == 40 {
		t.Errorf("a flag at 50%% is on for %d of 40 visitors", on)
	}
}

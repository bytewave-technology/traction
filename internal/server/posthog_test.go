package server_test

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// A PostHog SDK pointed at Traction keeps working: posthog-node's /batch/
// as Hangar's API sends it, posthog-js's gzip and base64 bodies, and its
// flag call.
func TestPostHogSDKsWorkUnchanged(t *testing.T) {
	ts, cookie, proj, _ := setupFullTestServer(t)
	projID := proj["id"].(string)
	key := proj["public_write_key"].(string)
	post := func(path, contentType string, body []byte, header map[string]string) *http.Response {
		t.Helper()
		req, _ := http.NewRequest("POST", ts.URL+path, bytes.NewReader(body))
		req.Header.Set("Content-Type", contentType)
		for k, v := range header {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		return resp
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)

	// posthog-node, the way Hangar's API batches its events.
	nodeBatch, _ := json.Marshal(map[string]any{
		"api_key": key,
		"batch": []map[string]any{
			{"event": "workspace_created", "distinct_id": "usr_1", "timestamp": now, "properties": map[string]any{
				"$lib": "hangar-api", "$ip": "203.0.113.9", "$groups": map[string]any{"workspace": "ws_1"},
				"$set_once": map[string]any{"signup_source": "github"},
			}},
			{"event": "service_deployed", "distinct_id": "usr_1", "timestamp": now, "properties": map[string]any{
				"$lib": "hangar-api", "$groups": map[string]any{"workspace": "ws_1"}, "$set_once": map[string]any{"signup_source": "google"},
			}},
			{"event": "billing_charged", "distinct_id": "system", "timestamp": now, "properties": map[string]any{
				"$lib": "hangar-api", "$process_person_profile": false, "$groups": map[string]any{"workspace": "ws_2"},
			}},
			{"event": "$groupidentify", "distinct_id": "$workspace_ws_1", "timestamp": now, "properties": map[string]any{
				"$lib": "hangar-api", "$group_type": "workspace", "$group_key": "ws_1", "$group_set": map[string]any{"plan": "pro"},
			}},
		},
	})
	resp := post("/batch/", "application/json", nodeBatch, map[string]string{"User-Agent": "posthog-node/4.0.0", "CF-IPCountry": "US"})
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("/batch/ = %d", resp.StatusCode)
	}

	// posthog-js: gzip with ?compression=gzip-js, the token inside each event.
	jsEvents, _ := json.Marshal([]map[string]any{{
		"event": "$pageview", "timestamp": now, "properties": map[string]any{
			"token": key, "distinct_id": "anon_1", "$lib": "web", "$session_id": "sess_1",
			"$current_url": "https://app.test/w/ws_1/billing?utm_source=newsletter", "$pathname": "/w/ws_1/billing",
		},
	}})
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	_, _ = zw.Write(jsEvents)
	_ = zw.Close()
	if resp := post("/e/?compression=gzip-js&ver=1.200.0", "text/plain", gz.Bytes(), nil); resp.StatusCode != http.StatusAccepted {
		t.Fatalf("/e/ gzip = %d", resp.StatusCode)
	}

	// Older posthog-js: a form whose data is base64 JSON.
	single, _ := json.Marshal(map[string]any{"event": "clicked", "properties": map[string]any{"token": key, "distinct_id": "anon_1", "$lib": "web"}})
	form := url.Values{"data": {base64.StdEncoding.EncodeToString(single)}}.Encode()
	if resp := post("/i/v0/e/", "application/x-www-form-urlencoded", []byte(form), nil); resp.StatusCode != http.StatusAccepted {
		t.Fatalf("/i/v0/e/ form = %d", resp.StatusCode)
	}

	// A wrong key is refused.
	bad, _ := json.Marshal(map[string]any{"api_key": "phc_nope", "batch": []map[string]any{{"event": "x", "distinct_id": "y"}}})
	if resp := post("/batch/", "application/json", bad, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("/batch/ with a wrong key = %d", resp.StatusCode)
	}

	// Wait for the flusher, then read what was stored.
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
	rows := sql(`SELECT event_name, distinct_id, session_id, pathname, utm_source, country, group_0 FROM events ORDER BY event_name`)
	got := map[string][]any{}
	for _, r := range rows {
		got[r[0].(string)] = r
	}
	if len(got) != 6 {
		t.Fatalf("stored events = %v", rows)
	}
	if r := got["workspace_created"]; r[6] != "ws_1" || r[5] != "" {
		t.Errorf("server event: group %v, country %q (the sender's country must not stick)", r[6], r[5])
	}
	if r := got["$pageview"]; r[1] != "anon_1" || r[2] != "sess_1" || r[3] != "/w/ws_1/billing" || r[4] != "newsletter" {
		t.Errorf("posthog-js pageview = %v", r)
	}
	if r := got["billing_charged"]; r[6] != "ws_2" {
		t.Errorf("billing_charged group = %v", r[6])
	}
	if r := got["clicked"]; r[1] != "anon_1" {
		t.Errorf("form event = %v", r)
	}

	// $set_once kept the first value; $process_person_profile: false made no person.
	persons := sql(`SELECT json_extract(properties_json, '$.signup_source') FROM persons`)
	if len(persons) != 1 || persons[0][0] != "github" {
		t.Errorf("persons = %v", persons)
	}
	if g := sql(`SELECT json_extract(properties_json, '$.plan') FROM groups WHERE group_key = 'ws_1'`); len(g) != 1 || g[0][0] != "pro" {
		t.Errorf("group ws_1 = %v", g)
	}

	// Workspaces counted from PostHog events.
	resp = doAuthed(t, "POST", ts.URL+"/api/projects/"+projID+"/analytics/trends", cookie, map[string]any{
		"range": "7d", "series": []map[string]any{{"event": "$all", "math": "unique_groups", "math_group_type": "workspace"}},
	})
	var trend struct {
		Series []struct {
			Total float64 `json:"total"`
		} `json:"series"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&trend)
	resp.Body.Close()
	if len(trend.Series) != 1 || trend.Series[0].Total != 2 {
		t.Errorf("unique workspaces = %+v", trend.Series)
	}

	// posthog-js asks for flags at /decide/.
	decide, _ := json.Marshal(map[string]any{"token": key, "distinct_id": "anon_1", "groups": map[string]any{"workspace": "ws_1"}})
	resp = post("/decide/?v=3", "application/json", decide, nil)
	var flagsOut map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&flagsOut)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || flagsOut["featureFlags"] == nil || flagsOut["errorsWhileComputingFlags"] != false {
		t.Errorf("/decide/ = %d %v", resp.StatusCode, flagsOut)
	}
	if !strings.Contains(resp.Header.Get("Content-Type"), "json") {
		t.Errorf("/decide/ content type %q", resp.Header.Get("Content-Type"))
	}
}

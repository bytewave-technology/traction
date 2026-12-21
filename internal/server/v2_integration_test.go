package server_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/traction-analytics/traction/internal/billing"
	"github.com/traction-analytics/traction/internal/config"
	"github.com/traction-analytics/traction/internal/flags"
	"github.com/traction-analytics/traction/internal/ingest"
	"github.com/traction-analytics/traction/internal/metering"
	"github.com/traction-analytics/traction/internal/server"
	"github.com/traction-analytics/traction/internal/store"
	_ "github.com/traction-analytics/traction/internal/store/sqlite"
)

func setupV2TestServer(t *testing.T) (*httptest.Server, *http.Cookie, map[string]any, *ingest.BatchFlusher) {
	t.Helper()
	cfg := &config.Config{Port: "0", Mode: "standalone", DBPath: ":memory:", ReplayDir: t.TempDir(), SelfHosted: true, AppEnv: "development", AppURL: "http://localhost:8080", RetentionDays: 180}
	bundle, err := store.Open(cfg.Mode, cfg.DBPath, cfg.ReplayDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = bundle.Close() })
	flusher := ingest.NewBatchFlusher(bundle.Events, 100, 50*time.Millisecond)
	t.Cleanup(func() { _ = flusher.Shutdown(context.Background()) })
	evaluator := flags.NewEvaluator(bundle.Meta)
	meter := metering.NewMeter(bundle.Meta, true)
	t.Cleanup(func() { _ = meter.Shutdown(context.Background()) })
	srv := server.New(cfg, bundle, flusher, evaluator, meter, billing.NewService(cfg, bundle.Meta), nil)
	t.Cleanup(func() { srv.Close() })
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	body, _ := json.Marshal(map[string]any{"email": "owner@paas.dev", "password": "Password123!", "name": "Owner", "org_name": "PaaS", "project_name": "Core"})
	resp, err := http.Post(ts.URL+"/api/auth/signup", "application/json", bytes.NewReader(body))
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("signup failed: err=%v status=%v", err, resp.StatusCode)
	}
	var out struct {
		DefaultProject map[string]any `json:"default_project"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	return ts, resp.Cookies()[0], out.DefaultProject, flusher
}

func doAuthed(t *testing.T, method, url string, cookie *http.Cookie, payload any) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	if payload != nil {
		_ = json.NewEncoder(&buf).Encode(payload)
	}
	req, _ := http.NewRequest(method, url, &buf)
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s failed: %v", method, url, err)
	}
	return resp
}

func TestV2EndToEndFlagsSSEExperimentsSQLAndErrors(t *testing.T) {
	ts, cookie, proj, _ := setupV2TestServer(t)
	projID := proj["id"].(string)
	pubKey := proj["public_write_key"].(string)
	secKey := proj["secret_api_key"].(string)

	// 1. Environments seeded automatically.
	resp := doAuthed(t, "GET", ts.URL+"/api/projects/"+projID+"/environments", cookie, nil)
	var envOut struct {
		Environments []store.Environment `json:"environments"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&envOut)
	resp.Body.Close()
	if len(envOut.Environments) < 3 {
		t.Fatalf("expected 3 default environments, got %d", len(envOut.Environments))
	}
	prodEnvID := envOut.Environments[0].ID

	// 2. Create multivariate flag v2.
	resp = doAuthed(t, "POST", ts.URL+"/api/projects/"+projID+"/v2/flags", cookie, map[string]any{
		"key":            "paas-pricing",
		"name":           "PaaS Pricing Experiment",
		"type":           "string",
		"hash_attribute": "distinct_id",
		"variants": []map[string]any{
			{"key": "control", "name": "Control", "value": "v1"},
			{"key": "treatment", "name": "Treatment", "value": "v2", "payload": map[string]any{"discount": 20}},
		},
		"config": map[string]any{
			"environment_id":      prodEnvID,
			"enabled":             true,
			"default_variant_key": "control",
			"off_variant_key":     "control",
			"default_weights":     map[string]int{"control": 5000, "treatment": 5000},
			"rollout_bps":         10000,
		},
	})
	var flagOut struct {
		Flag store.FeatureFlagV2 `json:"flag"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&flagOut)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create flag v2 failed: %d", resp.StatusCode)
	}

	// 3. pk_ MUST be rejected from /ingest/flags/definitions; sk_ MUST succeed with ETag / 304.
	reqPub, _ := http.NewRequest("GET", ts.URL+"/ingest/flags/definitions", nil)
	reqPub.Header.Set("X-Traction-Key", pubKey)
	rPub, _ := http.DefaultClient.Do(reqPub)
	rPub.Body.Close()
	if rPub.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for pk_ on definitions endpoint, got %d", rPub.StatusCode)
	}

	reqSec, _ := http.NewRequest("GET", ts.URL+"/ingest/flags/definitions", nil)
	reqSec.Header.Set("X-Traction-Key", secKey)
	rSec, _ := http.DefaultClient.Do(reqSec)
	etag := rSec.Header.Get("ETag")
	rSec.Body.Close()
	if rSec.StatusCode != http.StatusOK || etag == "" {
		t.Fatalf("expected 200 with ETag for sk_, got %d etag=%q", rSec.StatusCode, etag)
	}
	req304, _ := http.NewRequest("GET", ts.URL+"/ingest/flags/definitions", nil)
	req304.Header.Set("X-Traction-Key", secKey)
	req304.Header.Set("If-None-Match", etag)
	r304, _ := http.DefaultClient.Do(req304)
	r304.Body.Close()
	if r304.StatusCode != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified, got %d", r304.StatusCode)
	}

	// 4. SSE real-time stream receives kill switch update promptly.
	sseCtx, cancelSSE := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelSSE()
	sseReq, _ := http.NewRequestWithContext(sseCtx, "GET", ts.URL+"/ingest/flags/stream?key="+secKey, nil)
	sseResp, err := http.DefaultClient.Do(sseReq)
	if err != nil {
		t.Fatalf("sse connect failed: %v", err)
	}
	defer sseResp.Body.Close()
	reader := bufio.NewReader(sseResp.Body)
	// Read initial connected event.
	line, _ := reader.ReadString('\n')
	if !strings.Contains(line, "connected") {
		t.Fatalf("expected SSE connected event, got %q", line)
	}
	updateCh := make(chan string, 1)
	go func() {
		for {
			l, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			if strings.Contains(l, "flag_update") {
				updateCh <- l
				return
			}
		}
	}()
	// Trigger update via API (kill switch off).
	rUpd := doAuthed(t, "PUT", ts.URL+"/api/projects/"+projID+"/v2/flags/"+flagOut.Flag.ID+"/environments/"+prodEnvID, cookie, map[string]any{
		"reason": "emergency kill switch",
		"config": map[string]any{"enabled": false, "default_variant_key": "control", "off_variant_key": "control", "rollout_bps": 10000},
	})
	rUpd.Body.Close()
	select {
	case msg := <-updateCh:
		if !strings.Contains(msg, "flag_update") {
			t.Fatalf("unexpected SSE event: %q", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for SSE flag_update")
	}

	// Rollback to v1.
	rRb := doAuthed(t, "POST", ts.URL+"/api/projects/"+projID+"/v2/flags/"+flagOut.Flag.ID+"/environments/"+prodEnvID+"/rollback", cookie, map[string]any{"version": 1})
	rRb.Body.Close()
	if rRb.StatusCode != http.StatusOK {
		t.Fatalf("rollback failed: %d", rRb.StatusCode)
	}

	// 5. Playground returns trace.
	rPlay := doAuthed(t, "POST", ts.URL+"/api/projects/"+projID+"/v2/flags/playground", cookie, map[string]any{
		"environment_id": prodEnvID,
		"flag_key":       "paas-pricing",
		"distinct_id":    "user_42",
	})
	var playOut struct {
		Result flags.EvaluationResult `json:"result"`
	}
	_ = json.NewDecoder(rPlay.Body).Decode(&playOut)
	rPlay.Body.Close()
	if len(playOut.Result.Trace) == 0 {
		t.Fatalf("expected evaluation trace from playground")
	}

	// 6. Identity merge + SQL Explorer read-only protection.
	batchBody, _ := json.Marshal(map[string]any{
		"api_key": pubKey,
		"events": []map[string]any{
			{"event": "signup_started", "distinct_id": "anon_99", "timestamp": time.Now().UTC().Add(-2 * time.Minute).Format(time.RFC3339Nano)},
			{"event": "$identify", "distinct_id": "usr_99", "properties": map[string]any{"$anon_distinct_id": "anon_99", "email": "dev@paas.dev"}, "timestamp": time.Now().UTC().Add(-1 * time.Minute).Format(time.RFC3339Nano)},
			{"event": "paid", "distinct_id": "usr_99", "timestamp": time.Now().UTC().Format(time.RFC3339Nano)},
		},
	})
	rb, _ := http.Post(ts.URL+"/ingest/batch", "application/json", bytes.NewReader(batchBody))
	rb.Body.Close()
	time.Sleep(150 * time.Millisecond)

	// Funnel v2 must unify anon_99 -> usr_99!
	rFun := doAuthed(t, "POST", ts.URL+"/api/projects/"+projID+"/analytics/funnel/v2", cookie, map[string]any{
		"steps": []string{"signup_started", "paid"},
		"range": "7d",
	})
	var funOut store.FunnelBreakdownReport
	_ = json.NewDecoder(rFun.Body).Decode(&funOut)
	rFun.Body.Close()
	if funOut.Overall == nil || funOut.Overall.OverallConversion != 100 {
		t.Fatalf("expected unified 100%% funnel conversion, got %+v", funOut.Overall)
	}

	// SQL Explorer allows SELECT and blocks destructive/system table queries.
	rSQL := doAuthed(t, "POST", ts.URL+"/api/projects/"+projID+"/sql", cookie, map[string]any{"query": "SELECT event_name, COUNT(*) AS cnt FROM events GROUP BY event_name"})
	if rSQL.StatusCode != http.StatusOK {
		t.Fatalf("expected valid SELECT SQL to succeed, got %d", rSQL.StatusCode)
	}
	rSQL.Body.Close()

	rBadSQL := doAuthed(t, "POST", ts.URL+"/api/projects/"+projID+"/sql", cookie, map[string]any{"query": "DELETE FROM events"})
	rBadSQL.Body.Close()
	if rBadSQL.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected DELETE SQL to be rejected, got %d", rBadSQL.StatusCode)
	}
	rSysSQL := doAuthed(t, "POST", ts.URL+"/api/projects/"+projID+"/sql", cookie, map[string]any{"query": "SELECT * FROM users"})
	rSysSQL.Body.Close()
	if rSysSQL.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected system table query to be rejected, got %d", rSysSQL.StatusCode)
	}

	// 7. Error tracking links active flags.
	errBody, _ := json.Marshal(map[string]any{
		"api_key":      pubKey,
		"type":         "TypeError",
		"message":      "Cannot read property 'plan' of undefined",
		"distinct_id":  "usr_99",
		"release":      "v1.4.2",
		"active_flags": map[string]any{"paas-pricing": "treatment"},
	})
	re, _ := http.Post(ts.URL+"/ingest/error", "application/json", bytes.NewReader(errBody))
	re.Body.Close()
	if re.StatusCode != http.StatusAccepted {
		t.Fatalf("expected error ingest 202, got %d", re.StatusCode)
	}
}

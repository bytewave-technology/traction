package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/traction-analytics/traction/internal/billing"
	"github.com/traction-analytics/traction/internal/config"
	"github.com/traction-analytics/traction/internal/flags"
	"github.com/traction-analytics/traction/internal/ingest"
	"github.com/traction-analytics/traction/internal/metering"
	"github.com/traction-analytics/traction/internal/server"
	"github.com/traction-analytics/traction/internal/store"
	"github.com/traction-analytics/traction/internal/store/sqlite"
)

type testHarness struct {
	srv     *server.Server
	handler http.Handler
	bundle  *store.Bundle
	flusher *ingest.BatchFlusher
	meter   *metering.Meter
}

func newTestHarness(t *testing.T, selfHosted bool) *testHarness {
	t.Helper()
	bundle, err := sqlite.Open(":memory:", t.TempDir())
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	cfg := &config.Config{
		Port:       "8080",
		Mode:       "standalone",
		SelfHosted: selfHosted,
		AppEnv:     "development",
		AppURL:     "http://localhost:8080",
	}
	flusher := ingest.NewBatchFlusher(bundle.Events, 10, 50*time.Millisecond)
	evaluator := flags.NewEvaluator(bundle.Flags)
	meter := metering.NewMeter(bundle.Meta, selfHosted)
	billingSvc := billing.NewService(cfg, bundle.Meta)
	srv := server.New(cfg, bundle, flusher, evaluator, meter, billingSvc, nil)

	t.Cleanup(func() {
		srv.Close()
		_ = flusher.Shutdown(context.Background())
		_ = meter.Shutdown(context.Background())
		_ = bundle.Close()
	})

	return &testHarness{
		srv:     srv,
		handler: srv.Handler(),
		bundle:  bundle,
		flusher: flusher,
		meter:   meter,
	}
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any, cookies []*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode json: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestMultitenantIsolationAndRBAC(t *testing.T) {
	th := newTestHarness(t, true)

	// Signup Tenant A (Owner)
	resA := doJSON(t, th.handler, http.MethodPost, "/api/auth/signup", map[string]any{
		"email":    "alice@tenant-a.io",
		"password": "password123",
		"name":     "Alice",
		"org_name": "Tenant A",
	}, nil)
	if resA.Code != http.StatusCreated {
		t.Fatalf("tenant A signup failed (%d): %s", resA.Code, resA.Body.String())
	}
	cookiesA := resA.Result().Cookies()
	var bodyA struct {
		Organizations  []store.Organization `json:"organizations"`
		DefaultProject store.Project        `json:"default_project"`
	}
	_ = json.Unmarshal(resA.Body.Bytes(), &bodyA)
	orgA := bodyA.Organizations[0]
	projA := bodyA.DefaultProject

	// Signup Tenant B (separate org)
	resB := doJSON(t, th.handler, http.MethodPost, "/api/auth/signup", map[string]any{
		"email":    "bob@tenant-b.io",
		"password": "password123",
		"name":     "Bob",
		"org_name": "Tenant B",
	}, nil)
	if resB.Code != http.StatusCreated {
		t.Fatalf("tenant B signup failed (%d): %s", resB.Code, resB.Body.String())
	}
	cookiesB := resB.Result().Cookies()

	// Cross-tenant isolation: Bob MUST receive 403 when accessing Tenant A's project analytics or flags.
	crossAnalytics := doJSON(t, th.handler, http.MethodGet, "/api/projects/"+projA.ID+"/analytics/web?range=7d", nil, cookiesB)
	if crossAnalytics.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-tenant analytics access, got %d", crossAnalytics.Code)
	}
	crossFlags := doJSON(t, th.handler, http.MethodGet, "/api/projects/"+projA.ID+"/flags", nil, cookiesB)
	if crossFlags.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-tenant flags access, got %d", crossFlags.Code)
	}

	// Add Bob to Tenant A as Viewer -> can read flags, CANNOT create flags or rotate project keys.
	addRes := doJSON(t, th.handler, http.MethodPost, "/api/orgs/"+orgA.ID+"/members", map[string]any{
		"email": "bob@tenant-b.io",
		"role":  "viewer",
	}, cookiesA)
	if addRes.Code != http.StatusOK {
		t.Fatalf("add viewer failed (%d): %s", addRes.Code, addRes.Body.String())
	}

	viewerRead := doJSON(t, th.handler, http.MethodGet, "/api/projects/"+projA.ID+"/flags", nil, cookiesB)
	if viewerRead.Code != http.StatusOK {
		t.Fatalf("expected viewer to read flags (200), got %d", viewerRead.Code)
	}

	viewerCreateFlag := doJSON(t, th.handler, http.MethodPost, "/api/projects/"+projA.ID+"/flags", map[string]any{
		"key":                "unauthorized-flag",
		"enabled":            true,
		"rollout_percentage": 100,
	}, cookiesB)
	if viewerCreateFlag.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when viewer tries to create flag, got %d", viewerCreateFlag.Code)
	}

	// Upgrade Bob to Member -> can create flags, still CANNOT rotate API keys (Admin+).
	_ = doJSON(t, th.handler, http.MethodPost, "/api/orgs/"+orgA.ID+"/members", map[string]any{
		"email": "bob@tenant-b.io",
		"role":  "member",
	}, cookiesA)

	envsRes := doJSON(t, th.handler, http.MethodGet, "/api/projects/"+projA.ID+"/environments", nil, cookiesB)
	var envs struct {
		Environments []store.Environment `json:"environments"`
	}
	_ = json.Unmarshal(envsRes.Body.Bytes(), &envs)
	if len(envs.Environments) == 0 {
		t.Fatalf("expected default environments, got %s", envsRes.Body.String())
	}
	memberCreateFlag := doJSON(t, th.handler, http.MethodPost, "/api/projects/"+projA.ID+"/flags", map[string]any{
		"key": "beta-search",
		"config": map[string]any{
			"environment_id":      envs.Environments[0].ID,
			"enabled":             true,
			"default_variant_key": "true",
			"off_variant_key":     "false",
			"rollout_bps":         10000,
		},
	}, cookiesB)
	if memberCreateFlag.Code != http.StatusCreated {
		t.Fatalf("expected member to create flag (201), got %d: %s", memberCreateFlag.Code, memberCreateFlag.Body.String())
	}

	memberRotate := doJSON(t, th.handler, http.MethodPost, "/api/projects/"+projA.ID+"/rotate-keys", nil, cookiesB)
	if memberRotate.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when member tries to rotate API keys, got %d", memberRotate.Code)
	}

	// Public flag evaluation reflects newly created flag in sub-ms!
	evalRes := doJSON(t, th.handler, http.MethodPost, "/ingest/flags", map[string]any{
		"public_write_key": projA.PublicWriteKey,
		"distinct_id":      "user_1",
	}, nil)
	if evalRes.Code != http.StatusOK {
		t.Fatalf("flag eval failed (%d): %s", evalRes.Code, evalRes.Body.String())
	}
	var evalBody struct {
		Flags map[string]bool `json:"flags"`
	}
	_ = json.Unmarshal(evalRes.Body.Bytes(), &evalBody)
	if !evalBody.Flags["beta-search"] {
		t.Fatalf("expected beta-search flag to evaluate true, got %+v", evalBody.Flags)
	}
}

func TestUsageMeteringQuotaEnforcement(t *testing.T) {
	// Cloud mode (SELF_HOSTED=false): enforces monthly event quotas.
	th := newTestHarness(t, false)

	res := doJSON(t, th.handler, http.MethodPost, "/api/auth/signup", map[string]any{
		"email":    "founder@saas.io",
		"password": "password123",
		"name":     "Founder",
	}, nil)
	if res.Code != http.StatusCreated {
		t.Fatalf("signup failed: %s", res.Body.String())
	}
	var body struct {
		Organizations  []store.Organization `json:"organizations"`
		DefaultProject store.Project        `json:"default_project"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &body)
	org := body.Organizations[0]
	proj := body.DefaultProject

	// Lower org limit to 3 events/month to test quota cutoff precisely.
	if err := th.bundle.Meta.UpdateOrganizationBilling(context.Background(), org.ID, store.PlanFree, "", "", "active", 3, 2); err != nil {
		t.Fatalf("update limits: %v", err)
	}

	// Batch of 2 events -> 202 Accepted
	r1 := doJSON(t, th.handler, http.MethodPost, "/ingest/batch", map[string]any{
		"api_key": proj.PublicWriteKey,
		"events": []map[string]any{
			{"event": "$pageview", "pathname": "/"},
			{"event": "clicked_cta", "pathname": "/"},
		},
	}, nil)
	if r1.Code != http.StatusAccepted {
		t.Fatalf("expected 202 for first 2 events, got %d: %s", r1.Code, r1.Body.String())
	}

	// Batch of 2 more events -> exceeds limit of 3 -> 429 Too Many Requests
	r2 := doJSON(t, th.handler, http.MethodPost, "/ingest/batch", map[string]any{
		"api_key": proj.PublicWriteKey,
		"events": []map[string]any{
			{"event": "$pageview", "pathname": "/pricing"},
			{"event": "signup_clicked", "pathname": "/pricing"},
		},
	}, nil)
	if r2.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 when exceeding monthly quota, got %d: %s", r2.Code, r2.Body.String())
	}
}

func TestSelfHostedDisablesQuotaLimitsAndHealthz(t *testing.T) {
	th := newTestHarness(t, true)

	// Healthz check + security headers
	hz := doJSON(t, th.handler, http.MethodGet, "/healthz", nil, nil)
	if hz.Code != http.StatusOK {
		t.Fatalf("expected 200 on /healthz, got %d", hz.Code)
	}
	if hz.Header().Get("X-Frame-Options") != "DENY" || hz.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing security headers on response: %+v", hz.Header())
	}

	// SDK check
	sdkRes := doJSON(t, th.handler, http.MethodGet, "/sdk.js", nil, nil)
	if sdkRes.Code != http.StatusOK || !bytes.Contains(sdkRes.Body.Bytes(), []byte("win.traction")) {
		t.Fatalf("expected embedded /sdk.js exposing traction global, got %d", sdkRes.Code)
	}

	res := doJSON(t, th.handler, http.MethodPost, "/api/auth/signup", map[string]any{
		"email":    "selfhost@acme.io",
		"password": "password123",
		"name":     "Ops",
	}, nil)
	var body struct {
		Organizations  []store.Organization `json:"organizations"`
		DefaultProject store.Project        `json:"default_project"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &body)
	_ = th.bundle.Meta.UpdateOrganizationBilling(context.Background(), body.Organizations[0].ID, store.PlanFree, "", "", "active", 1, 1)

	// Even with limit=1, SELF_HOSTED=true accepts 5 events without 429.
	r := doJSON(t, th.handler, http.MethodPost, "/ingest/batch", map[string]any{
		"api_key": body.DefaultProject.PublicWriteKey,
		"events": []map[string]any{
			{"event": "e1"}, {"event": "e2"}, {"event": "e3"}, {"event": "e4"}, {"event": "e5"},
		},
	}, nil)
	if r.Code != http.StatusAccepted {
		t.Fatalf("expected 202 in self-hosted mode, got %d: %s", r.Code, r.Body.String())
	}

	// Server-side ingestion using secret_api_key via X-Traction-Key / Authorization Bearer must also work.
	req := httptest.NewRequest(http.MethodPost, "/ingest/batch", bytes.NewBufferString(`{"events":[{"event":"server_event","distinct_id":"srv_1"}]}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+body.DefaultProject.SecretAPIKey)
	rec := httptest.NewRecorder()
	th.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 with secret_api_key Bearer auth, got %d: %s", rec.Code, rec.Body.String())
	}
}

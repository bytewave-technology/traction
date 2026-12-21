package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/traction-analytics/traction/internal/store"
)

type stubProxyDNS struct {
	cnames map[string]string
}

func (s stubProxyDNS) LookupCNAME(_ context.Context, host string) (string, error) {
	if v, ok := s.cnames[host]; ok {
		return v, nil
	}
	return "", errors.New("not found")
}

func (s stubProxyDNS) LookupHost(_ context.Context, _ string) ([]string, error) {
	return nil, errors.New("not found")
}

func TestManagedReverseProxyLifecycleAndHostIsolation(t *testing.T) {
	th := newTestHarness(t, false)
	th.srv.ProxyManager().SetResolver(stubProxyDNS{
		cnames: map[string]string{
			"e.customer.io": "dal.tryhangar.run.",
		},
	})

	// Signup user -> Free plan allows 1 managed proxy
	res := doJSON(t, th.handler, http.MethodPost, "/api/auth/signup", map[string]any{
		"email":    "ops@customer.io",
		"password": "password123",
		"name":     "Ops",
	}, nil)
	if res.Code != http.StatusCreated {
		t.Fatalf("signup failed: %s", res.Body.String())
	}
	cookies := res.Result().Cookies()
	var body struct {
		Organizations  []store.Organization `json:"organizations"`
		DefaultProject store.Project        `json:"default_project"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &body)
	org := body.Organizations[0]
	proj := body.DefaultProject

	// Create 1st managed proxy -> 201
	c1 := doJSON(t, th.handler, http.MethodPost, "/api/orgs/"+org.ID+"/proxies", map[string]any{
		"domain": "e.customer.io",
	}, cookies)
	if c1.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating proxy, got %d: %s", c1.Code, c1.Body.String())
	}
	var created struct {
		Proxy store.ManagedProxy `json:"proxy"`
	}
	_ = json.Unmarshal(c1.Body.Bytes(), &created)

	// Update target to match stubbed CNAME and verify
	_ = th.bundle.Meta.DeleteManagedProxy(context.Background(), org.ID, created.Proxy.ID)
	created.Proxy.TargetCNAME = "dal.tryhangar.run"
	_ = th.bundle.Meta.CreateManagedProxy(context.Background(), &created.Proxy)

	// 2nd proxy on Free plan in cloud mode must hit quota (403)
	c2 := doJSON(t, th.handler, http.MethodPost, "/api/orgs/"+org.ID+"/proxies", map[string]any{
		"domain": "t2.customer.io",
	}, cookies)
	if c2.Code != http.StatusForbidden {
		t.Fatalf("expected 403 exceeding free plan proxy limit, got %d: %s", c2.Code, c2.Body.String())
	}

	// Verify DNS -> status becomes active
	vRes := doJSON(t, th.handler, http.MethodPost, "/api/orgs/"+org.ID+"/proxies/"+created.Proxy.ID+"/verify", nil, cookies)
	if vRes.Code != http.StatusOK {
		t.Fatalf("verify failed (%d): %s", vRes.Code, vRes.Body.String())
	}
	var verified struct {
		Proxy store.ManagedProxy `json:"proxy"`
	}
	_ = json.Unmarshal(vRes.Body.Bytes(), &verified)
	if verified.Proxy.Status != store.ProxyStatusActive {
		t.Fatalf("expected proxy status active, got %q", verified.Proxy.Status)
	}

	// Proxy host serves /t.js and /e with X-Traction-Proxy header
	sdkReq := httptest.NewRequest(http.MethodGet, "https://e.customer.io/t.js", nil)
	sdkReq.Host = "e.customer.io"
	sdkRec := httptest.NewRecorder()
	th.handler.ServeHTTP(sdkRec, sdkReq)
	if sdkRec.Code != http.StatusOK || sdkRec.Header().Get("X-Traction-Proxy") != created.Proxy.ID {
		t.Fatalf("expected 200 and X-Traction-Proxy header on /t.js, got %d (%s)", sdkRec.Code, sdkRec.Header().Get("X-Traction-Proxy"))
	}

	ingestReq := httptest.NewRequest(http.MethodPost, "https://e.customer.io/e", bytes.NewBufferString(`{"api_key":"`+proj.PublicWriteKey+`","events":[{"event":"proxied_click","distinct_id":"u1"}]}`))
	ingestReq.Host = "e.customer.io"
	ingestReq.Header.Set("Content-Type", "application/json")
	ingestRec := httptest.NewRecorder()
	th.handler.ServeHTTP(ingestRec, ingestReq)
	if ingestRec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 on proxy /e endpoint, got %d: %s", ingestRec.Code, ingestRec.Body.String())
	}

	// Proxy host MUST block dashboard & admin API routes (404)
	apiReq := httptest.NewRequest(http.MethodGet, "https://e.customer.io/api/auth/me", nil)
	apiReq.Host = "e.customer.io"
	for _, c := range cookies {
		apiReq.AddCookie(c)
	}
	apiRec := httptest.NewRecorder()
	th.handler.ServeHTTP(apiRec, apiReq)
	if apiRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 blocking /api/* on proxy host, got %d", apiRec.Code)
	}
}

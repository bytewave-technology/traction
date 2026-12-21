package server

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCompress(t *testing.T) {
	body := strings.Repeat("traction ", 500)
	calls := 0
	h := compress(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/assets/app.js":
			calls++
			w.Header().Set("Content-Type", "text/javascript")
			w.Header().Set("Cache-Control", "immutable")
		case "/assets/missing.js":
			http.NotFound(w, r)
			return
		case "/logo.png":
			w.Header().Set("Content-Type", "image/png")
		case "/api/none":
			w.WriteHeader(http.StatusNoContent)
			return
		default:
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
		}
		_, _ = io.WriteString(w, body)
	}))
	get := func(path, accept string) *http.Response {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("Accept-Encoding", accept)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Result()
	}

	for _, path := range []string{"/api/x", "/assets/app.js", "/assets/app.js"} {
		resp := get(path, "gzip, br")
		if resp.Header.Get("Content-Encoding") != "gzip" {
			t.Fatalf("%s is not compressed", path)
		}
		zr, err := gzip.NewReader(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := io.ReadAll(zr); string(got) != body {
			t.Fatalf("%s: body changed", path)
		}
	}
	if calls != 1 {
		t.Errorf("asset read %d times, want 1", calls)
	}
	if got := get("/assets/app.js", "gzip").Header.Get("Cache-Control"); got != "immutable" {
		t.Errorf("kept asset lost its headers: %q", got)
	}
	for _, path := range []string{"/logo.png", "/assets/missing.js", "/api/none", "/ingest/flags/stream"} {
		if enc := get(path, "gzip").Header.Get("Content-Encoding"); enc != "" {
			t.Errorf("%s compressed", path)
		}
	}
	if enc := get("/api/x", "").Header.Get("Content-Encoding"); enc != "" {
		t.Error("compressed for a client that cannot read it")
	}
}

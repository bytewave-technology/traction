package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"sync"
)

// compress gzips what browsers download: the dashboard, the SDK scripts and API
// answers. The flag stream and ingestion are left alone.
//
// Scripts and assets never change while the server runs, so each is compressed
// once, as small as it gets, and kept.
func compress(next http.Handler) http.Handler {
	var kept sync.Map // path -> keptAsset
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodPost ||
			strings.HasPrefix(r.URL.Path, "/ingest/") ||
			!strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method == http.MethodGet && isFixedAsset(r.URL.Path) {
			serveKept(&kept, w, r, next)
			return
		}
		gw := &gzipWriter{ResponseWriter: w}
		defer gw.close()
		next.ServeHTTP(gw, r)
	})
}

func isFixedAsset(p string) bool {
	return strings.HasPrefix(p, "/assets/") || p == "/sdk.js" || p == "/t.js" || p == "/rrweb.js" || p == "/r.js"
}

type keptAsset struct {
	header http.Header
	body   []byte
}

func serveKept(kept *sync.Map, w http.ResponseWriter, r *http.Request, next http.Handler) {
	key := r.URL.Path
	v, ok := kept.Load(key)
	if !ok {
		full := r.Clone(r.Context())
		for _, h := range []string{"Range", "If-Modified-Since", "If-None-Match"} {
			full.Header.Del(h)
		}
		rec := &recorder{header: http.Header{}, status: http.StatusOK}
		next.ServeHTTP(rec, full)
		if rec.status != http.StatusOK || !compressible(rec.header.Get("Content-Type")) {
			next.ServeHTTP(w, r)
			return
		}
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		_, _ = zw.Write(rec.body.Bytes())
		_ = zw.Close()
		rec.header.Del("Content-Length")
		rec.header.Del("Accept-Ranges")
		v, _ = kept.LoadOrStore(key, keptAsset{header: rec.header, body: buf.Bytes()})
	}
	a := v.(keptAsset)
	for k, vals := range a.header {
		w.Header()[k] = vals
	}
	w.Header().Add("Vary", "Accept-Encoding")
	if tag := a.header.Get("ETag"); tag != "" && r.Header.Get("If-None-Match") == tag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Encoding", "gzip")
	_, _ = w.Write(a.body)
}

type recorder struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (r *recorder) Header() http.Header         { return r.header }
func (r *recorder) WriteHeader(status int)      { r.status = status }
func (r *recorder) Write(b []byte) (int, error) { return r.body.Write(b) }

func compressible(contentType string) bool {
	ct, _, _ := strings.Cut(contentType, ";")
	switch ct {
	case "application/json", "application/javascript", "text/javascript", "text/css", "text/html", "image/svg+xml":
		return true
	}
	return false
}

var gzipPool = sync.Pool{New: func() any {
	zw, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
	return zw
}}

// gzipWriter compresses a response once its headers show it is worth it.
type gzipWriter struct {
	http.ResponseWriter
	zw    *gzip.Writer
	wrote bool
}

func (g *gzipWriter) WriteHeader(status int) {
	if !g.wrote {
		g.wrote = true
		h := g.Header()
		if status >= 200 && status != http.StatusNoContent && status != http.StatusNotModified && status != http.StatusPartialContent &&
			h.Get("Content-Encoding") == "" && compressible(h.Get("Content-Type")) {
			h.Del("Content-Length")
			h.Set("Content-Encoding", "gzip")
			h.Add("Vary", "Accept-Encoding")
			g.zw = gzipPool.Get().(*gzip.Writer)
			g.zw.Reset(g.ResponseWriter)
		}
	}
	g.ResponseWriter.WriteHeader(status)
}

func (g *gzipWriter) Write(b []byte) (int, error) {
	if !g.wrote {
		g.WriteHeader(http.StatusOK)
	}
	if g.zw != nil {
		return g.zw.Write(b)
	}
	return g.ResponseWriter.Write(b)
}

func (g *gzipWriter) Unwrap() http.ResponseWriter { return g.ResponseWriter }

func (g *gzipWriter) close() {
	if g.zw != nil {
		_ = g.zw.Close()
		gzipPool.Put(g.zw)
		g.zw = nil
	}
}

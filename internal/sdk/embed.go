package sdk

import (
	"crypto/sha256"
	_ "embed"
	"fmt"
	"net/http"
)

//go:embed sdk.js
var Script []byte

//go:embed rrweb.min.js
var RRWebScript []byte

var scriptTag = fmt.Sprintf(`W/"%x"`, sha256.Sum256(Script))[:20] + `"`

// ServeHTTP hands out the browser SDK. Browsers ask again after five minutes,
// so upgrading the server upgrades the sites that use it, and get the script
// once more only if it changed.
func ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300, stale-while-revalidate=86400")
	w.Header().Set("ETag", scriptTag)
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if r.Header.Get("If-None-Match") == scriptTag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(Script)
}

func ServeRRWeb(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=604800, immutable")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(RRWebScript)
}

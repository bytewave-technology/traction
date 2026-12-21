package ingest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/auth"
)

type flagsRequest struct {
	APIKey         string                    `json:"api_key"`
	PublicWriteKey string                    `json:"public_write_key"`
	DistinctID     string                    `json:"distinct_id"`
	Properties     map[string]any            `json:"properties"`
	Groups         map[string]map[string]any `json:"groups"`
}

func (h *Handler) HandleFlags(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		writePermissiveCORS(w, r, "")
		w.WriteHeader(http.StatusNoContent)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, MaxFlagsBodyBytes)
	var req flagsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON payload"})
		return
	}

	key := req.PublicWriteKey
	if key == "" {
		key = req.APIKey
	}
	pubKey := extractPublicKey(r, key)
	if pubKey == "" {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "missing public_write_key"})
		return
	}

	akc, err := h.resolveKey(r, key)
	if err != nil {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid public_write_key"})
		return
	}
	proj := akc.Project

	if !checkAndWriteCORS(w, r, proj.AllowedDomains) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "origin not in project allowed_domains"})
		return
	}

	distinctID := strings.TrimSpace(req.DistinctID)
	if distinctID == "" {
		distinctID = CookielessDistinctID(proj.ID, auth.ClientIP(r), r.UserAgent(), time.Now().UTC())
	}

	boolFlags := map[string]bool{}
	flagDetails := map[string]any{}
	for k, rv := range h.evaluateFlags(r, akc, distinctID, req.Properties, req.Groups) {
		boolFlags[k] = rv.Enabled
		flagDetails[k] = map[string]any{
			"enabled": rv.Enabled,
			"variant": rv.Variant,
			"value":   rv.Value,
			"payload": rv.Payload,
			"version": rv.Version,
			"type":    rv.FlagType,
			"reason":  rv.Reason,
		}
	}

	ps := h.getSettings(r, proj.ID)
	var sdkConfig map[string]any
	if ps != nil {
		sdkConfig = map[string]any{
			"persistence_mode":    ps.PersistenceMode,
			"autocapture":         ps.Autocapture,
			"replay_sample_rate":  ps.ReplaySampleRate,
			"replay_errors_only":  ps.ReplayErrorsOnly,
			"mask_text_selectors": ps.MaskTextSelectors,
			"block_selectors":     ps.BlockSelectors,
			"capture_console":     ps.CaptureConsole,
			"capture_network":     ps.CaptureNetwork,
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"flags":          boolFlags,
		"flag_details":   flagDetails,
		"replay_enabled": proj.ReplayEnabled,
		"sdk_config":     sdkConfig,
	})
}

// HandleFlagDefinitions serves full raw flag/segment/cohort definitions for server-side Local Evaluation.
// Strictly requires a secret API key (sk_*) so private targeting rules never leak to browsers.
func (h *Handler) HandleFlagDefinitions(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		writePermissiveCORS(w, r, "")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writePermissiveCORS(w, r, "")
	akc, err := h.resolveKey(r, "")
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid API key"})
		return
	}
	if !akc.IsSecret {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "secret API key (sk_...) required for local evaluation definitions"})
		return
	}
	if h.flagStore == nil || akc.Environment == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "flag store unavailable"})
		return
	}

	bundle, err := h.evaluator.LoadEnvBundle(r.Context(), akc.Environment.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed loading flag definitions"})
		return
	}
	etag := fmt.Sprintf(`"v%d"`, bundle.Version)
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "no-cache")
	if inm := strings.TrimSpace(r.Header.Get("If-None-Match")); inm == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	writeJSON(w, http.StatusOK, bundle)
}

// HandleFlagStream pushes real-time SSE flag update notifications to connected PaaS services (< 100ms).
func (h *Handler) HandleFlagStream(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		writePermissiveCORS(w, r, "")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	akc, err := h.resolveKey(r, "")
	if err != nil || akc.Environment == nil {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid API key"})
		return
	}
	if h.hub == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "streaming hub unavailable"})
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "streaming unsupported"})
		return
	}

	// Disable per-request HTTP write timeout so the SSE connection stays open cleanly.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})

	writePermissiveCORS(w, r, "")
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch, cancel := h.hub.Subscribe(akc.Environment.ID)
	defer cancel()

	// Send initial handshake with current version.
	initData, _ := json.Marshal(map[string]any{
		"environment_id":  akc.Environment.ID,
		"environment_key": akc.Environment.Key,
		"version":         h.hub.CurrentVersion(),
	})
	_, _ = fmt.Fprintf(w, "event: connected\ndata: %s\n\n", initData)
	flusher.Flush()

	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case ev, open := <-ch:
			if !open {
				return
			}
			b, _ := json.Marshal(ev)
			_, _ = fmt.Fprintf(w, "id: %d\nevent: flag_update\ndata: %s\n\n", ev.Version, b)
			flusher.Flush()
		case <-heartbeat.C:
			_, _ = fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

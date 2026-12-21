package ingest

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/auth"
	"github.com/traction-analytics/traction/internal/flags"
	"github.com/traction-analytics/traction/internal/metering"
	"github.com/traction-analytics/traction/internal/store"
)

const (
	MaxBatchBodyBytes  = 2 << 20 // 2 MB
	MaxReplayBodyBytes = 5 << 20 // 5 MB
	MaxFlagsBodyBytes  = 64 << 10
)

type Handler struct {
	meta      store.MetadataStore
	replays   store.ReplayStore
	flusher   *BatchFlusher
	evaluator *flags.Evaluator
	meter     *metering.Meter
	v2        *v2Deps
}

func NewHandler(meta store.MetadataStore, replays store.ReplayStore, flusher *BatchFlusher, evaluator *flags.Evaluator, meter *metering.Meter) *Handler {
	return &Handler{
		meta:      meta,
		replays:   replays,
		flusher:   flusher,
		evaluator: evaluator,
		meter:     meter,
	}
}

type rawBatchPayload struct {
	APIKey string            `json:"api_key"`
	Events []rawEventPayload `json:"events"`
}

type rawEventPayload struct {
	EventName   string         `json:"event"`
	EventName2  string         `json:"event_name"`
	DistinctID  string         `json:"distinct_id"`
	SessionID   string         `json:"session_id"`
	URL         string         `json:"url"`
	Pathname    string         `json:"pathname"`
	Referrer    string         `json:"referrer"`
	UTMSource   string         `json:"utm_source"`
	UTMMedium   string         `json:"utm_medium"`
	UTMCampaign string         `json:"utm_campaign"`
	Properties  map[string]any `json:"properties"`
	Timestamp   string         `json:"timestamp"`
}

func (h *Handler) HandleBatch(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		writePermissiveCORS(w, r, "")
		w.WriteHeader(http.StatusNoContent)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, MaxBatchBodyBytes)
	bodyReader, closer, err := maybeGunzip(r)
	if err != nil {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid gzip payload"})
		return
	}
	defer closer()

	var payload rawBatchPayload
	if err := json.NewDecoder(bodyReader).Decode(&payload); err != nil {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON batch payload"})
		return
	}

	pubKey := extractPublicKey(r, payload.APIKey)
	if pubKey == "" {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "missing public_write_key"})
		return
	}

	akc, err := h.resolveKey(r, payload.APIKey)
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

	// Respect ignored IPs & bot filter from project settings.
	ip := auth.ClientIP(r)
	ua := r.UserAgent()
	if ps := h.getSettings(r, proj.ID); ps != nil {
		if isIgnoredIP(ip, ps.IgnoredIPs) {
			writeJSON(w, http.StatusAccepted, map[string]any{"status": "ignored_ip", "accepted": 0})
			return
		}
	}
	if isLikelyBot(ua) {
		writeJSON(w, http.StatusAccepted, map[string]any{"status": "ignored_bot", "accepted": 0})
		return
	}

	if len(payload.Events) == 0 {
		writeJSON(w, http.StatusAccepted, map[string]any{"accepted": 0})
		return
	}
	if len(payload.Events) > 1000 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "maximum 1000 events per batch"})
		return
	}

	org, err := h.meta.GetOrganization(r.Context(), proj.OrganizationID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "organization lookup failed"})
		return
	}

	allowed, cur, limit, err := h.meter.CheckAndRecordEvents(r.Context(), org, int64(len(payload.Events)))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "usage metering failed"})
		return
	}
	if !allowed {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error":   "monthly event quota exceeded",
			"current": cur,
			"limit":   limit,
			"plan":    org.PlanTier,
		})
		return
	}

	now := time.Now().UTC()
	uaInfo := ParseUserAgent(ua)
	country := extractCountry(r)
	cookielessID := CookielessDistinctID(proj.ID, ip, ua, now)

	batch := make([]store.Event, 0, len(payload.Events))
	for _, raw := range payload.Events {
		name := strings.TrimSpace(raw.EventName)
		if name == "" {
			name = strings.TrimSpace(raw.EventName2)
		}
		if name == "" {
			continue
		}
		if len(name) > 128 {
			name = name[:128]
		}

		distinctID := strings.TrimSpace(raw.DistinctID)
		if distinctID == "" {
			distinctID = cookielessID
		}

		ts := now
		if raw.Timestamp != "" {
			if parsed, err := time.Parse(time.RFC3339Nano, raw.Timestamp); err == nil {
				// Clamp absurd timestamps to +/- 24h to prevent skewing charts
				if parsed.After(now.Add(-30*24*time.Hour)) && parsed.Before(now.Add(24*time.Hour)) {
					ts = parsed.UTC()
				}
			}
		}

		pathname := raw.Pathname
		utmSrc, utmMed, utmCamp := raw.UTMSource, raw.UTMMedium, raw.UTMCampaign
		if raw.URL != "" {
			if u, err := url.Parse(raw.URL); err == nil {
				if pathname == "" {
					pathname = u.Path
				}
				q := u.Query()
				if utmSrc == "" {
					utmSrc = q.Get("utm_source")
				}
				if utmMed == "" {
					utmMed = q.Get("utm_medium")
				}
				if utmCamp == "" {
					utmCamp = q.Get("utm_campaign")
				}
			}
		}
		if pathname == "" {
			pathname = "/"
		}

		referrer := normalizeReferrer(raw.Referrer, raw.URL)

		propsJSON := "{}"
		if len(raw.Properties) > 0 {
			if b, err := json.Marshal(raw.Properties); err == nil {
				propsJSON = string(b)
			}
		}

		batch = append(batch, store.Event{
			ID:             auth.NewID("ev"),
			ProjectID:      proj.ID,
			EventName:      name,
			DistinctID:     distinctID,
			SessionID:      strings.TrimSpace(raw.SessionID),
			URL:            truncate(raw.URL, 1024),
			Pathname:       truncate(pathname, 512),
			Referrer:       truncate(referrer, 256),
			UTMSource:      truncate(utmSrc, 128),
			UTMMedium:      truncate(utmMed, 128),
			UTMCampaign:    truncate(utmCamp, 128),
			DeviceType:     uaInfo.DeviceType,
			Browser:        uaInfo.Browser,
			OS:             uaInfo.OS,
			Country:        country,
			PropertiesJSON: propsJSON,
			Timestamp:      ts,
		})
	}

	h.syncIdentityEvents(r, proj.ID, batch)
	accepted := h.flusher.Enqueue(batch)
	writeJSON(w, http.StatusAccepted, map[string]any{
		"status":   "queued",
		"accepted": accepted,
	})
}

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

	// Merge legacy v1 boolean map with rich v2 evaluation details (zero raw rules leaked to browser!).
	boolFlags, err := h.evaluator.EvaluateAll(r.Context(), proj.ID, distinctID, req.Properties)
	if err != nil {
		boolFlags = map[string]bool{}
	}
	flagDetails := map[string]any{}
	if h.v2 != nil && h.v2.flagsV2 != nil && akc.Environment != nil {
		if bundle, bErr := h.evaluator.LoadEnvBundle(r.Context(), h.v2.flagsV2, akc.Environment.ID); bErr == nil {
			props := map[string]any{}
			if h.v2.identity != nil {
				if p, pErr := h.v2.identity.GetPersonByDistinctID(r.Context(), proj.ID, distinctID); pErr == nil {
					for k, v := range p.Properties {
						props[k] = v
					}
				}
			}
			for k, v := range req.Properties {
				props[k] = v
			}
			cohortIDs := map[string]bool{}
			if h.v2.identity != nil {
				for cid, coh := range bundle.Cohorts {
					if members, cErr := h.v2.identity.EvaluateCohortMembers(r.Context(), proj.ID, coh.Definition); cErr == nil && members[distinctID] {
						cohortIDs[cid] = true
					}
				}
			}
			resV2 := flags.EvaluateAllV2(bundle, flags.EvalContext{
				DistinctID: distinctID,
				Properties: props,
				Groups:     req.Groups,
				CohortIDs:  cohortIDs,
			}, false)
			for k, rv := range resV2 {
				boolFlags[k] = rv.Enabled
				flagDetails[k] = map[string]any{
					"enabled": rv.Enabled,
					"variant": rv.Variant,
					"value":   rv.Value,
					"payload": rv.Payload,
					"version": rv.Version,
					"type":    rv.FlagType,
				}
			}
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

type replayPayload struct {
	APIKey     string            `json:"api_key"`
	SessionID  string            `json:"session_id"`
	DistinctID string            `json:"distinct_id"`
	HasErrors  bool              `json:"has_errors"`
	Events     []json.RawMessage `json:"events"`
}

func (h *Handler) HandleReplay(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		writePermissiveCORS(w, r, "")
		w.WriteHeader(http.StatusNoContent)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, MaxReplayBodyBytes)
	bodyReader, closer, err := maybeGunzip(r)
	if err != nil {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid gzip replay payload"})
		return
	}
	defer closer()

	var payload replayPayload
	if err := json.NewDecoder(bodyReader).Decode(&payload); err != nil {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid replay JSON payload"})
		return
	}

	pubKey := extractPublicKey(r, payload.APIKey)
	if pubKey == "" {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "missing public_write_key"})
		return
	}

	akc, err := h.resolveKey(r, payload.APIKey)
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

	// Respect ignored IPs & bot filter from project settings.
	ip := auth.ClientIP(r)
	ua := r.UserAgent()
	if ps := h.getSettings(r, proj.ID); ps != nil {
		if isIgnoredIP(ip, ps.IgnoredIPs) {
			writeJSON(w, http.StatusAccepted, map[string]any{"status": "ignored_ip", "accepted": 0})
			return
		}
	}
	if isLikelyBot(ua) {
		writeJSON(w, http.StatusAccepted, map[string]any{"status": "ignored_bot", "accepted": 0})
		return
	}

	if !proj.ReplayEnabled {
		writeJSON(w, http.StatusAccepted, map[string]any{"status": "disabled"})
		return
	}
	if len(payload.Events) == 0 || strings.TrimSpace(payload.SessionID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "session_id and events are required"})
		return
	}

	org, err := h.meta.GetOrganization(r.Context(), proj.OrganizationID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "organization lookup failed"})
		return
	}

	distinctID := strings.TrimSpace(payload.DistinctID)
	if distinctID == "" {
		distinctID = CookielessDistinctID(proj.ID, auth.ClientIP(r), r.UserAgent(), time.Now().UTC())
	}

	startedAt, endedAt := extractReplayBounds(payload.Events)

	// Check if session already exists before counting toward monthly replay quota
	// (we check quota proactively; if new session exceeds quota, return 429).
	usage, err := h.meter.GetUsage(r.Context(), org.ID, "")
	if err == nil {
		// Append first, then meter if new — or pre-check for new sessions:
		// We check quota via meter after knowing whether this is a new session or pre-check.
		_ = usage
	}

	rep, isNew, err := h.replays.AppendReplayEvents(r.Context(), proj.ID, payload.SessionID, distinctID, payload.Events, payload.HasErrors, startedAt, endedAt)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed to store replay chunk"})
		return
	}

	allowed, cur, limit, err := h.meter.CheckAndRecordReplay(r.Context(), org, isNew)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "replay metering failed"})
		return
	}
	if !allowed {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error":   "monthly session replay quota exceeded",
			"current": cur,
			"limit":   limit,
			"plan":    org.PlanTier,
		})
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"status":    "stored",
		"replay_id": rep.ID,
		"events":    rep.EventsCount,
	})
}

func extractReplayBounds(events []json.RawMessage) (time.Time, time.Time) {
	now := time.Now().UTC()
	var minMs, maxMs int64
	for _, raw := range events {
		var envelope struct {
			Timestamp int64 `json:"timestamp"`
		}
		if err := json.Unmarshal(raw, &envelope); err == nil && envelope.Timestamp > 0 {
			if minMs == 0 || envelope.Timestamp < minMs {
				minMs = envelope.Timestamp
			}
			if envelope.Timestamp > maxMs {
				maxMs = envelope.Timestamp
			}
		}
	}
	if minMs == 0 {
		return now, now
	}
	return time.UnixMilli(minMs).UTC(), time.UnixMilli(maxMs).UTC()
}

func extractPublicKey(r *http.Request, bodyKey string) string {
	if k := strings.TrimSpace(r.Header.Get("X-Traction-Key")); k != "" {
		return k
	}
	if authz := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(authz, "Bearer ") {
		if k := strings.TrimSpace(strings.TrimPrefix(authz, "Bearer ")); k != "" {
			return k
		}
	}
	if k := strings.TrimSpace(r.URL.Query().Get("key")); k != "" {
		return k
	}
	return strings.TrimSpace(bodyKey)
}

func maybeGunzip(r *http.Request) (io.Reader, func(), error) {
	if strings.EqualFold(r.Header.Get("Content-Encoding"), "gzip") {
		gz, err := gzip.NewReader(r.Body)
		if err != nil {
			return nil, func() {}, err
		}
		return gz, func() { _ = gz.Close() }, nil
	}
	return r.Body, func() {}, nil
}

func writePermissiveCORS(w http.ResponseWriter, r *http.Request, allowedOrigin string) {
	origin := r.Header.Get("Origin")
	if allowedOrigin != "" {
		w.Header().Set("Access-Control-Allow-Origin", allowedOrigin)
	} else if origin != "" {
		w.Header().Set("Access-Control-Allow-Origin", origin)
	} else {
		w.Header().Set("Access-Control-Allow-Origin", "*")
	}
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Traction-Key, Content-Encoding")
	w.Header().Set("Access-Control-Max-Age", "86400")
	w.Header().Set("Vary", "Origin")
}

func checkAndWriteCORS(w http.ResponseWriter, r *http.Request, allowedDomains string) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	allowedDomains = strings.TrimSpace(allowedDomains)
	if allowedDomains == "" || origin == "" {
		writePermissiveCORS(w, r, "")
		return true
	}

	originURL, err := url.Parse(origin)
	if err != nil {
		return false
	}
	originHost := strings.ToLower(originURL.Hostname())

	for _, raw := range strings.Split(allowedDomains, ",") {
		d := strings.ToLower(strings.TrimSpace(raw))
		if d == "" {
			continue
		}
		if d == "*" {
			writePermissiveCORS(w, r, origin)
			return true
		}
		// Strip scheme if user entered https://example.com
		if strings.Contains(d, "://") {
			if parsed, err := url.Parse(d); err == nil {
				d = strings.ToLower(parsed.Hostname())
			}
		}
		if originHost == d || strings.HasSuffix(originHost, "."+d) {
			writePermissiveCORS(w, r, origin)
			return true
		}
	}
	return false
}

func extractCountry(r *http.Request) string {
	for _, h := range []string{"CF-IPCountry", "X-Vercel-IP-Country", "X-Country-Code", "X-Country"} {
		if v := strings.TrimSpace(r.Header.Get(h)); v != "" && !strings.EqualFold(v, "XX") {
			return strings.ToUpper(v)
		}
	}
	return "Unknown"
}

func normalizeReferrer(ref, pageURL string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	refU, err := url.Parse(ref)
	if err != nil || refU.Host == "" {
		return ref
	}
	if pageURL != "" {
		if pageU, err := url.Parse(pageURL); err == nil && strings.EqualFold(refU.Host, pageU.Host) {
			return ""
		}
	}
	return strings.TrimPrefix(strings.ToLower(refU.Host), "www.")
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

var _ = errors.Is

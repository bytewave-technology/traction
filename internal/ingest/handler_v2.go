package ingest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/traction-analytics/traction/internal/auth"
	"github.com/traction-analytics/traction/internal/flags"
	"github.com/traction-analytics/traction/internal/store"
	"github.com/traction-analytics/traction/internal/webhooks"
)

type v2Deps struct {
	identity    store.IdentityStore
	flagsV2     store.FlagsV2Store
	obs         store.ObservabilityStore
	hub         *flags.StreamHub
	webhooks    *webhooks.Dispatcher
	keyCacheMu  sync.RWMutex
	keyCache    map[string]*store.APIKeyContext
	settingsMu  sync.RWMutex
	settingsMap map[string]*store.ProjectSettings
}

func (h *Handler) AttachV2(bundle *store.Bundle, hub *flags.StreamHub, wh *webhooks.Dispatcher) {
	if bundle == nil {
		return
	}
	h.v2 = &v2Deps{
		identity:    bundle.Identity,
		flagsV2:     bundle.FlagsV2,
		obs:         bundle.Observability,
		hub:         hub,
		webhooks:    wh,
		keyCache:    map[string]*store.APIKeyContext{},
		settingsMap: map[string]*store.ProjectSettings{},
	}
}

func (h *Handler) ClearKeyCache() {
	if h.v2 == nil {
		return
	}
	h.v2.keyCacheMu.Lock()
	h.v2.keyCache = map[string]*store.APIKeyContext{}
	h.v2.keyCacheMu.Unlock()
}

func (h *Handler) InvalidateProjectSettings(projectID string) {
	if h.v2 == nil {
		return
	}
	h.v2.settingsMu.Lock()
	delete(h.v2.settingsMap, projectID)
	h.v2.settingsMu.Unlock()
}

func (h *Handler) resolveKey(r *http.Request, bodyKey string) (*store.APIKeyContext, error) {
	key := extractPublicKey(r, bodyKey)
	if key == "" {
		return nil, store.ErrNotFound
	}
	if h.v2 != nil && h.v2.flagsV2 != nil {
		h.v2.keyCacheMu.RLock()
		cached, ok := h.v2.keyCache[key]
		h.v2.keyCacheMu.RUnlock()
		if ok {
			return cached, nil
		}
		akc, err := h.v2.flagsV2.ResolveAPIKey(r.Context(), key)
		if err != nil {
			return nil, err
		}
		h.v2.keyCacheMu.Lock()
		h.v2.keyCache[key] = akc
		h.v2.keyCacheMu.Unlock()
		return akc, nil
	}
	proj, err := h.evaluator.GetProjectByPublicKey(r.Context(), key)
	if err != nil {
		return nil, err
	}
	return &store.APIKeyContext{Project: proj, IsSecret: key == proj.SecretAPIKey, Key: key}, nil
}

func (h *Handler) getSettings(r *http.Request, projectID string) *store.ProjectSettings {
	if h.v2 == nil || h.v2.identity == nil {
		return nil
	}
	h.v2.settingsMu.RLock()
	ps, ok := h.v2.settingsMap[projectID]
	h.v2.settingsMu.RUnlock()
	if ok {
		return ps
	}
	ps, err := h.v2.identity.GetProjectSettings(r.Context(), projectID)
	if err != nil {
		return nil
	}
	h.v2.settingsMu.Lock()
	h.v2.settingsMap[projectID] = ps
	h.v2.settingsMu.Unlock()
	return ps
}

func isIgnoredIP(ipStr, ignoredList string) bool {
	if strings.TrimSpace(ignoredList) == "" || strings.TrimSpace(ipStr) == "" {
		return false
	}
	parsedIP := net.ParseIP(strings.TrimSpace(ipStr))
	for _, entry := range strings.Split(ignoredList, ",") {
		e := strings.TrimSpace(entry)
		if e == "" {
			continue
		}
		if e == ipStr {
			return true
		}
		if parsedIP != nil && strings.Contains(e, "/") {
			if _, cidr, err := net.ParseCIDR(e); err == nil && cidr.Contains(parsedIP) {
				return true
			}
		}
	}
	return false
}

func isLikelyBot(ua string) bool {
	l := strings.ToLower(ua)
	for _, sig := range []string{"bot/", "spider", "crawl", "slurp", "lighthouse", "headlesschrome", "pingdom", "uptimerobot"} {
		if strings.Contains(l, sig) {
			return true
		}
	}
	return false
}

// syncIdentityEvents merges persons, handles $create_alias, and upserts $groupidentify traits.
func (h *Handler) syncIdentityEvents(r *http.Request, projectID string, events []store.Event) {
	if h.v2 == nil || h.v2.identity == nil {
		return
	}
	ctx := r.Context()
	for _, ev := range events {
		switch ev.EventName {
		case "$identify":
			var props map[string]any
			_ = json.Unmarshal([]byte(ev.PropertiesJSON), &props)
			if anonID, ok := props["$anon_distinct_id"].(string); ok && strings.TrimSpace(anonID) != "" {
				_, _ = h.v2.identity.AliasDistinctID(ctx, projectID, anonID, ev.DistinctID)
			}
			_, _ = h.v2.identity.UpsertPerson(ctx, projectID, ev.DistinctID, props, ev.Timestamp)
		case "$create_alias":
			var props map[string]any
			_ = json.Unmarshal([]byte(ev.PropertiesJSON), &props)
			if alias, ok := props["alias"].(string); ok && strings.TrimSpace(alias) != "" {
				_, _ = h.v2.identity.AliasDistinctID(ctx, projectID, ev.DistinctID, alias)
			}
		case "$groupidentify":
			var props map[string]any
			_ = json.Unmarshal([]byte(ev.PropertiesJSON), &props)
			gType := strings.ToLower(strings.TrimSpace(fmt.Sprint(props["$group_type"])))
			gKey := strings.TrimSpace(fmt.Sprint(props["$group_key"]))
			gSet, _ := props["$group_set"].(map[string]any)
			if gType != "" && gKey != "" && gType != "<nil>" && gKey != "<nil>" {
				_ = h.v2.identity.UpsertGroup(ctx, &store.Group{
					ProjectID:  projectID,
					GroupType:  gType,
					GroupKey:   gKey,
					Properties: gSet,
					UpdatedAt:  ev.Timestamp,
				})
			}
		}
	}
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
	if h.v2 == nil || h.v2.flagsV2 == nil || akc.Environment == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "flags v2 store unavailable"})
		return
	}

	bundle, err := h.evaluator.LoadEnvBundle(r.Context(), h.v2.flagsV2, akc.Environment.ID)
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
	if h.v2 == nil || h.v2.hub == nil {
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

	ch, cancel := h.v2.hub.Subscribe(akc.Environment.ID)
	defer cancel()

	// Send initial handshake with current version.
	initData, _ := json.Marshal(map[string]any{
		"environment_id":  akc.Environment.ID,
		"environment_key": akc.Environment.Key,
		"version":         h.v2.hub.CurrentVersion(),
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

// HandleErrorIngest accepts structured exceptions from browser JS and server SDKs.
func (h *Handler) HandleErrorIngest(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		writePermissiveCORS(w, r, "")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if h.v2 == nil || h.v2.obs == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "error tracking unavailable"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req struct {
		APIKey      string             `json:"api_key"`
		Type        string             `json:"type"`
		Message     string             `json:"message"`
		StackTrace  string             `json:"stack_trace"`
		Frames      []store.ErrorFrame `json:"frames"`
		DistinctID  string             `json:"distinct_id"`
		SessionID   string             `json:"session_id"`
		URL         string             `json:"url"`
		Release     string             `json:"release"`
		ActiveFlags map[string]any     `json:"active_flags"`
		Context     map[string]any     `json:"context"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON payload"})
		return
	}
	akc, err := h.resolveKey(r, req.APIKey)
	if err != nil {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid API key"})
		return
	}
	if !checkAndWriteCORS(w, r, akc.Project.AllowedDomains) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "origin not allowed"})
		return
	}
	if strings.TrimSpace(req.Message) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "error message is required"})
		return
	}
	errType := strings.TrimSpace(req.Type)
	if errType == "" {
		errType = "Error"
	}
	culprit := ""
	if len(req.Frames) > 0 {
		f := req.Frames[0]
		culprit = fmt.Sprintf("%s:%d", f.Filename, f.Line)
	}
	fpRaw := errType + "|" + truncate(strings.TrimSpace(req.Message), 160) + "|" + culprit
	sum := sha256.Sum256([]byte(fpRaw))
	fingerprint := hex.EncodeToString(sum[:12])

	uaInfo := ParseUserAgent(r.UserAgent())
	ev := &store.ErrorEvent{
		ID:          auth.NewID("eev"),
		ProjectID:   akc.Project.ID,
		Message:     truncate(req.Message, 1024),
		StackTrace:  truncate(req.StackTrace, 16384),
		Frames:      req.Frames,
		DistinctID:  req.DistinctID,
		SessionID:   req.SessionID,
		URL:         truncate(req.URL, 1024),
		Browser:     uaInfo.Browser,
		OS:          uaInfo.OS,
		Release:     req.Release,
		ActiveFlags: req.ActiveFlags,
		Context:     req.Context,
		Timestamp:   time.Now().UTC(),
	}
	issue, isNew, err := h.v2.obs.IngestErrorEvent(r.Context(), ev, errType, truncate(req.Message, 180), culprit, fingerprint)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed recording error"})
		return
	}
	if isNew && h.v2.webhooks != nil {
		h.v2.webhooks.Emit(akc.Project.ID, "error.created",
			fmt.Sprintf("New error `%s`: %s", errType, issue.Title),
			map[string]any{"issue_id": issue.ID, "type": errType, "title": issue.Title, "culprit": culprit, "release": req.Release, "active_flags": req.ActiveFlags},
		)
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "recorded", "issue_id": issue.ID, "is_new": isNew})
}

// HandleActiveSurveys returns active in-app surveys for a project public key.
func (h *Handler) HandleActiveSurveys(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		writePermissiveCORS(w, r, "")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	akc, err := h.resolveKey(r, "")
	if err != nil {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid API key"})
		return
	}
	if !checkAndWriteCORS(w, r, akc.Project.AllowedDomains) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "origin not allowed"})
		return
	}
	if h.v2 == nil || h.v2.obs == nil {
		writeJSON(w, http.StatusOK, map[string]any{"surveys": []any{}})
		return
	}
	surveys, err := h.v2.obs.ListActiveSurveys(r.Context(), akc.Project.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed loading surveys"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"surveys": surveys})
}

// HandleSurveyResponse records an end-user answer to an in-app survey.
func (h *Handler) HandleSurveyResponse(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		writePermissiveCORS(w, r, "")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	var req struct {
		APIKey      string         `json:"api_key"`
		SurveyID    string         `json:"survey_id"`
		DistinctID  string         `json:"distinct_id"`
		SessionID   string         `json:"session_id"`
		Answers     map[string]any `json:"answers"`
		ActiveFlags map[string]any `json:"active_flags"`
		URL         string         `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.SurveyID == "" {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "survey_id and answers required"})
		return
	}
	akc, err := h.resolveKey(r, req.APIKey)
	if err != nil {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid API key"})
		return
	}
	if !checkAndWriteCORS(w, r, akc.Project.AllowedDomains) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "origin not allowed"})
		return
	}
	resp := &store.SurveyResponse{
		ID:          auth.NewID("srsp"),
		SurveyID:    req.SurveyID,
		ProjectID:   akc.Project.ID,
		DistinctID:  req.DistinctID,
		SessionID:   req.SessionID,
		Answers:     req.Answers,
		ActiveFlags: req.ActiveFlags,
		URL:         truncate(req.URL, 1024),
		CreatedAt:   time.Now().UTC(),
	}
	if err := h.v2.obs.RecordSurveyResponse(r.Context(), resp); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "failed recording response"})
		return
	}
	if h.v2.webhooks != nil {
		h.v2.webhooks.Emit(akc.Project.ID, "survey.response",
			fmt.Sprintf("New survey response on `%s`", req.SurveyID),
			map[string]any{"survey_id": req.SurveyID, "answers": req.Answers, "distinct_id": req.DistinctID},
		)
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "recorded", "id": resp.ID})
}

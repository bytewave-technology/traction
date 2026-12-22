package ingest

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/traction-analytics/traction/internal/auth"
	"github.com/traction-analytics/traction/internal/flags"
	"github.com/traction-analytics/traction/internal/store"
)

// PostHog-compatible endpoints: a PostHog SDK (posthog-node, posthog-js,
// posthog-python...) pointed at Traction's host sends here unchanged.
//
//	POST /batch/, /capture/, /e/, /i/v0/e/   events
//	POST /decide/, /flags/                   feature flags

// postHogEvent is one event as PostHog SDKs send it.
type postHogEvent struct {
	Event      string         `json:"event"`
	DistinctID any            `json:"distinct_id"`
	Properties map[string]any `json:"properties"`
	Timestamp  string         `json:"timestamp"`
	APIKey     string         `json:"api_key"`
	Token      string         `json:"token"`
	UUID       string         `json:"uuid"`
}

// postHogReply answers 200 where Traction says 202: posthog-js takes anything
// else as a failure and sends the same events again, up to ten times.
type postHogReply struct{ http.ResponseWriter }

func (w postHogReply) WriteHeader(status int) {
	if status == http.StatusAccepted {
		status = http.StatusOK
	}
	w.ResponseWriter.WriteHeader(status)
}

// postHogBody reads a request body however the SDK packed it: plain JSON,
// gzip (Content-Encoding or ?compression=gzip-js), base64, or a form whose
// data field holds one of those.
func postHogBody(r *http.Request, limit int64) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > limit {
		return nil, fmt.Errorf("body over %d bytes", limit)
	}
	compression := r.URL.Query().Get("compression")
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
		form, err := url.ParseQuery(string(raw))
		if err != nil {
			return nil, err
		}
		if c := form.Get("compression"); c != "" {
			compression = c
		}
		raw = []byte(form.Get("data"))
		if compression == "" {
			compression = "base64"
		}
	}
	if strings.EqualFold(r.Header.Get("Content-Encoding"), "gzip") {
		compression = "gzip-js"
	}
	switch compression {
	case "gzip", "gzip-js":
		zr, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return nil, err
		}
		defer zr.Close()
		return io.ReadAll(io.LimitReader(zr, limit))
	case "base64":
		trimmed := strings.TrimSpace(string(raw))
		if dec, err := base64.StdEncoding.DecodeString(trimmed); err == nil {
			return dec, nil
		}
		return base64.RawURLEncoding.DecodeString(strings.TrimRight(trimmed, "="))
	}
	return raw, nil
}

// decodePostHogEvents takes {api_key, batch: [...]}, a single event, or an
// array of events, and gives the events with the project key they carry.
func decodePostHogEvents(body []byte) (string, []postHogEvent, error) {
	body = bytes.TrimSpace(body)
	var events []postHogEvent
	key := ""
	if len(body) > 0 && body[0] == '[' {
		if err := json.Unmarshal(body, &events); err != nil {
			return "", nil, err
		}
	} else {
		var wrapper struct {
			postHogEvent
			Batch []postHogEvent `json:"batch"`
		}
		if err := json.Unmarshal(body, &wrapper); err != nil {
			return "", nil, err
		}
		key = firstNonEmpty(wrapper.APIKey, wrapper.Token)
		if wrapper.Batch != nil {
			events = wrapper.Batch
		} else if wrapper.Event != "" {
			events = []postHogEvent{wrapper.postHogEvent}
		}
	}
	for _, ev := range events {
		if key != "" {
			break
		}
		key = firstNonEmpty(ev.APIKey, ev.Token, str(ev.Properties["token"]))
	}
	return key, events, nil
}

// postHogCookieless is the one ID posthog-js gives every visitor it may not
// store anything for (cookieless_mode). It names nobody: telling visitors
// apart is left to the server.
const postHogCookieless = "$posthog_cookieless"

// postHogDistinctID is who an ID names, or "" for a visitor without one.
func postHogDistinctID(id any) string {
	if s := strings.TrimSpace(str(id)); s != postHogCookieless {
		return s
	}
	return ""
}

// toRawEvent maps a PostHog event onto Traction's: the properties PostHog
// keeps on the event ($current_url, $session_id, utm_*...) fill the
// columns, and everything else stays a property.
func toRawEvent(ev postHogEvent) rawEventPayload {
	props := ev.Properties
	if props == nil {
		props = map[string]any{}
	}
	distinctID := firstNonEmpty(postHogDistinctID(ev.DistinctID), postHogDistinctID(props["distinct_id"]), postHogDistinctID(props["$distinct_id"]))
	// Kept, the shared ID would make everyone who signs in the same person.
	for _, k := range []string{"distinct_id", "$distinct_id", "$anon_distinct_id", "$device_id"} {
		if props[k] == postHogCookieless {
			delete(props, k)
		}
	}
	delete(props, "token")

	raw := rawEventPayload{
		UUID:        ev.UUID,
		EventName:   ev.Event,
		DistinctID:  distinctID,
		SessionID:   str(props["$session_id"]),
		URL:         str(props["$current_url"]),
		Pathname:    str(props["$pathname"]),
		Referrer:    str(props["$referrer"]),
		UTMSource:   str(props["utm_source"]),
		UTMMedium:   str(props["utm_medium"]),
		UTMCampaign: str(props["utm_campaign"]),
		Properties:  props,
		Timestamp:   normalizeTimestamp(ev.Timestamp),
		UserAgent:   str(props["$raw_user_agent"]),
	}
	// A server sending for someone else: the request's address is the
	// server's, so it says nothing about the person's country.
	lib := str(props["$lib"])
	if _, onBehalf := props["$ip"]; onBehalf || props["$geoip_disable"] == true || (lib != "" && lib != "web") {
		country := strings.ToUpper(str(props["$geoip_country_code"]))
		raw.Country = &country
	}
	// Traction finds no place by address, so it has no reason to keep one.
	delete(props, "$ip")
	return raw
}

func (h *Handler) HandlePostHogCapture(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		writePermissiveCORS(w, r, "")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	body, err := postHogBody(r, MaxBatchBodyBytes)
	if err != nil {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unreadable body: " + err.Error()})
		return
	}
	key, events, err := decodePostHogEvents(body)
	if err != nil {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON payload"})
		return
	}
	raws := make([]rawEventPayload, 0, len(events))
	for _, ev := range events {
		raws = append(raws, toRawEvent(ev))
	}
	h.acceptBatch(postHogReply{w}, r, key, raws)
}

// HandlePostHogFlags answers posthog-js and the server SDKs' flag calls
// (/decide/ and /flags/) from Traction's flags.
func (h *Handler) HandlePostHogFlags(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		writePermissiveCORS(w, r, "")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	body, err := postHogBody(r, MaxFlagsBodyBytes)
	if err != nil {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unreadable body"})
		return
	}
	var req struct {
		Token            string                    `json:"token"`
		APIKey           string                    `json:"api_key"`
		DistinctID       any                       `json:"distinct_id"`
		Groups           map[string]any            `json:"groups"`
		PersonProperties map[string]any            `json:"person_properties"`
		GroupProperties  map[string]map[string]any `json:"group_properties"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON payload"})
		return
	}
	key := firstNonEmpty(req.Token, req.APIKey)
	akc, err := h.resolveKey(r, key)
	if err != nil || key == "" {
		writePermissiveCORS(w, r, "")
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid api_key"})
		return
	}
	if !checkAndWriteCORS(w, r, akc.Project.AllowedDomains) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "origin not in project allowed_domains"})
		return
	}

	distinctID := postHogDistinctID(req.DistinctID)
	if distinctID == "" {
		distinctID = CookielessDistinctID(akc.Project.ID, auth.ClientIP(r), r.UserAgent(), time.Now().UTC())
	}
	groups := map[string]map[string]any{}
	for gt, gk := range req.Groups {
		g := map[string]any{}
		for k, v := range req.GroupProperties[gt] {
			g[k] = v
		}
		g["group_key"] = str(gk)
		groups[gt] = g
	}

	results := h.evaluateFlags(r, akc, distinctID, req.PersonProperties, groups)
	legacy := map[string]any{}
	payloads := map[string]any{}
	detailed := map[string]any{}
	for k, rv := range results {
		value := any(rv.Enabled)
		if rv.Enabled && rv.Variant != "" && rv.FlagType != "boolean" {
			value = rv.Variant
		}
		legacy[k] = value
		if rv.Payload != nil {
			payloads[k] = rv.Payload
		}
		detailed[k] = map[string]any{
			"key":      k,
			"enabled":  rv.Enabled,
			"variant":  nilIfEmpty(rv.Variant),
			"reason":   map[string]any{"code": rv.Reason, "description": rv.Reason},
			"metadata": map[string]any{"version": rv.Version, "payload": rv.Payload},
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"featureFlags":              legacy,
		"featureFlagPayloads":       payloads,
		"flags":                     detailed,
		"errorsWhileComputingFlags": false,
		"sessionRecording":          false,
		"supportedCompression":      []string{"gzip", "gzip-js"},
		"autocapture_opt_out":       true,
		"capturePerformance":        false,
		"siteApps":                  []any{},
	})
}

// evaluateFlags evaluates every flag of the key's environment for one person.
func (h *Handler) evaluateFlags(r *http.Request, akc *store.APIKeyContext, distinctID string, props map[string]any, groups map[string]map[string]any) map[string]flags.EvaluationResult {
	if akc.Environment == nil {
		return nil
	}
	bundle, err := h.evaluator.LoadEnvBundle(r.Context(), akc.Environment.ID)
	if err != nil {
		return nil
	}
	merged := map[string]any{}
	// A cookieless visitor is only an address and a browser. Someone who signed
	// in from there may be who that ID leads to, but whoever asks now, signed
	// out or on the same network, must not get that person's flags.
	cookieless := distinctID == CookielessDistinctID(akc.Project.ID, auth.ClientIP(r), r.UserAgent(), time.Now().UTC())
	if !cookieless {
		if p, err := h.identity.GetPersonByDistinctID(r.Context(), akc.Project.ID, distinctID); err == nil {
			for k, v := range p.Properties {
				merged[k] = v
			}
		}
	}
	for k, v := range props {
		merged[k] = v
	}
	cohortIDs := map[string]bool{}
	referenced := referencedCohortIDs(bundle)
	for cid := range referenced {
		coh, ok := bundle.Cohorts[cid]
		if !ok {
			continue
		}
		if members := h.cohortMembersCached(r, akc.Project.ID, cid, coh.Definition); members[distinctID] {
			cohortIDs[cid] = true
		}
	}
	return flags.EvaluateAll(bundle, flags.EvalContext{
		DistinctID: distinctID,
		Properties: merged,
		Groups:     h.withStoredGroups(r, akc.Project.ID, groups),
		CohortIDs:  cohortIDs,
	}, false)
}

// withStoredGroups adds what Traction knows of each group ($groupidentify)
// under what the request says of it: a rule on a workspace's plan works
// whether the caller sends the plan or only the workspace's key.
func (h *Handler) withStoredGroups(r *http.Request, projectID string, groups map[string]map[string]any) map[string]map[string]any {
	if len(groups) == 0 || h.identity == nil {
		return groups
	}
	out := make(map[string]map[string]any, len(groups))
	for gType, given := range groups {
		// A group type asked about is one the project has: the rule editor
		// offers it even before an event names it.
		if gt := strings.ToLower(strings.TrimSpace(gType)); gt != "" {
			h.groupIndex(r, projectID, gt)
		}
		props := map[string]any{}
		if key := str(given["group_key"]); key != "" {
			if g, err := h.identity.GetGroup(r.Context(), projectID, gType, key); err == nil && g != nil {
				for k, v := range g.Properties {
					props[k] = v
				}
			}
		}
		for k, v := range given {
			props[k] = v
		}
		out[gType] = props
	}
	return out
}

const cohortCacheTTL = 30 * time.Second

func (h *Handler) cohortMembersCached(r *http.Request, projectID, cohortID string, def store.CohortDefinition) map[string]bool {
	key := projectID + "\x00" + cohortID
	now := time.Now()
	h.cohortCacheMu.RLock()
	entry, ok := h.cohortCache[key]
	h.cohortCacheMu.RUnlock()
	if ok && now.Before(entry.expiresAt) {
		return entry.members
	}
	members, err := h.identity.EvaluateCohortMembers(r.Context(), projectID, def)
	if err != nil {
		return nil
	}
	h.cohortCacheMu.Lock()
	h.cohortCache[key] = cachedCohort{members: members, expiresAt: now.Add(cohortCacheTTL)}
	h.cohortCacheMu.Unlock()
	return members
}

func referencedCohortIDs(bundle *store.FlagDefinitionsBundle) map[string]bool {
	out := map[string]bool{}
	scan := func(conds []store.FlagCondition) {
		for _, c := range conds {
			op := strings.ToLower(strings.TrimSpace(c.Operator))
			if op == "in_cohort" || op == "not_in_cohort" {
				if id := str(c.Value); id != "" {
					out[id] = true
				}
			}
		}
	}
	for _, f := range bundle.Flags {
		if f.Config == nil {
			continue
		}
		for _, rule := range f.Config.Rules {
			scan(rule.Conditions)
			for _, g := range rule.OrGroups {
				scan(g)
			}
		}
	}
	for _, seg := range bundle.Segments {
		scan(seg.Conditions)
		for _, g := range seg.OrGroups {
			scan(g)
		}
	}
	return out
}

// syncPostHogExceptions routes PostHog $exception events into Traction Error Tracking.
func (h *Handler) syncPostHogExceptions(r *http.Request, akc *store.APIKeyContext, events []store.Event) {
	if h.obs == nil {
		return
	}
	for _, ev := range events {
		if ev.EventName != "$exception" {
			continue
		}
		var props map[string]any
		_ = json.Unmarshal([]byte(ev.PropertiesJSON), &props)
		if props == nil {
			continue
		}
		errType := str(props["$exception_type"])
		errMsg := str(props["$exception_message"])
		stack := str(props["$exception_stack_trace_raw"])
		var frames []store.ErrorFrame

		if list, ok := props["$exception_list"].([]any); ok && len(list) > 0 {
			if first, ok := list[0].(map[string]any); ok {
				if errType == "" {
					errType = str(first["type"])
				}
				if errMsg == "" {
					errMsg = str(first["value"])
				}
				if stObj, ok := first["stacktrace"].(map[string]any); ok {
					if rawFrames, ok := stObj["frames"].([]any); ok {
						for _, rf := range rawFrames {
							if fm, ok := rf.(map[string]any); ok {
								ln, _ := fm["lineno"].(float64)
								col, _ := fm["colno"].(float64)
								frames = append(frames, store.ErrorFrame{
									Filename: str(fm["filename"]),
									Function: str(fm["function"]),
									Line:     int(ln),
									Col:      int(col),
								})
							}
						}
					}
				}
			}
		}
		if errMsg == "" {
			errMsg = "Unhandled exception"
		}
		if errType == "" {
			errType = "Error"
		}
		release := firstNonEmpty(str(props["$release"]), str(props["release"]))
		activeFlags, _ := props["$active_feature_flags"].(map[string]any)
		if len(frames) == 0 && stack != "" {
			frames = ParseStackFrames(stack)
		}
		frames = SymbolicateFrames(r.Context(), h.obs, akc.Project.ID, release, frames)
		_, _ = h.recordError(r.Context(), akc.Project.ID, errorRecordInput{
			Type:        errType,
			Message:     errMsg,
			StackTrace:  stack,
			Frames:      frames,
			DistinctID:  ev.DistinctID,
			SessionID:   ev.SessionID,
			URL:         ev.URL,
			Browser:     ev.Browser,
			OS:          ev.OS,
			Release:     release,
			ActiveFlags: activeFlags,
			Context:     map[string]any{"source": "posthog_exception"},
			Timestamp:   ev.Timestamp,
		})
	}
}

func normalizeTimestamp(ts string) string {
	if ts == "" {
		return ""
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999", "2006-01-02 15:04:05.999999"} {
		if t, err := time.Parse(layout, ts); err == nil {
			return t.UTC().Format(time.RFC3339Nano)
		}
	}
	return ts
}

func str(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case float64:
		return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%f", x), "0"), ".")
	default:
		return strings.TrimSpace(fmt.Sprint(x))
	}
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

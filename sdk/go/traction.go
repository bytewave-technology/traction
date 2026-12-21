// Package traction provides a zero-dependency Go SDK for Traction Analytics,
// Feature Flags Pro (with real-time SSE streaming & local evaluation),
// Experiments (automatic deduplicated exposure tracking), and Error Tracking.
package traction

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Config struct {
	APIKey                string // sk_... for local eval + SSE, or pk_... for ingest only
	Host                  string
	FlushInterval         time.Duration
	EnableLocalEvaluation bool
	PollInterval          time.Duration
	SnapshotPath          string // optional atomic JSON disk cache for cold starts & offline resilience
}

type Event struct {
	Event      string         `json:"event"`
	DistinctID string         `json:"distinct_id"`
	SessionID  string         `json:"session_id,omitempty"`
	Properties map[string]any `json:"properties,omitempty"`
	Timestamp  string         `json:"timestamp"`
}

type flagVariant struct {
	Key     string `json:"key"`
	Value   any    `json:"value"`
	Payload any    `json:"payload,omitempty"`
}

type flagConfig struct {
	Enabled           bool           `json:"enabled"`
	DefaultVariantKey string         `json:"default_variant_key"`
	OffVariantKey     string         `json:"off_variant_key"`
	DefaultWeights    map[string]int `json:"default_weights"`
	RolloutBps        int            `json:"rollout_bps"`
	Rules             []flagRule     `json:"rules,omitempty"`
	Overrides         []flagOverride `json:"overrides,omitempty"`
	Prerequisites     []flagPrereq   `json:"prerequisites,omitempty"`
	Version           int            `json:"version"`
}

type flagCondition struct {
	Kind     string `json:"kind,omitempty"` // cohorts only: event or property
	Source   string `json:"source,omitempty"`
	Property string `json:"property"`
	Operator string `json:"operator"`
	Value    any    `json:"value"`
}

type flagRule struct {
	Conditions []flagCondition   `json:"conditions"`
	OrGroups   [][]flagCondition `json:"or_groups,omitempty"`
	VariantKey string            `json:"variant_key,omitempty"`
	Weights    map[string]int    `json:"weights,omitempty"`
	RolloutBps int               `json:"rollout_bps,omitempty"`
}

type flagOverride struct {
	Attribute  string `json:"attribute"`
	Value      string `json:"value"`
	VariantKey string `json:"variant_key"`
}

type flagPrereq struct {
	FlagKey    string `json:"flag_key"`
	VariantKey string `json:"variant_key,omitempty"`
}

type flagSegment struct {
	Conditions  []flagCondition   `json:"conditions"`
	OrGroups    [][]flagCondition `json:"or_groups,omitempty"`
	IncludedIDs []string          `json:"included_ids"`
	ExcludedIDs []string          `json:"excluded_ids"`
}

type flagCohort struct {
	Definition struct {
		Match      string          `json:"match"`
		Conditions []flagCondition `json:"conditions"`
	} `json:"definition"`
}

type flagDef struct {
	Key            string        `json:"key"`
	Type           string        `json:"type"`
	Salt           string        `json:"salt"`
	HashAttribute  string        `json:"hash_attribute"`
	NamespaceID    string        `json:"namespace_id,omitempty"`
	NamespaceKey   string        `json:"namespace_key,omitempty"`
	NamespaceRange *[2]int       `json:"namespace_range,omitempty"`
	Variants       []flagVariant `json:"variants"`
	Config         *flagConfig   `json:"config"`
}

type definitionsBundle struct {
	Version  int64                  `json:"version"`
	Flags    []flagDef              `json:"flags"`
	Segments map[string]flagSegment `json:"segments,omitempty"`
	Cohorts  map[string]flagCohort  `json:"cohorts,omitempty"`
}

type Client struct {
	cfg     Config
	http    *http.Client
	mu      sync.RWMutex
	flags   map[string]flagDef
	bundle  definitionsBundle
	etag    string
	queue   []Event
	exposed map[string]struct{}
	stopCh  chan struct{}
	doneCh  chan struct{}
}

func New(cfg Config) *Client {
	cfg.Host = strings.TrimRight(cfg.Host, "/")
	if cfg.FlushInterval <= 0 {
		cfg.FlushInterval = 5 * time.Second
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 60 * time.Second
	}
	c := &Client{
		cfg:     cfg,
		http:    &http.Client{Timeout: 10 * time.Second},
		flags:   map[string]flagDef{},
		exposed: map[string]struct{}{},
		stopCh:  make(chan struct{}),
		doneCh:  make(chan struct{}),
	}
	if cfg.EnableLocalEvaluation {
		c.loadSnapshot()
		_ = c.SyncDefinitions(context.Background())
		go c.runSSE()
	}
	go c.runFlusher()
	return c
}

func (c *Client) Capture(distinctID, event string, props map[string]any) {
	c.mu.Lock()
	c.queue = append(c.queue, Event{
		Event: event, DistinctID: distinctID, Properties: props,
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
	})
	c.mu.Unlock()
}

func (c *Client) Identify(distinctID string, props map[string]any) {
	c.Capture(distinctID, "$identify", props)
}

func (c *Client) Group(groupType, groupKey string, traits map[string]any) {
	c.Capture("group:"+groupType+":"+groupKey, "$groupidentify", map[string]any{
		"$group_type": groupType, "$group_key": groupKey, "$group_set": traits,
	})
}

// IsFeatureEnabled tells whether the flag is on for a person. props are what
// you know of them, for the flag's rules: {"plan": "team"}. Rules on a group
// read props["$groups"]: {"workspace": map[string]any{"group_key": "acme", "plan": "team"}}.
func (c *Client) IsFeatureEnabled(flagKey, distinctID string, props map[string]any, defaultVal bool) bool {
	res, ok := c.evalLocal(flagKey, distinctID, props)
	if !ok {
		return defaultVal
	}
	return res.enabled
}

// GetFeatureFlag returns the flag's value for a person, and which variant it is.
func (c *Client) GetFeatureFlag(flagKey, distinctID string, props map[string]any, defaultVal any) (any, string) {
	res, ok := c.evalLocal(flagKey, distinctID, props)
	if !ok {
		return defaultVal, ""
	}
	return res.value, res.variant
}

func (c *Client) evalLocal(flagKey, distinctID string, props map[string]any) (flagResult, bool) {
	c.mu.RLock()
	f, ok := c.flags[flagKey]
	e := flagEval{id: distinctID, props: props, flags: c.flags, segments: c.bundle.Segments}
	cohorts := c.bundle.Cohorts
	c.mu.RUnlock()
	if !ok || f.Config == nil {
		return flagResult{}, false
	}
	e.readGroups()
	e.readCohorts(cohorts)
	res := e.evaluate(f, map[string]bool{})
	c.recordExposure(distinctID, flagKey, res)
	return res, true
}

type flagResult struct {
	enabled bool
	variant string
	value   any
	reason  string
	version int
}

// flagEval decides flags for one person, exactly as the server does: both are
// checked against sdk/testdata/flag-cases.json.
type flagEval struct {
	id       string
	props    map[string]any
	groups   map[string]map[string]any
	cohorts  map[string]bool
	flags    map[string]flagDef
	segments map[string]flagSegment
}

func (e *flagEval) readGroups() {
	switch g := e.props["$groups"].(type) {
	case map[string]map[string]any:
		e.groups = g
	case map[string]any:
		e.groups = map[string]map[string]any{}
		for k, v := range g {
			if m, ok := v.(map[string]any); ok {
				e.groups[k] = m
			} else if v != nil {
				e.groups[k] = map[string]any{"group_key": fmt.Sprint(v)}
			}
		}
	}
}

// readCohorts finds the cohorts the person's properties put them in. Cohorts of
// people who did something need the server: pass what you know as a property.
func (e *flagEval) readCohorts(cohorts map[string]flagCohort) {
	e.cohorts = map[string]bool{}
	for id, coh := range cohorts {
		conds := coh.Definition.Conditions
		anyOf := strings.EqualFold(coh.Definition.Match, "any")
		in := len(conds) > 0 && !anyOf
		for _, c := range conds {
			if c.Kind == "event" {
				in = false
				break
			}
			c.Source = ""
			if c.Operator == "" {
				c.Operator = "equals"
			}
			if ok := e.matches(c); ok == anyOf {
				in = anyOf
				if !anyOf {
					break
				}
			}
		}
		if in {
			e.cohorts[id] = true
		}
	}
}

func (e *flagEval) evaluate(f flagDef, visited map[string]bool) flagResult {
	cfg := f.Config
	off := "false"
	if len(f.Variants) > 0 {
		off = f.Variants[0].Key
	}
	if cfg != nil && cfg.OffVariantKey != "" {
		off = cfg.OffVariantKey
	}
	give := func(variant, reason string, enabled bool) flagResult {
		res := flagResult{enabled: enabled, variant: variant, value: variantValue(f, variant), reason: reason}
		if cfg != nil {
			res.version = cfg.Version
		}
		if b, ok := res.value.(bool); ok && f.Type == "boolean" {
			res.enabled = b
		}
		return res
	}
	if cfg == nil || !cfg.Enabled {
		return give(off, "DISABLED", false)
	}
	on := "true"
	if len(f.Variants) > 0 {
		on = f.Variants[len(f.Variants)-1].Key
	}
	if cfg.DefaultVariantKey != "" {
		on = cfg.DefaultVariantKey
	}

	if len(cfg.Prerequisites) > 0 {
		visited[f.Key] = true
		for _, pre := range cfg.Prerequisites {
			pf, ok := e.flags[pre.FlagKey]
			if !ok || visited[pre.FlagKey] {
				return give(off, "PREREQUISITE_FAILED", false)
			}
			res := e.evaluate(pf, visited)
			if pre.VariantKey != "" && res.variant != pre.VariantKey || pre.VariantKey == "" && !res.enabled {
				return give(off, "PREREQUISITE_FAILED", false)
			}
		}
	}
	for _, ov := range cfg.Overrides {
		if v := e.attribute(ov.Attribute); v != "" && v == ov.Value {
			return give(ov.VariantKey, "OVERRIDE", true)
		}
	}

	unit := e.attribute(f.HashAttribute)
	if f.NamespaceID != "" && f.NamespaceRange != nil {
		start, end := f.NamespaceRange[0], f.NamespaceRange[1]
		if end > start && (start > 0 || end < 10000) {
			key := f.NamespaceKey
			if key == "" {
				key = f.NamespaceID
			}
			if b := flagBucket("ns:"+f.NamespaceID, key, unit); b < start || b >= end {
				return give(off, "NAMESPACE_EXCLUDED", false)
			}
		}
	}

	bucket := flagBucket(f.Salt, f.Key, unit)
	draw := func(weights map[string]int, reason string) flagResult {
		keys := make([]string, 0, len(weights))
		for k := range weights {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		sum := 0
		for _, k := range keys {
			if weights[k] <= 0 {
				continue
			}
			if sum += weights[k]; bucket < sum {
				return give(k, reason, k != off)
			}
		}
		return give(off, "NOT_IN_ROLLOUT", false)
	}
	share := func(bps int, variant, reason string) flagResult {
		switch {
		case bps <= 0:
			return give(off, "NOT_IN_ROLLOUT", false)
		case bps >= 10000 || bucket < bps:
			return give(variant, reason, variant != off)
		}
		return give(off, reason, false)
	}
	for _, rule := range cfg.Rules {
		if !e.matchesAny(rule.Conditions, rule.OrGroups) {
			continue
		}
		if len(rule.Weights) > 0 {
			return draw(rule.Weights, "RULE_MATCH")
		}
		bps, variant := rule.RolloutBps, rule.VariantKey
		if bps <= 0 && variant != "" {
			bps = 10000
		}
		if variant == "" {
			variant = on
		}
		return share(bps, variant, "RULE_MATCH")
	}
	if len(cfg.DefaultWeights) > 0 {
		return draw(cfg.DefaultWeights, "DEFAULT_ROLLOUT")
	}
	return share(cfg.RolloutBps, on, "DEFAULT_ROLLOUT")
}

func flagBucket(salt, key, unit string) int {
	h := fnv.New64a()
	if salt != "" {
		_, _ = h.Write([]byte(salt + ":"))
	}
	_, _ = h.Write([]byte(key + ":" + unit))
	return int(h.Sum64() % 10000)
}

// attribute reads what a flag is drawn by: a property, "group:workspace" (the
// group's key), "group:workspace.plan", or the person's ID.
func (e *flagEval) attribute(name string) string {
	name = strings.TrimSpace(name)
	if name == "" || name == "distinct_id" {
		return e.id
	}
	v := e.props[name]
	if g, ok := strings.CutPrefix(name, "group:"); ok {
		kind, prop, found := strings.Cut(g, ".")
		if !found {
			prop = "group_key"
		}
		v = e.groups[kind][prop]
	}
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func (e *flagEval) matchesAny(conds []flagCondition, orGroups [][]flagCondition) bool {
	if len(orGroups) == 0 {
		orGroups = [][]flagCondition{conds}
	}
next:
	for _, group := range orGroups {
		for _, c := range group {
			if !e.matches(c) {
				continue next
			}
		}
		return true
	}
	return false
}

func (e *flagEval) inSegment(key string) bool {
	seg, ok := e.segments[key]
	if !ok {
		return false
	}
	for _, id := range seg.ExcludedIDs {
		if id == e.id {
			return false
		}
	}
	for _, id := range seg.IncludedIDs {
		if id == e.id {
			return true
		}
	}
	return len(seg.Conditions)+len(seg.OrGroups) > 0 && e.matchesAny(seg.Conditions, seg.OrGroups)
}

func (e *flagEval) matches(c flagCondition) bool {
	op, target := strings.ToLower(strings.TrimSpace(c.Operator)), fmt.Sprint(c.Value)
	switch op {
	case "in_segment":
		return e.inSegment(target)
	case "not_in_segment":
		return !e.inSegment(target)
	case "in_cohort":
		return e.cohorts[target]
	case "not_in_cohort":
		return !e.cohorts[target]
	case "in_group":
		return e.groups[target] != nil
	}

	var raw any
	if kind, ok := strings.CutPrefix(c.Source, "group:"); ok {
		raw = e.groups[kind][c.Property]
	} else if c.Property == "distinct_id" {
		if e.id != "" {
			raw = e.id
		}
	} else {
		raw = e.props[c.Property]
	}
	actual := fmt.Sprint(raw)
	switch op {
	case "exists":
		return raw != nil && actual != ""
	case "not_exists":
		return raw == nil || actual == ""
	case "is_true":
		return flagTruthy(raw)
	case "is_false":
		return raw != nil && !flagTruthy(raw)
	}
	if raw == nil {
		return op == "not_equals" || op == "neq" || op == "not_contains" || op == "not_in"
	}

	switch op {
	case "equals", "eq", "=":
		return actual == target
	case "not_equals", "neq", "!=":
		return actual != target
	case "contains":
		return strings.Contains(actual, target)
	case "not_contains":
		return !strings.Contains(actual, target)
	case "starts_with", "startswith":
		return strings.HasPrefix(actual, target)
	case "ends_with", "endswith":
		return strings.HasSuffix(actual, target)
	case "regex":
		re, err := regexp.Compile(target)
		return err == nil && re.MatchString(actual)
	case "in", "not_in":
		found := false
		if list, ok := c.Value.([]any); ok {
			for _, v := range list {
				found = found || fmt.Sprint(v) == actual
			}
		} else {
			for _, v := range strings.Split(target, ",") {
				found = found || strings.TrimSpace(v) == actual
			}
		}
		return found == (op == "in")
	}

	cmp, ok := 0, false
	if version, isVersion := strings.CutPrefix(op, "semver_"); isVersion {
		op = version
		cmp, ok = compareVersions(actual, target)
	} else {
		a, err1 := strconv.ParseFloat(strings.TrimSpace(actual), 64)
		b, err2 := strconv.ParseFloat(strings.TrimSpace(target), 64)
		ok = err1 == nil && err2 == nil
		if a < b {
			cmp = -1
		} else if a > b {
			cmp = 1
		}
	}
	if !ok {
		return false
	}
	switch op {
	case "gt":
		return cmp > 0
	case "gte":
		return cmp >= 0
	case "lt":
		return cmp < 0
	case "lte":
		return cmp <= 0
	case "eq":
		return cmp == 0
	}
	return false
}

func flagTruthy(v any) bool {
	switch strings.ToLower(strings.TrimSpace(fmt.Sprint(v))) {
	case "true", "1", "yes":
		return true
	case "<nil>", "", "false", "0", "no":
		return false
	}
	_, isText := v.(string)
	return !isText
}

func compareVersions(a, b string) (int, bool) {
	parse := func(s string) (out [3]int, ok bool) {
		s = strings.TrimPrefix(strings.TrimSpace(s), "v")
		if i := strings.IndexAny(s, "-+"); i >= 0 {
			s = s[:i]
		}
		parts := strings.Split(s, ".")
		if len(parts) > 3 {
			return out, false
		}
		for i, p := range parts {
			n, err := strconv.Atoi(p)
			if err != nil || n < 0 {
				return out, false
			}
			out[i] = n
		}
		return out, true
	}
	x, ok1 := parse(a)
	y, ok2 := parse(b)
	for i := range x {
		if x[i] != y[i] {
			if x[i] < y[i] {
				return -1, ok1 && ok2
			}
			return 1, ok1 && ok2
		}
	}
	return 0, ok1 && ok2
}

func variantValue(f flagDef, key string) any {
	for _, v := range f.Variants {
		if v.Key == key {
			return v.Value
		}
	}
	if f.Type == "boolean" {
		return key == "true" || key == "on"
	}
	return key
}

func (c *Client) recordExposure(distinctID, flagKey string, res flagResult) {
	k := distinctID + "|" + flagKey + "|" + res.variant + "|" + res.reason
	c.mu.Lock()
	if _, seen := c.exposed[k]; seen {
		c.mu.Unlock()
		return
	}
	if len(c.exposed) > 50000 {
		c.exposed = map[string]struct{}{}
	}
	c.exposed[k] = struct{}{}
	c.mu.Unlock()
	c.Capture(distinctID, "$feature_flag_called", map[string]any{
		"$feature_flag": flagKey, "$feature_flag_response": res.variant, "$feature_flag_version": res.version, "$feature_flag_reason": res.reason,
	})
}

func (c *Client) SyncDefinitions(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.Host+"/ingest/flags/definitions", nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Traction-Key", c.cfg.APIKey)
	c.mu.RLock()
	etag := c.etag
	c.mu.RUnlock()
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified || resp.StatusCode >= 300 {
		return nil
	}
	var bundle definitionsBundle
	if err := json.NewDecoder(resp.Body).Decode(&bundle); err != nil {
		return err
	}
	m := make(map[string]flagDef, len(bundle.Flags))
	for _, f := range bundle.Flags {
		m[f.Key] = f
	}
	c.mu.Lock()
	c.flags = m
	c.bundle = bundle
	c.etag = resp.Header.Get("ETag")
	etagOut := c.etag
	c.mu.Unlock()
	c.saveSnapshot(bundle, etagOut)
	return nil
}

type diskSnapshot struct {
	ETag    string            `json:"etag"`
	SavedAt string            `json:"saved_at"`
	Bundle  definitionsBundle `json:"bundle"`
}

func (c *Client) loadSnapshot() {
	if c.cfg.SnapshotPath == "" {
		return
	}
	raw, err := os.ReadFile(c.cfg.SnapshotPath)
	if err != nil {
		return
	}
	var snap diskSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return
	}
	m := make(map[string]flagDef, len(snap.Bundle.Flags))
	for _, f := range snap.Bundle.Flags {
		m[f.Key] = f
	}
	c.mu.Lock()
	if len(c.flags) == 0 {
		c.flags = m
		c.bundle = snap.Bundle
		c.etag = snap.ETag
	}
	c.mu.Unlock()
}

func (c *Client) saveSnapshot(bundle definitionsBundle, etag string) {
	if c.cfg.SnapshotPath == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(c.cfg.SnapshotPath), 0o755)
	data, err := json.Marshal(diskSnapshot{ETag: etag, SavedAt: time.Now().UTC().Format(time.RFC3339), Bundle: bundle})
	if err != nil {
		return
	}
	tmp := c.cfg.SnapshotPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err == nil {
		_ = os.Rename(tmp, c.cfg.SnapshotPath)
	}
}

func (c *Client) CaptureException(ctx context.Context, errType, message, stack, distinctID, release string, activeFlags map[string]any) {
	body, _ := json.Marshal(map[string]any{
		"type": errType, "message": message, "stack_trace": stack,
		"distinct_id": distinctID, "release": release, "active_flags": activeFlags,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.Host+"/ingest/error", bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Traction-Key", c.cfg.APIKey)
	resp, err := c.http.Do(req)
	if err == nil {
		_ = resp.Body.Close()
	}
}

func (c *Client) runSSE() {
	sseClient := &http.Client{}
	for {
		select {
		case <-c.stopCh:
			return
		default:
		}
		req, err := http.NewRequest(http.MethodGet, c.cfg.Host+"/ingest/flags/stream", nil)
		if err != nil {
			time.Sleep(5 * time.Second)
			continue
		}
		req.Header.Set("X-Traction-Key", c.cfg.APIKey)
		resp, err := sseClient.Do(req)
		if err != nil {
			time.Sleep(5 * time.Second)
			continue
		}
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			if strings.Contains(scanner.Text(), "flag_update") {
				_ = c.SyncDefinitions(context.Background())
			}
		}
		_ = resp.Body.Close()
		time.Sleep(3 * time.Second)
	}
}

func (c *Client) Flush() {
	c.mu.Lock()
	if len(c.queue) == 0 {
		c.mu.Unlock()
		return
	}
	batch := c.queue
	c.queue = nil
	c.mu.Unlock()

	body, _ := json.Marshal(map[string]any{"events": batch})
	req, err := http.NewRequest(http.MethodPost, c.cfg.Host+"/ingest/batch", bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Traction-Key", c.cfg.APIKey)
	resp, err := c.http.Do(req)
	if err == nil {
		_ = resp.Body.Close()
	}
}

func (c *Client) runFlusher() {
	defer close(c.doneCh)
	t := time.NewTicker(c.cfg.FlushInterval)
	poll := time.NewTicker(c.cfg.PollInterval)
	defer t.Stop()
	defer poll.Stop()
	for {
		select {
		case <-t.C:
			c.Flush()
		case <-poll.C:
			if c.cfg.EnableLocalEvaluation {
				_ = c.SyncDefinitions(context.Background())
			}
		case <-c.stopCh:
			c.Flush()
			return
		}
	}
}

func (c *Client) Shutdown() {
	close(c.stopCh)
	<-c.doneCh
}

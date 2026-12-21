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
	"sort"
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
	Version           int            `json:"version"`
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
	Version int64     `json:"version"`
	Flags   []flagDef `json:"flags"`
}

type Client struct {
	cfg     Config
	http    *http.Client
	mu      sync.RWMutex
	flags   map[string]flagDef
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

func (c *Client) IsFeatureEnabled(flagKey, distinctID string, props map[string]any, defaultVal bool) bool {
	val, variant, ver, ok := c.evalLocal(flagKey, distinctID, props)
	if !ok {
		return defaultVal
	}
	c.recordExposure(distinctID, flagKey, variant, ver)
	if b, isBool := val.(bool); isBool {
		return b
	}
	return variant != "false" && variant != "off"
}

func (c *Client) GetFeatureFlag(flagKey, distinctID string, props map[string]any, defaultVal any) (any, string) {
	val, variant, ver, ok := c.evalLocal(flagKey, distinctID, props)
	if !ok {
		return defaultVal, ""
	}
	c.recordExposure(distinctID, flagKey, variant, ver)
	return val, variant
}

func (c *Client) evalLocal(flagKey, distinctID string, props map[string]any) (any, string, int, bool) {
	c.mu.RLock()
	f, ok := c.flags[flagKey]
	c.mu.RUnlock()
	if !ok || f.Config == nil {
		return nil, "", 0, false
	}
	if !f.Config.Enabled {
		return variantValue(f, f.Config.OffVariantKey), f.Config.OffVariantKey, f.Config.Version, true
	}
	unit := distinctID
	if f.HashAttribute != "" && f.HashAttribute != "distinct_id" && props != nil {
		if v, ok := props[f.HashAttribute]; ok && v != nil {
			unit = fmt.Sprint(v)
		}
	}
	if f.NamespaceID != "" && f.NamespaceRange != nil {
		startBps, endBps := f.NamespaceRange[0], f.NamespaceRange[1]
		if endBps > startBps && (startBps > 0 || endBps < 10000) {
			nsKey := f.NamespaceKey
			if nsKey == "" {
				nsKey = f.NamespaceID
			}
			nh := fnv.New64a()
			_, _ = nh.Write([]byte("ns:" + f.NamespaceID + ":" + nsKey + ":" + unit))
			nb := int(nh.Sum64() % 10000)
			if nb < startBps || nb >= endBps {
				return variantValue(f, f.Config.OffVariantKey), f.Config.OffVariantKey, f.Config.Version, true
			}
		}
	}

	h := fnv.New64a()
	if f.Salt != "" {
		_, _ = h.Write([]byte(f.Salt + ":"))
	}
	_, _ = h.Write([]byte(f.Key + ":" + unit))
	bucket := int(h.Sum64() % 10000)

	if len(f.Config.DefaultWeights) > 0 {
		keys := make([]string, 0, len(f.Config.DefaultWeights))
		for k := range f.Config.DefaultWeights {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		cum := 0
		for _, k := range keys {
			cum += f.Config.DefaultWeights[k]
			if bucket < cum {
				return variantValue(f, k), k, f.Config.Version, true
			}
		}
	}
	if f.Config.RolloutBps >= 10000 || (f.Config.RolloutBps > 0 && bucket < f.Config.RolloutBps) {
		return variantValue(f, f.Config.DefaultVariantKey), f.Config.DefaultVariantKey, f.Config.Version, true
	}
	return variantValue(f, f.Config.OffVariantKey), f.Config.OffVariantKey, f.Config.Version, true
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

func (c *Client) recordExposure(distinctID, flagKey, variant string, ver int) {
	k := distinctID + "|" + flagKey + "|" + variant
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
		"$feature_flag": flagKey, "$feature_flag_response": variant, "$feature_flag_version": ver,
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

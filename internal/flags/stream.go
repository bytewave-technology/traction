package flags

import (
	"sync"
	"sync/atomic"
	"time"
)

// StreamEvent notifies connected SSE clients (server SDKs and browsers) of flag/segment updates.
type StreamEvent struct {
	Version       int64     `json:"version"`
	EnvironmentID string    `json:"environment_id"`
	FlagKey       string    `json:"flag_key,omitempty"`
	Reason        string    `json:"reason,omitempty"`
	Timestamp     time.Time `json:"timestamp"`
}

// StreamHub is a lightweight in-memory pub/sub broker for real-time SSE flag streaming (< 100ms propagation).
type StreamHub struct {
	mu      sync.RWMutex
	subs    map[string]map[chan StreamEvent]struct{}
	version atomic.Int64
}

func NewStreamHub() *StreamHub {
	h := &StreamHub{
		subs: make(map[string]map[chan StreamEvent]struct{}),
	}
	h.version.Store(time.Now().UTC().UnixMilli())
	return h
}

func (h *StreamHub) Subscribe(envID string) (<-chan StreamEvent, func()) {
	ch := make(chan StreamEvent, 16)
	h.mu.Lock()
	if h.subs[envID] == nil {
		h.subs[envID] = make(map[chan StreamEvent]struct{})
	}
	h.subs[envID][ch] = struct{}{}
	h.mu.Unlock()

	cancel := func() {
		h.mu.Lock()
		if set, ok := h.subs[envID]; ok {
			if _, exists := set[ch]; exists {
				delete(set, ch)
				close(ch)
			}
			if len(set) == 0 {
				delete(h.subs, envID)
			}
		}
		h.mu.Unlock()
	}
	return ch, cancel
}

func (h *StreamHub) Publish(envID, flagKey, reason string) int64 {
	ver := h.version.Add(1)
	InvalidateEnvironment(envID)
	ev := StreamEvent{
		Version:       ver,
		EnvironmentID: envID,
		FlagKey:       flagKey,
		Reason:        reason,
		Timestamp:     time.Now().UTC(),
	}

	h.mu.RLock()
	targets := h.subs[envID]
	for ch := range targets {
		select {
		case ch <- ev:
		default:
			// Drop if client is stalled; client will catch up on reconnect or next poll.
		}
	}
	h.mu.RUnlock()
	return ver
}

func (h *StreamHub) PublishAll(reason string) int64 {
	ver := h.version.Add(1)
	InvalidateAllV2()
	now := time.Now().UTC()

	h.mu.RLock()
	for envID, targets := range h.subs {
		ev := StreamEvent{
			Version:       ver,
			EnvironmentID: envID,
			Reason:        reason,
			Timestamp:     now,
		}
		for ch := range targets {
			select {
			case ch <- ev:
			default:
			}
		}
	}
	h.mu.RUnlock()
	return ver
}

func (h *StreamHub) SubscriberCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	n := 0
	for _, set := range h.subs {
		n += len(set)
	}
	return n
}

func (h *StreamHub) CurrentVersion() int64 {
	return h.version.Load()
}

package ingest

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

const (
	DefaultMaxBatchSize  = 500
	DefaultFlushInterval = 2 * time.Second
	DefaultChannelCap    = 16384
)

type FlusherStats struct {
	QueueDepth    int       `json:"queue_depth"`
	QueueCapacity int       `json:"queue_capacity"`
	TotalFlushed  int64     `json:"total_flushed"`
	TotalDropped  int64     `json:"total_dropped"`
	FlushErrors   int64     `json:"flush_errors"`
	LastFlushAt   time.Time `json:"last_flush_at,omitempty"`
}

// BatchFlusher buffers incoming events in memory and persists them to EventStore
// in a single transaction every 2 seconds or 500 events, whichever comes first.
type BatchFlusher struct {
	events        store.EventStore
	maxBatchSize  int
	flushInterval time.Duration
	ch            chan store.Event
	stopCh        chan struct{}
	doneCh        chan struct{}
	stopOnce      sync.Once
	closed        atomic.Bool

	totalFlushed atomic.Int64
	totalDropped atomic.Int64
	flushErrors  atomic.Int64
	lastFlushMu  sync.RWMutex
	lastFlushAt  time.Time
}

func NewBatchFlusher(events store.EventStore, maxBatch int, flushInterval time.Duration) *BatchFlusher {
	if maxBatch <= 0 {
		maxBatch = DefaultMaxBatchSize
	}
	if flushInterval <= 0 {
		flushInterval = DefaultFlushInterval
	}
	bf := &BatchFlusher{
		events:        events,
		maxBatchSize:  maxBatch,
		flushInterval: flushInterval,
		ch:            make(chan store.Event, DefaultChannelCap),
		stopCh:        make(chan struct{}),
		doneCh:        make(chan struct{}),
	}
	go bf.run()
	return bf
}

// Enqueue adds events non-blockingly to the memory buffer. Returns how many were accepted.
func (bf *BatchFlusher) Enqueue(batch []store.Event) int {
	if bf.closed.Load() {
		bf.totalDropped.Add(int64(len(batch)))
		return 0
	}
	accepted := 0
	for _, ev := range batch {
		select {
		case bf.ch <- ev:
			accepted++
		default:
			bf.totalDropped.Add(1)
		}
	}
	return accepted
}

func (bf *BatchFlusher) Stats() FlusherStats {
	bf.lastFlushMu.RLock()
	last := bf.lastFlushAt
	bf.lastFlushMu.RUnlock()
	return FlusherStats{
		QueueDepth:    len(bf.ch),
		QueueCapacity: cap(bf.ch),
		TotalFlushed:  bf.totalFlushed.Load(),
		TotalDropped:  bf.totalDropped.Load(),
		FlushErrors:   bf.flushErrors.Load(),
		LastFlushAt:   last,
	}
}

func (bf *BatchFlusher) run() {
	defer close(bf.doneCh)
	ticker := time.NewTicker(bf.flushInterval)
	defer ticker.Stop()

	buf := make([]store.Event, 0, bf.maxBatchSize)

	flush := func() {
		if len(buf) == 0 {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := bf.events.InsertEventsBatch(ctx, buf)
		cancel()
		if err != nil {
			bf.flushErrors.Add(1)
			slog.Error("batch flush failed", "count", len(buf), "err", err)
		} else {
			bf.totalFlushed.Add(int64(len(buf)))
			bf.lastFlushMu.Lock()
			bf.lastFlushAt = time.Now().UTC()
			bf.lastFlushMu.Unlock()
		}
		buf = buf[:0]
	}

	for {
		select {
		case ev := <-bf.ch:
			buf = append(buf, ev)
			if len(buf) >= bf.maxBatchSize {
				flush()
				ticker.Reset(bf.flushInterval)
			}
		case <-ticker.C:
			flush()
		case <-bf.stopCh:
			// Drain all buffered events before shutting down.
			for {
				select {
				case ev := <-bf.ch:
					buf = append(buf, ev)
					if len(buf) >= bf.maxBatchSize {
						flush()
					}
				default:
					flush()
					return
				}
			}
		}
	}
}

// Shutdown signals the flusher to drain all pending events and waits until complete or ctx expires.
func (bf *BatchFlusher) Shutdown(ctx context.Context) error {
	bf.stopOnce.Do(func() {
		bf.closed.Store(true)
		close(bf.stopCh)
	})
	select {
	case <-bf.doneCh:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

package metering

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

type usageCounter struct {
	baseEvents   int64
	baseReplays  int64
	deltaEvents  int64
	deltaReplays int64
}

// Meter tracks monthly events and replays per organization in memory, enforces plan limits
// (unless self-hosted), and periodically flushes deltas to SQLite.
type Meter struct {
	meta       store.MetadataStore
	selfHosted bool
	mu         sync.Mutex
	counters   map[string]*usageCounter // key: orgID + "|" + yearMonth
	stopCh     chan struct{}
	doneCh     chan struct{}
	stopOnce   sync.Once
}

func NewMeter(meta store.MetadataStore, selfHosted bool) *Meter {
	m := &Meter{
		meta:       meta,
		selfHosted: selfHosted,
		counters:   make(map[string]*usageCounter),
		stopCh:     make(chan struct{}),
		doneCh:     make(chan struct{}),
	}
	go m.flushLoop()
	return m
}

func CurrentYearMonth() string {
	return time.Now().UTC().Format("2006-01")
}

func counterKey(orgID, ym string) string {
	return orgID + "|" + ym
}

func (m *Meter) ensureLoadedLocked(ctx context.Context, orgID, ym string) (*usageCounter, error) {
	k := counterKey(orgID, ym)
	if c, ok := m.counters[k]; ok {
		return c, nil
	}
	u, err := m.meta.GetUsageMonthly(ctx, orgID, ym)
	if err != nil {
		return nil, err
	}
	c := &usageCounter{
		baseEvents:  u.EventsCount,
		baseReplays: u.ReplaysCount,
	}
	m.counters[k] = c
	return c, nil
}

// CheckAndRecordEvents checks plan event limits and records the ingested events if allowed.
func (m *Meter) CheckAndRecordEvents(ctx context.Context, org *store.Organization, count int64) (allowed bool, current int64, limit int64, err error) {
	if count <= 0 {
		return true, 0, org.MonthlyEventLimit, nil
	}
	ym := CurrentYearMonth()

	m.mu.Lock()
	defer m.mu.Unlock()

	c, err := m.ensureLoadedLocked(ctx, org.ID, ym)
	if err != nil {
		return false, 0, org.MonthlyEventLimit, err
	}

	total := c.baseEvents + c.deltaEvents
	limit = org.MonthlyEventLimit
	if !m.selfHosted && limit > 0 && total+count > limit {
		return false, total, limit, nil
	}

	c.deltaEvents += count
	return true, total + count, limit, nil
}

// CheckAndRecordReplay checks plan replay limits and records a new replay session if allowed.
func (m *Meter) CheckAndRecordReplay(ctx context.Context, org *store.Organization, isNewSession bool) (allowed bool, current int64, limit int64, err error) {
	ym := CurrentYearMonth()

	m.mu.Lock()
	defer m.mu.Unlock()

	c, err := m.ensureLoadedLocked(ctx, org.ID, ym)
	if err != nil {
		return false, 0, org.MonthlyReplayLimit, err
	}

	total := c.baseReplays + c.deltaReplays
	limit = org.MonthlyReplayLimit
	if !isNewSession {
		return true, total, limit, nil
	}
	if !m.selfHosted && limit > 0 && total+1 > limit {
		return false, total, limit, nil
	}

	c.deltaReplays += 1
	return true, total + 1, limit, nil
}

// GetUsage returns up-to-date monthly usage including unflushed in-memory deltas.
func (m *Meter) GetUsage(ctx context.Context, orgID, ym string) (*store.UsageMonthly, error) {
	if ym == "" {
		ym = CurrentYearMonth()
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	c, err := m.ensureLoadedLocked(ctx, orgID, ym)
	if err != nil {
		return nil, err
	}
	return &store.UsageMonthly{
		OrganizationID: orgID,
		YearMonth:      ym,
		EventsCount:    c.baseEvents + c.deltaEvents,
		ReplaysCount:   c.baseReplays + c.deltaReplays,
	}, nil
}

func (m *Meter) Flush(ctx context.Context) error {
	type pending struct {
		key     string
		orgID   string
		ym      string
		events  int64
		replays int64
	}

	m.mu.Lock()
	items := make([]pending, 0)
	for k, c := range m.counters {
		if c.deltaEvents == 0 && c.deltaReplays == 0 {
			continue
		}
		var orgID, ym string
		for i := 0; i < len(k); i++ {
			if k[i] == '|' {
				orgID = k[:i]
				ym = k[i+1:]
				break
			}
		}
		items = append(items, pending{
			key:     k,
			orgID:   orgID,
			ym:      ym,
			events:  c.deltaEvents,
			replays: c.deltaReplays,
		})
		c.baseEvents += c.deltaEvents
		c.baseReplays += c.deltaReplays
		c.deltaEvents = 0
		c.deltaReplays = 0
	}
	m.mu.Unlock()

	var firstErr error
	for _, it := range items {
		if err := m.meta.IncrementUsageMonthly(ctx, it.orgID, it.ym, it.events, it.replays); err != nil {
			slog.Error("metering flush failed", "org_id", it.orgID, "err", err)
			// Restore deltas on failure so they retry next cycle
			m.mu.Lock()
			if c, ok := m.counters[it.key]; ok {
				c.baseEvents -= it.events
				c.baseReplays -= it.replays
				c.deltaEvents += it.events
				c.deltaReplays += it.replays
			}
			m.mu.Unlock()
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

func (m *Meter) flushLoop() {
	defer close(m.doneCh)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			_ = m.Flush(ctx)
			cancel()
		case <-m.stopCh:
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = m.Flush(ctx)
			cancel()
			return
		}
	}
}

func (m *Meter) Shutdown(ctx context.Context) error {
	m.stopOnce.Do(func() {
		close(m.stopCh)
	})
	select {
	case <-m.doneCh:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

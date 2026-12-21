package flags

import (
	"context"
	"log/slog"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

// Scheduler runs a lightweight background tick to apply scheduled flag toggles and progressive rollouts.
type Scheduler struct {
	flagsV2  store.FlagsV2Store
	hub      *StreamHub
	interval time.Duration
	stopCh   chan struct{}
	doneCh   chan struct{}
}

func NewScheduler(flagsV2 store.FlagsV2Store, hub *StreamHub, interval time.Duration) *Scheduler {
	if interval <= 0 {
		interval = time.Minute
	}
	return &Scheduler{
		flagsV2:  flagsV2,
		hub:      hub,
		interval: interval,
		stopCh:   make(chan struct{}),
		doneCh:   make(chan struct{}),
	}
}

func (s *Scheduler) Start() {
	go func() {
		defer close(s.doneCh)
		ticker := time.NewTicker(s.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				s.Tick(context.Background())
			case <-s.stopCh:
				return
			}
		}
	}()
}

func (s *Scheduler) Tick(ctx context.Context) {
	if s.flagsV2 == nil {
		return
	}
	applied, err := s.flagsV2.ApplyDueFlagSchedules(ctx, time.Now().UTC())
	if err != nil {
		slog.Warn("flag scheduler tick failed", "err", err)
		return
	}
	for _, a := range applied {
		slog.Info("applied scheduled flag rollout", "project", a.ProjectID, "env", a.EnvironmentID, "flag", a.FlagKey)
		if s.hub != nil {
			s.hub.Publish(a.EnvironmentID, a.FlagKey, "schedule")
		}
	}
}

func (s *Scheduler) Stop() {
	close(s.stopCh)
	<-s.doneCh
}

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/traction-analytics/traction/internal/billing"
	"github.com/traction-analytics/traction/internal/config"
	"github.com/traction-analytics/traction/internal/flags"
	"github.com/traction-analytics/traction/internal/ingest"
	"github.com/traction-analytics/traction/internal/metering"
	"github.com/traction-analytics/traction/internal/server"
	"github.com/traction-analytics/traction/internal/store"
	_ "github.com/traction-analytics/traction/internal/store/sqlite"
	"github.com/traction-analytics/traction/internal/webembed"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg := config.Load()
	demoMode := len(os.Args) > 1 && os.Args[1] == "demo"
	if len(os.Args) > 1 && !demoMode {
		fmt.Fprintf(os.Stderr, "unknown command %q\n\nUsage:\n  traction        start the server\n  traction demo   start it with sample data, kept in a temporary folder\n", os.Args[1])
		os.Exit(2)
	}
	if demoMode {
		dir, err := os.MkdirTemp("", "traction-demo-")
		if err != nil {
			slog.Error("failed to create the demo folder", "err", err)
			os.Exit(1)
		}
		defer os.RemoveAll(dir)
		cfg.DBPath, cfg.ReplayDir, cfg.SelfHosted = filepath.Join(dir, "demo.db"), filepath.Join(dir, "replays"), true
		// Sample data only, often opened without HTTPS, which production needs to sign in.
		cfg.AppEnv = "development"
	}
	slog.Info("starting Traction",
		"port", cfg.Port,
		"mode", cfg.Mode,
		"env", cfg.AppEnv,
		"self_hosted", cfg.SelfHosted,
		"db_path", cfg.DBPath,
		"replay_dir", cfg.ReplayDir,
	)

	bundle, err := store.Open(cfg.Mode, cfg.DBPath, cfg.ReplayDir)
	if err != nil {
		slog.Error("failed to initialize storage", "err", err)
		os.Exit(1)
	}
	defer func() {
		if err := bundle.Close(); err != nil {
			slog.Error("error closing storage", "err", err)
		}
	}()

	flusher := ingest.NewBatchFlusher(bundle.Events, ingest.DefaultMaxBatchSize, ingest.DefaultFlushInterval)
	evaluator := flags.NewEvaluator(bundle.Flags)
	meter := metering.NewMeter(bundle.Meta, cfg.SelfHosted)
	billingSvc := billing.NewService(cfg, bundle.Meta)

	webFS, err := webembed.DistFS()
	if err != nil {
		slog.Error("failed loading embedded frontend", "err", err)
		os.Exit(1)
	}

	srv := server.New(cfg, bundle, flusher, evaluator, meter, billingSvc, webFS)
	defer srv.Close()
	openURL := "http://localhost:" + cfg.Port
	if demoMode {
		slog.Info("writing sample data")
		if err := srv.EnableDemoLogin(context.Background()); err != nil {
			slog.Error("failed to write the sample data", "err", err)
			os.Exit(1)
		}
		openURL += "/demo"
	}

	// Lightweight daily retention pruning goroutine (self-hosted disk hygiene).
	if cfg.RetentionDays > 0 && bundle.Observability != nil {
		go func() {
			t := time.NewTicker(12 * time.Hour)
			defer t.Stop()
			for range t.C {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				ev, rep, err := bundle.Observability.PruneExpiredData(ctx, cfg.RetentionDays)
				cancel()
				if err != nil {
					slog.Warn("retention prune error", "err", err)
				} else if ev > 0 || rep > 0 {
					slog.Info("retention prune completed", "events_deleted", ev, "replays_deleted", rep)
				}
			}
		}()
	}

	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("Traction listening", "open", openURL)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		slog.Info("shutdown signal received; draining buffers", "signal", sig.String())
	case err := <-errCh:
		slog.Error("http server fatal error", "err", err)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		slog.Error("http server shutdown error", "err", err)
	}
	if err := flusher.Shutdown(shutdownCtx); err != nil {
		slog.Error("batch flusher shutdown error", "err", err)
	}
	if err := meter.Shutdown(shutdownCtx); err != nil {
		slog.Error("metering shutdown error", "err", err)
	}

	slog.Info("Traction stopped cleanly", "total_events_flushed", flusher.Stats().TotalFlushed)
}

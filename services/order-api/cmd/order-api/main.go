// Command order-api is the HTTP API for the real-time order platform.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/uca-spider/realtime-order-cdc/services/order-api/internal/config"
	apihttp "github.com/uca-spider/realtime-order-cdc/services/order-api/internal/http"
	"github.com/uca-spider/realtime-order-cdc/services/order-api/internal/store"
)

func main() {
	// main stays tiny: run() returns an error so every failure path is handled
	// in one place and deferred cleanups actually run (os.Exit skips defers).
	if err := run(); err != nil {
		slog.Error("order-api exited with error", "err", err)
		os.Exit(1)
	}
}

func run() error {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	// Cancel on SIGINT/SIGTERM so the same shutdown path serves Ctrl-C locally
	// and `docker stop` in a container.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer st.Close()

	srv := apihttp.New(cfg, logger, st)

	// Serve in its own goroutine so we can wait on either a listen error or a
	// shutdown signal, whichever comes first.
	errCh := make(chan error, 1)
	go func() {
		logger.Info("order-api listening", "addr", srv.Addr(), "env", cfg.AppEnv)
		errCh <- srv.Start()
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
		logger.Info("shutdown signal received, draining in-flight requests")
	}

	// Bounded grace period: finish what is in flight, then give up.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}

	logger.Info("order-api stopped cleanly")
	return nil
}

// Command order-api is the HTTP API for the real-time order platform.
//
// Phase 1: for now this entrypoint loads configuration and verifies the
// database connection. The HTTP server, routing and handlers are wired in the
// next steps.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/uca-spider/realtime-order-cdc/services/order-api/internal/config"
	"github.com/uca-spider/realtime-order-cdc/services/order-api/internal/store"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.Load()
	if err != nil {
		logger.Error("load config", "err", err)
		os.Exit(1)
	}

	ctx := context.Background()
	st, err := store.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("connect to database", "err", err)
		os.Exit(1)
	}
	defer st.Close()

	logger.Info("order-api started",
		"env", cfg.AppEnv,
		"http_port", cfg.HTTPPort,
		"database", "connected",
	)
	// TODO(next step): start the HTTP server and block until shutdown.
}

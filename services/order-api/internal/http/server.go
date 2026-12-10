// Package http wires the HTTP layer: router, middleware and handlers.
//
// The package is named "http" to match its directory, so callers import it with
// an alias (e.g. apihttp) when they also need net/http.
package http

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/uca-spider/realtime-order-cdc/services/order-api/internal/config"
)

// Pinger is anything the readiness probe can check. Declaring the interface
// here, rather than importing the store package, keeps the HTTP layer unaware
// of which database sits behind it — and makes it trivial to fake in tests.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Server owns the HTTP server and the dependencies its handlers need.
type Server struct {
	cfg    *config.Config
	logger *slog.Logger
	pinger Pinger
	http   *http.Server
}

// New builds the router, wraps it in middleware, and returns a Server ready to
// Start.
func New(cfg *config.Config, logger *slog.Logger, pinger Pinger) *Server {
	s := &Server{cfg: cfg, logger: logger, pinger: pinger}

	mux := http.NewServeMux()
	// Go 1.22+ routing patterns: the HTTP method is part of the pattern itself,
	// so we no longer branch on r.Method inside handlers.
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /readyz", s.handleReadyz)
	// Catch-all so unknown routes return our JSON error shape instead of
	// net/http's plain-text 404.
	//
	// Trade-off: because "/" matches every path, ServeMux's built-in 405
	// handling never kicks in, so a wrong method also yields 404. Acceptable
	// while the route table is tiny; revisit when /v1 routes land.
	mux.HandleFunc("/", s.handleNotFound)

	// Outermost first: every request gets an id before anything else runs, so
	// both the access log and the panic handler can report it.
	handler := chain(mux,
		requestID,
		logRequests(logger),
		recoverPanics(logger),
		withTimeout(10*time.Second),
	)

	s.http = &http.Server{
		Addr:    net.JoinHostPort("", cfg.HTTPPort),
		Handler: handler,
		// Timeouts stop slow or stalled clients from holding connections open
		// forever (a trivial way to exhaust a server otherwise).
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	return s
}

func (s *Server) handleNotFound(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusNotFound, "not_found", "route not found")
}

// Addr reports the address the server listens on.
func (s *Server) Addr() string { return s.http.Addr }

// Handler returns the fully wrapped handler. Exposed so tests can drive the
// routes with httptest without binding a real port.
func (s *Server) Handler() http.Handler { return s.http.Handler }

// Start blocks, serving requests until the server is shut down. A clean
// shutdown returns nil rather than http.ErrServerClosed.
func (s *Server) Start() error {
	if err := s.http.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Shutdown stops accepting new connections and waits for in-flight requests to
// finish, up to the context deadline.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.http.Shutdown(ctx)
}

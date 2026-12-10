package http

import (
	"context"
	"net/http"
	"time"
)

// handleHealthz is the LIVENESS probe: it answers 200 as long as the process is
// running. It deliberately checks no dependencies — if the database blips, we do
// not want an orchestrator to restart an otherwise healthy process.
func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleReadyz is the READINESS probe: it answers 200 only when the service can
// actually serve traffic, which means its dependencies are reachable. A load
// balancer uses this to decide whether to send requests here.
func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := s.pinger.Ping(ctx); err != nil {
		s.logger.Warn("readiness check failed",
			"request_id", RequestIDFromContext(r.Context()),
			"err", err,
		)
		writeError(w, http.StatusServiceUnavailable,
			"not_ready", "database is not reachable")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

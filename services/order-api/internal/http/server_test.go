package http_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/uca-spider/realtime-order-cdc/services/order-api/internal/config"
	apihttp "github.com/uca-spider/realtime-order-cdc/services/order-api/internal/http"
)

// stubPinger stands in for the database, which is exactly why the HTTP layer
// depends on an interface instead of the store.
type stubPinger struct{ err error }

func (p stubPinger) Ping(context.Context) error { return p.err }

func newServer(pinger apihttp.Pinger) *apihttp.Server {
	cfg := &config.Config{AppEnv: "test", HTTPPort: "8080"}
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	return apihttp.New(cfg, logger, pinger)
}

// do drives a request through the full middleware chain without binding a port.
func do(t *testing.T, srv *apihttp.Server, method, path string, header http.Header) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	for k, vals := range header {
		for _, v := range vals {
			req.Header.Add(k, v)
		}
	}
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	return rec
}

func TestHealthzIsAlwaysOK(t *testing.T) {
	// Liveness must not depend on the database: a broken DB still returns 200.
	srv := newServer(stubPinger{err: errors.New("database down")})

	rec := do(t, srv, http.MethodGet, "/healthz", nil)

	require.Equal(t, http.StatusOK, rec.Code)
	var body map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "ok", body["status"])
}

func TestReadyzOKWhenDatabaseReachable(t *testing.T) {
	srv := newServer(stubPinger{})

	rec := do(t, srv, http.MethodGet, "/readyz", nil)

	require.Equal(t, http.StatusOK, rec.Code)
	var body map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "ready", body["status"])
}

func TestReadyzUnavailableWhenDatabaseDown(t *testing.T) {
	srv := newServer(stubPinger{err: errors.New("connection refused")})

	rec := do(t, srv, http.MethodGet, "/readyz", nil)

	require.Equal(t, http.StatusServiceUnavailable, rec.Code)

	var body apihttp.ErrorResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "not_ready", body.Error.Code)
	require.NotEmpty(t, body.Error.Message)
}

func TestUnknownRouteUsesStandardErrorShape(t *testing.T) {
	srv := newServer(stubPinger{})

	rec := do(t, srv, http.MethodGet, "/nope", nil)

	require.Equal(t, http.StatusNotFound, rec.Code)
	require.Contains(t, rec.Header().Get("Content-Type"), "application/json")

	var body apihttp.ErrorResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "not_found", body.Error.Code)
}

func TestRequestIDIsGeneratedWhenAbsent(t *testing.T) {
	srv := newServer(stubPinger{})

	rec := do(t, srv, http.MethodGet, "/healthz", nil)

	require.NotEmpty(t, rec.Header().Get("X-Request-Id"))
}

func TestRequestIDFromCallerIsPreserved(t *testing.T) {
	// Reusing the caller's id is what keeps one trace readable across services.
	srv := newServer(stubPinger{})
	header := http.Header{"X-Request-Id": []string{"trace-abc-123"}}

	rec := do(t, srv, http.MethodGet, "/healthz", header)

	require.Equal(t, "trace-abc-123", rec.Header().Get("X-Request-Id"))
}

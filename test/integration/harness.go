// Package integration exercises the fully wired public HTTP surface in process.
package integration

import (
	"inferroute/internal/api"
	"inferroute/internal/api/middleware"
	"inferroute/internal/config"
	"inferroute/internal/gateway"
	"inferroute/internal/observability"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
)

// Harness owns an isolated gateway server and client for one test.
type Harness struct {
	Server *httptest.Server
	Client *http.Client
}

// NewHarness boots the complete Phase 1 public middleware and route chain.
func NewHarness(t *testing.T, configure func(*config.Config)) *Harness {
	t.Helper()
	cfg := config.Defaults()
	cfg.Env = "test"
	cfg.MaxBodyBytes = 256
	if configure != nil {
		configure(&cfg)
	}
	readiness := &observability.Readiness{}
	readiness.Set("config", observability.CheckOK)
	readiness.Set("registry", observability.CheckOK)
	var sequence atomic.Uint64
	ids := func() string { return "integration-request-" + strconv.FormatUint(sequence.Add(1), 10) }
	public := middleware.RequestIDMiddleware(cfg.TrustInboundRequestID, ids, slog.Default(),
		middleware.RecoverMiddleware(nil, slog.Default(), api.NewPublicRouter(readiness, &cfg, gateway.NewStaticModels())))
	server := httptest.NewServer(public)
	t.Cleanup(server.Close)
	return &Harness{Server: server, Client: server.Client()}
}

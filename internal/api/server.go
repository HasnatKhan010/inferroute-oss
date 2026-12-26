package api

import (
	"context"
	"errors"
	"fmt"
	"inferroute/internal/config"
	"inferroute/internal/observability"
	"log/slog"
	"net"
	"net/http"
	"sync/atomic"
	"time"
)

var (
	ErrListen          = errors.New("could not bind listener")
	ErrServe           = errors.New("HTTP listener stopped unexpectedly")
	ErrShutdownTimeout = errors.New("shutdown deadline exceeded; connections forced closed")
	ErrShutdown        = errors.New("HTTP shutdown failed")
	ErrFlush           = errors.New("shutdown flush failed")
	ErrAlreadyStarted  = errors.New("server can run only once")
)

// ServerDeps provides explicit handlers and process dependencies. Flush must
// honor its context; later usage/tracing implementations attach here in order.
type ServerDeps struct {
	Public    http.Handler
	Internal  http.Handler
	Readiness *observability.Readiness
	Logger    *slog.Logger
	Flush     func(context.Context) error
	Listen    func(context.Context, string, string) (net.Listener, error)
	// ShutdownContext is injected so deadline tests need no wall-clock sleeps.
	ShutdownContext func(context.Context, time.Duration) (context.Context, context.CancelFunc)
}

// Server owns both listeners and the drain sequence. Construct one per process.
type Server struct {
	public, internal *http.Server
	deps             ServerDeps
	grace            time.Duration
	running          atomic.Bool
	started          chan struct{}
}

// NewServer configures bounded HTTP transports without opening any sockets.
func NewServer(cfg *config.Config, deps ServerDeps) (*Server, error) {
	if cfg == nil {
		return nil, errors.New("server requires configuration")
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if deps.Public == nil || deps.Internal == nil || deps.Readiness == nil || deps.Logger == nil {
		return nil, errors.New("server requires both handlers, readiness and logger")
	}
	if deps.Listen == nil {
		listenConfig := &net.ListenConfig{}
		deps.Listen = listenConfig.Listen
	}
	if deps.ShutdownContext == nil {
		deps.ShutdownContext = context.WithTimeout
	}
	transport := func(addr, name string, handler http.Handler) *http.Server {
		return &http.Server{
			Addr: addr, Handler: handler,
			ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second,
			ReadTimeout: cfg.RequestTimeout, WriteTimeout: cfg.RequestTimeout,
			MaxHeaderBytes: cfg.MaxHeaderBytes,
			ErrorLog:       observability.ServerErrorLog(deps.Logger, name),
		}
	}
	return &Server{
		public: transport(cfg.HTTPAddr, "public", deps.Public), internal: transport(cfg.MetricsAddr, "internal", deps.Internal),
		deps: deps, grace: cfg.ShutdownTimeout, started: make(chan struct{}),
	}, nil
}

// Started closes after both sockets bind and the Serve goroutines are launched.
// A bind failure returns from Run without closing Started.
func (s *Server) Started() <-chan struct{} { return s.started }

// Run serves until process cancellation or a listener failure, then drains and
// flushes. Process cancellation intentionally does not cancel active requests.
func (s *Server) Run(ctx context.Context) error {
	if !s.running.CompareAndSwap(false, true) {
		return ErrAlreadyStarted
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	public, err := s.deps.Listen(ctx, "tcp", s.public.Addr)
	if err != nil {
		return fmt.Errorf("http_addr: %w", ErrListen)
	}
	internal, err := s.deps.Listen(ctx, "tcp", s.internal.Addr)
	if err != nil {
		// Nothing has been served; release the first socket on partial startup.
		closeErr := public.Close()
		if closeErr != nil {
			return errors.Join(fmt.Errorf("metrics_addr: %w", ErrListen), ErrShutdown)
		}
		return fmt.Errorf("metrics_addr: %w", ErrListen)
	}
	// This is a separate lifetime: SIGTERM starts draining, whereas this
	// cancellation happens only after drain or when force-closing connections.
	requestCtx, cancelRequests := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelRequests()
	s.public.BaseContext = func(net.Listener) context.Context { return requestCtx }
	s.internal.BaseContext = s.public.BaseContext
	served := make(chan error, 2)
	go func() { served <- s.public.Serve(public) }()
	go func() { served <- s.internal.Serve(internal) }()
	close(s.started)
	s.deps.Logger.InfoContext(ctx, "gateway starting",
		slog.String("public_addr", public.Addr().String()), slog.String("internal_addr", internal.Addr().String()))

	remaining := 2
	var runErr error
	select {
	case <-ctx.Done():
	case err := <-served:
		remaining--
		if err != nil {
			runErr = ErrServe
		}
	}
	s.deps.Readiness.Drain()
	// The signal context is canceled. One independent, bounded budget covers
	// both listeners and flushing, rather than resetting it for each stage.
	drainCtx, cancelDrain := s.deps.ShutdownContext(context.WithoutCancel(ctx), s.grace)
	defer cancelDrain()
	s.deps.Logger.InfoContext(drainCtx, "gateway stopping")
	shutdownErr := s.drain(drainCtx, cancelRequests)
	for range remaining {
		if err := <-served; !errors.Is(err, http.ErrServerClosed) {
			runErr = ErrServe
		}
	}
	if shutdownErr == nil && s.deps.Flush != nil {
		if err := s.deps.Flush(drainCtx); err != nil {
			shutdownErr = ErrFlush
			s.deps.Logger.ErrorContext(drainCtx, "shutdown flush failed")
		}
	}
	// A cooperative flush can return nil as its deadline expires. Do not
	// misreport that as a clean shutdown.
	if drainCtx.Err() != nil && !errors.Is(shutdownErr, ErrShutdownTimeout) {
		shutdownErr = errors.Join(shutdownErr, ErrShutdownTimeout)
		s.deps.Logger.ErrorContext(drainCtx, "shutdown deadline exceeded")
	}
	s.deps.Logger.InfoContext(drainCtx, "gateway stopped")
	return errors.Join(runErr, shutdownErr)
}

func (s *Server) drain(ctx context.Context, cancelRequests context.CancelFunc) error {
	results := make(chan error, 2)
	go func() { results <- s.public.Shutdown(ctx) }()
	go func() { results <- s.internal.Shutdown(ctx) }()
	first, second := <-results, <-results
	if first == nil && second == nil && ctx.Err() == nil {
		cancelRequests()
		return nil
	}
	// Close also covers active request bodies and long-running pprof handlers.
	publicErr, internalErr := s.public.Close(), s.internal.Close()
	cancelRequests()
	if ctx.Err() != nil {
		s.deps.Logger.ErrorContext(ctx, "shutdown deadline exceeded")
		return ErrShutdownTimeout
	}
	if publicErr != nil || internalErr != nil || first != nil || second != nil {
		return ErrShutdown
	}
	return nil
}

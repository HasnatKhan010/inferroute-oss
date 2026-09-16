package api

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"inferroute/internal/config"
	"inferroute/internal/gateway"
	"inferroute/internal/observability"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

func testDeps(t *testing.T) (ServerDeps, *lockedBuffer) {
	t.Helper()
	cfg := config.Defaults()
	output := &lockedBuffer{}
	logger, err := observability.New(&cfg, output, func() time.Time { return time.Unix(100, 0) })
	if err != nil {
		t.Fatal(err)
	}
	readiness := &observability.Readiness{}
	metrics, err := observability.NewMetrics(observability.BuildInfo{Version: "test-version", Commit: "test-commit", GoVersion: "test-go"}, time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}
	internal, err := NewInternalRouter(metrics, false)
	if err != nil {
		t.Fatal(err)
	}
	return ServerDeps{Public: NewPublicRouter(readiness, &cfg, gateway.NewStaticModels()), Internal: internal, Readiness: readiness, Logger: logger.Slog()}, output
}

type runningServer struct {
	server         *Server
	public, inside string
	output         *lockedBuffer
	cancel         context.CancelFunc
	done           chan error
	waited         bool
	err            error
}

func startServer(t *testing.T, configure func(*ServerDeps)) *runningServer {
	t.Helper()
	deps, output := testDeps(t)
	cfg := config.Defaults()
	listenConfig := &net.ListenConfig{}
	public, err := listenConfig.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	internal, err := listenConfig.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		if closeErr := public.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		t.Fatal(err)
	}
	deps.Listen = func(_ context.Context, _, addr string) (net.Listener, error) {
		if addr == cfg.HTTPAddr {
			return public, nil
		}
		return internal, nil
	}
	if configure != nil {
		configure(&deps)
	}
	server, err := NewServer(&cfg, deps)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &runningServer{server: server, public: public.Addr().String(), inside: internal.Addr().String(), output: output, cancel: cancel, done: make(chan error, 1)}
	go func() { r.done <- server.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		if !r.waited {
			if err := r.wait(t); err != nil {
				t.Error(err)
			}
		}
	})
	select {
	case <-server.Started():
	case err := <-r.done:
		r.waited = true
		t.Fatalf("startup failed: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("fixture server did not start")
	}
	return r
}

func (r *runningServer) wait(t *testing.T) error {
	t.Helper()
	if !r.waited {
		select {
		case r.err = <-r.done:
			r.waited = true
		case <-time.After(10 * time.Second):
			t.Fatal("server did not exit")
		}
	}
	return r.err
}

type responseResult struct {
	status int
	header http.Header
	body   string
	err    error
}

func getURL(url string) responseResult {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return responseResult{err: err}
	}
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		return responseResult{err: err}
	}
	body, readErr := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	closeErr := response.Body.Close()
	return responseResult{status: response.StatusCode, header: response.Header, body: string(body), err: errors.Join(readErr, closeErr)}
}

func TestListenerIsolationK08(t *testing.T) {
	t.Parallel()
	for _, profiling := range []bool{false, true} {
		name := "profiling disabled"
		if profiling {
			name = "profiling enabled"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := startServer(t, func(deps *ServerDeps) {
				metrics := deps.Internal
				var err error
				deps.Internal, err = NewInternalRouter(metrics, profiling)
				if err != nil {
					t.Fatal(err)
				}
			})
			for _, path := range []string{"/metrics", "/debug/pprof/", "/debug/pprof/goroutine", "/debug/pprof/cmdline"} {
				got := getURL("http://" + r.public + path)
				if got.err != nil || got.status != http.StatusNotFound {
					t.Fatalf("public %s = %+v", path, got)
				}
			}
			metrics := getURL("http://" + r.inside + "/metrics")
			if metrics.err != nil || metrics.status != http.StatusOK || !strings.HasPrefix(metrics.header.Get("Content-Type"), "text/plain") {
				t.Fatalf("metrics: %+v", metrics)
			}
			for _, metric := range []string{"go_goroutines", "process_cpu_seconds_total", "inferroute_build_info", "inferroute_start_time_seconds 100"} {
				if !strings.Contains(metrics.body, metric) {
					t.Errorf("missing process metric %s", metric)
				}
			}
			profile := getURL("http://" + r.inside + "/debug/pprof/")
			want := http.StatusNotFound
			if profiling {
				want = http.StatusOK
			}
			if profile.err != nil || profile.status != want {
				t.Fatalf("profiling: %+v", profile)
			}
			ready := getURL("http://" + r.public + "/ready")
			if ready.err != nil || ready.status != http.StatusServiceUnavailable || ready.body != "{\"status\":\"not_ready\",\"checks\":{}}\n" || ready.header.Get("Cache-Control") != noStore {
				t.Fatalf("bootstrap readiness: %+v", ready)
			}
			if got := getURL("http://" + r.inside + "/ready"); got.err != nil || got.status != http.StatusNotFound {
				t.Fatalf("internal readiness exposed: %+v", got)
			}
		})
	}
}

func TestGracefulDrainBothListenersL05(t *testing.T) {
	t.Parallel()
	enteredPublic, enteredInternal := make(chan struct{}), make(chan struct{})
	finishedPublic, finishedInternal := make(chan struct{}), make(chan struct{})
	release := make(chan struct{})
	releaseRequests := sync.OnceFunc(func() { close(release) })
	defer releaseRequests()
	draining := make(chan struct{})
	var flushed atomic.Bool
	hold := func(entered, finished chan struct{}) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			defer close(finished)
			close(entered)
			select {
			case <-release:
				_, err := io.WriteString(w, "completed\n")
				if err != nil {
					return
				}
			case <-r.Context().Done():
				// The response-body assertion detects premature cancellation.
			}
		}
	}
	r := startServer(t, func(deps *ServerDeps) {
		deps.Readiness.MarkReady()
		cfg := config.Defaults()
		public := http.NewServeMux()
		public.HandleFunc("GET /hold", hold(enteredPublic, finishedPublic))
		public.Handle("/", NewPublicRouter(deps.Readiness, &cfg, gateway.NewStaticModels()))
		deps.Public = public
		deps.Internal = hold(enteredInternal, finishedInternal)
		deps.ShutdownContext = func(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
			if d != 120*time.Second || deps.Readiness.Ready() {
				t.Error("drain order or budget incorrect")
			}
			close(draining)
			return context.WithCancel(ctx)
		}
		deps.Flush = func(ctx context.Context) error {
			select {
			case <-finishedPublic:
			default:
				return errors.New("flushed before public request finished")
			}
			select {
			case <-finishedInternal:
			default:
				return errors.New("flushed before internal request finished")
			}
			flushed.Store(true)
			return ctx.Err()
		}
	})
	if got := getURL("http://" + r.public + "/ready"); got.status != http.StatusOK || got.err != nil {
		t.Fatalf("ready: %+v", got)
	}
	responses := make(chan responseResult, 2)
	go func() { responses <- getURL("http://" + r.public + "/hold") }()
	go func() { responses <- getURL("http://" + r.inside + "/hold") }()
	for _, entered := range []chan struct{}{enteredPublic, enteredInternal} {
		select {
		case <-entered:
		case got := <-responses:
			t.Fatalf("held request returned before handler entry: status=%d, error=%v", got.status, got.err)
		}
	}
	r.cancel()
	<-draining
	recorder := httptest.NewRecorder()
	r.server.deps.Public.ServeHTTP(recorder, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/ready", nil))
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatal("readiness did not fail during drain")
	}
	releaseRequests()
	for range 2 {
		got := <-responses
		if got.err != nil || got.status != http.StatusOK || got.body != "completed\n" {
			t.Fatalf("in-flight request lost: %+v", got)
		}
	}
	if err := r.wait(t); err != nil {
		t.Fatal(err)
	}
	if !flushed.Load() {
		t.Fatal("flush hook was not called")
	}
	for _, addr := range []string{r.public, r.inside} {
		if got := getURL("http://" + addr + "/ready"); got.err == nil {
			t.Fatal("listener survived shutdown")
		}
	}
	if !strings.Contains(r.output.String(), "gateway stopped") || strings.Contains(r.output.String(), "shutdown deadline exceeded") {
		t.Fatal("incorrect lifecycle log")
	}
}

func TestShutdownDeadlineL06(t *testing.T) {
	t.Parallel()
	entered, canceled, draining := make(chan struct{}), make(chan struct{}), make(chan context.CancelFunc, 1)
	var flushed atomic.Bool
	r := startServer(t, func(deps *ServerDeps) {
		deps.Public = http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
			close(entered)
			<-req.Context().Done()
			close(canceled)
		})
		deps.ShutdownContext = func(ctx context.Context, _ time.Duration) (context.Context, context.CancelFunc) {
			drainCtx, cancel := context.WithCancel(ctx)
			draining <- cancel
			return drainCtx, cancel
		}
		deps.Flush = func(context.Context) error { flushed.Store(true); return nil }
	})
	response := make(chan responseResult, 1)
	go func() { response <- getURL("http://" + r.public + "/hold") }()
	select {
	case <-entered:
	case got := <-response:
		t.Fatalf("held request returned before handler entry: status=%d, error=%v", got.status, got.err)
	}
	r.cancel()
	expire := <-draining
	expire()
	if err := r.wait(t); !errors.Is(err, ErrShutdownTimeout) {
		t.Fatalf("forced shutdown = %v", err)
	}
	<-canceled
	if got := <-response; got.err == nil {
		t.Fatalf("forced request unexpectedly completed: %+v", got)
	}
	if flushed.Load() {
		t.Fatal("flush started after the budget expired")
	}
	if count := strings.Count(r.output.String(), `"msg":"shutdown deadline exceeded"`); count != 1 {
		t.Fatalf("deadline log count = %d", count)
	}
}

func TestStartupAndServeFailures(t *testing.T) {
	t.Parallel()
	t.Run("bind rollback", func(t *testing.T) {
		t.Parallel()
		deps, _ := testDeps(t)
		cfg := config.Defaults()
		var first net.Listener
		deps.Listen = func(ctx context.Context, network, addr string) (net.Listener, error) {
			if addr == cfg.MetricsAddr {
				return nil, errors.New("private-bind-canary")
			}
			var err error
			first, err = (&net.ListenConfig{}).Listen(ctx, network, "127.0.0.1:0")
			return first, err
		}
		server, err := NewServer(&cfg, deps)
		if err != nil {
			t.Fatal(err)
		}
		err = server.Run(context.Background())
		if !errors.Is(err, ErrListen) || !strings.Contains(err.Error(), "metrics_addr") || strings.Contains(err.Error(), "canary") {
			t.Fatalf("bind error = %v", err)
		}
		if got := getURL("http://" + first.Addr().String()); got.err == nil {
			t.Fatal("first listener leaked after second bind failed")
		}
		if err := server.Run(context.Background()); !errors.Is(err, ErrAlreadyStarted) {
			t.Fatal("server reused after startup attempt")
		}
	})
	t.Run("serve failure drains peer", func(t *testing.T) {
		t.Parallel()
		r := startServer(t, nil)
		if err := r.server.public.Close(); err != nil {
			t.Fatal(err)
		}
		if err := r.wait(t); !errors.Is(err, ErrServe) {
			t.Fatalf("serve failure = %v", err)
		}
		if got := getURL("http://" + r.inside + "/metrics"); got.err == nil {
			t.Fatal("peer listener survived failure")
		}
	})
	t.Run("flush failure", func(t *testing.T) {
		t.Parallel()
		r := startServer(t, func(deps *ServerDeps) {
			deps.Flush = func(context.Context) error { return errors.New("private-flush-canary") }
		})
		r.cancel()
		if err := r.wait(t); !errors.Is(err, ErrFlush) || strings.Contains(err.Error(), "canary") {
			t.Fatalf("flush failure = %v", err)
		}
		if strings.Contains(r.output.String(), "private-flush-canary") {
			t.Fatal("flush error leaked")
		}
	})
}

func TestPublicRouterNilReadiness(t *testing.T) {
	t.Parallel()
	recorder := httptest.NewRecorder()
	cfg := config.Defaults()
	NewPublicRouter(nil, &cfg, gateway.NewStaticModels()).ServeHTTP(recorder, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/ready", nil))
	if recorder.Code != http.StatusServiceUnavailable || recorder.Body.String() != "{\"status\":\"not_ready\",\"checks\":{}}\n" ||
		recorder.Header().Get("Content-Type") != jsonMediaType || recorder.Header().Get("Cache-Control") != noStore {
		t.Fatalf("nil readiness: status=%d headers=%v body=%s", recorder.Code, recorder.Header(), recorder.Body.String())
	}
	server := httptest.NewServer(NewPublicRouter(nil, &cfg, gateway.NewStaticModels()))
	defer server.Close()
	got := getURL(server.URL + "/ready")
	if got.err != nil || got.status != http.StatusServiceUnavailable || got.body != recorder.Body.String() ||
		got.header.Get("Content-Type") != recorder.Header().Get("Content-Type") || got.header.Get("Cache-Control") != recorder.Header().Get("Cache-Control") {
		t.Fatalf("live nil readiness: status=%d error=%v headers=%v body=%s", got.status, got.err, got.header, got.body)
	}
	t.Logf("live nil readiness: HTTP %d, Content-Type=%s, Cache-Control=%s, body=%s", got.status, got.header.Get("Content-Type"), got.header.Get("Cache-Control"), got.body)
}

func TestServerValidationAndTransportLimits(t *testing.T) {
	t.Parallel()
	deps, _ := testDeps(t)
	cfg := config.Defaults()
	if _, err := NewServer(nil, deps); err == nil {
		t.Fatal("nil config accepted")
	}
	if _, err := NewServer(&cfg, ServerDeps{}); err == nil {
		t.Fatal("nil dependencies accepted")
	}
	missingReadiness := deps
	missingReadiness.Readiness = nil
	if _, err := NewServer(&cfg, missingReadiness); err == nil {
		t.Fatal("nil readiness dependency accepted")
	}
	cfg.LogPrompts = true
	if _, err := NewServer(&cfg, deps); err == nil {
		t.Fatal("unsafe configuration accepted")
	}
	cfg.LogPrompts = false
	server, err := NewServer(&cfg, deps)
	if err != nil {
		t.Fatal(err)
	}
	for _, transport := range []*http.Server{server.public, server.internal} {
		if transport.ReadHeaderTimeout != 5*time.Second || transport.IdleTimeout != 60*time.Second ||
			transport.ReadTimeout != cfg.RequestTimeout || transport.WriteTimeout != cfg.RequestTimeout || transport.MaxHeaderBytes != 65536 || transport.Handler == nil || transport.ErrorLog == nil {
			t.Fatal("missing transport guard")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := server.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("pre-canceled start = %v", err)
	}
	if _, err := NewInternalRouter(nil, false); err == nil {
		t.Fatal("nil metrics handler accepted")
	}
}

func TestOversizedHeadersRejected(t *testing.T) {
	t.Parallel()
	r := startServer(t, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", r.public)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := conn.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()
	deadline, _ := ctx.Deadline()
	if deadlineErr := conn.SetDeadline(deadline); deadlineErr != nil {
		t.Fatal(deadlineErr)
	}
	if _, writeErr := io.WriteString(conn, "GET /ready HTTP/1.1\r\nHost: localhost\r\nX-Large: "+strings.Repeat("a", 80<<10)+"\r\nConnection: close\r\n\r\n"); writeErr != nil {
		t.Fatal(writeErr)
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(io.Discard, response.Body); err != nil {
		t.Error(err)
	}
	if err := response.Body.Close(); err != nil {
		t.Error(err)
	}
	if response.StatusCode != http.StatusRequestHeaderFieldsTooLarge {
		t.Fatalf("large header response = %s", response.Status)
	}
}

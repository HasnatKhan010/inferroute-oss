//go:build unix

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"inferroute/internal/config"
	"inferroute/internal/gateway"
	"inferroute/internal/observability"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"testing"
	"time"
)

const gracefulMode = "graceful"

// A real child process verifies Unix signals without sending them to the test
// runner. Windows does not support Process.Signal(SIGTERM); transport and manual
// deadline tests above run on both platforms.
func TestSIGTERMProcess(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{gracefulMode, "deadline"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			executable, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, executable, "-test.run=^TestSignalProcessHelper$", "--", mode, "ir013-child")
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			stdin, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = stdin.Close() }()
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			waited := false
			defer func() {
				if !waited {
					cancel()
					_ = cmd.Wait() //nolint:errcheck // Reap the child after an assertion failure; it was deliberately killed.
				}
			}()
			decoder := json.NewDecoder(stdout)
			var event struct {
				Message string `json:"msg"`
				Public  string `json:"public_addr"`
				Fixture string `json:"fixture"`
			}
			if err := decoder.Decode(&event); err != nil || event.Message != "gateway starting" || event.Public == "" {
				t.Fatalf("child startup: %+v, %v", event, err)
			}
			result := make(chan responseResult, 1)
			publicAddr := event.Public
			go func() { result <- getURL("http://" + publicAddr + "/hold") }()
			if err := decoder.Decode(&event); err != nil || event.Fixture != "entered" {
				t.Fatalf("child request entry: %+v, %v", event, err)
			}
			if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
				t.Fatal(err)
			}
			if mode == gracefulMode {
				if _, err := io.WriteString(stdin, "release"); err != nil {
					t.Fatal(err)
				}
			}
			remaining, readErr := io.ReadAll(io.MultiReader(decoder.Buffered(), stdout))
			waitErr := cmd.Wait()
			waited = true
			response := <-result
			if readErr != nil {
				t.Fatal(readErr)
			}
			if mode == gracefulMode {
				if waitErr != nil || response.err != nil || response.status != http.StatusOK || response.body != "completed\n" || !bytes.Contains(remaining, []byte(`"fixture":"flushed"`)) {
					t.Fatalf("graceful SIGTERM: exit=%v, response=%+v, stderr=%s, logs=%s", waitErr, response, stderr.String(), remaining)
				}
			} else {
				var exitErr *exec.ExitError
				if !errors.As(waitErr, &exitErr) || exitErr.ExitCode() != 2 || response.err == nil || !bytes.Contains(remaining, []byte("shutdown deadline exceeded")) {
					t.Fatalf("deadline SIGTERM: exit=%v, response=%+v, stderr=%s, logs=%s", waitErr, response, stderr.String(), remaining)
				}
			}
			t.Logf("SIGTERM %s: response status=%d, process exit=%d", mode, response.status, cmd.ProcessState.ExitCode())
		})
	}
}

func TestSignalProcessHelper(t *testing.T) {
	if len(os.Args) < 3 || os.Args[len(os.Args)-1] != "ir013-child" {
		return
	}
	mode := os.Args[len(os.Args)-2]
	cfg := config.Defaults()
	if mode == "deadline" {
		cfg.RequestTimeout, cfg.ShutdownTimeout = time.Second, time.Second
	}
	logger, err := observability.New(&cfg, os.Stdout, func() time.Time { return time.Unix(100, 0) })
	if err != nil {
		t.Fatal(err)
	}
	readiness := &observability.Readiness{}
	readiness.MarkReady()
	public := http.NewServeMux()
	public.Handle("/", NewPublicRouter(readiness, &cfg, gateway.NewStaticModels()))
	release := make(chan struct{})
	if mode == gracefulMode {
		// Stdin is a test control channel; production has no control endpoint.
		go func() {
			var p [7]byte
			_, _ = io.ReadFull(os.Stdin, p[:]) //nolint:errcheck // EOF also releases a fixture during parent cleanup.
			close(release)
		}()
	}
	public.HandleFunc("GET /hold", func(w http.ResponseWriter, req *http.Request) {
		if _, writeErr := fmt.Fprintln(os.Stdout, `{"fixture":"entered"}`); writeErr != nil {
			return
		}
		select {
		case <-release:
			if _, writeErr := io.WriteString(w, "completed\n"); writeErr != nil {
				return
			}
		case <-req.Context().Done():
		}
	})
	deps := ServerDeps{
		Public: public, Internal: http.NewServeMux(), Readiness: readiness, Logger: logger.Slog(),
		Listen: func(ctx context.Context, network, _ string) (net.Listener, error) {
			return (&net.ListenConfig{}).Listen(ctx, network, "127.0.0.1:0")
		},
		Flush: func(ctx context.Context) error {
			if readiness.Ready() {
				return errors.New("readiness survived shutdown")
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			_, writeErr := fmt.Fprintln(os.Stdout, `{"fixture":"flushed"}`)
			return writeErr
		},
	}
	server, err := NewServer(&cfg, deps)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	runErr := server.Run(ctx)
	stop()
	if runErr != nil {
		if !strings.Contains(runErr.Error(), "shutdown deadline exceeded") {
			t.Error(runErr)
		}
		os.Exit(2)
	}
	os.Exit(0)
}

//nolint:goconst // CLI contract tests retain literal public flags instead of sharing implementation constants.
package main

import (
	"bytes"
	"context"
	"errors"
	"inferroute/internal/api"
	"inferroute/internal/config"
	"net"
	"strings"
	"testing"
)

func TestRun_Version_PrintsBuildInfoAndSucceeds(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	if err := run([]string{"-version"}, &stdout, &stderr); err != nil {
		t.Fatalf("run(-version) = %v, want nil", err)
	}

	got := stdout.String()
	for _, want := range []string{"inferroute", version, commit, buildDate} {
		if !strings.Contains(got, want) {
			t.Errorf("version output %q does not contain %q", got, want)
		}
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
}

func TestRun_Serve_ReportsBindFailure(t *testing.T) {
	t.Parallel()

	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := listener.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	var stdout, stderr bytes.Buffer
	err = runWithConfig(context.Background(), []string{"-http-addr=" + listener.Addr().String()}, &stdout, &stderr, noEnvironment())

	if !errors.Is(err, api.ErrListen) {
		t.Fatalf("run = %v, want ErrListen", err)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
}

func noEnvironment() config.Options {
	return config.Options{LookupEnv: func(string) (string, bool) { return "", false }}
}

func TestRunConfiguration(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, want string
		args       []string
		wantErr    bool
	}{
		{"check defaults", "configuration valid\n", []string{"-check-config"}, false},
		{"help", "Usage: gateway", []string{"-help"}, false},
		{"invalid", "", []string{"-check-config", "-request-timeout=secret-canary"}, true},
		{"unsafe", "", []string{"-env=production", "-enable-fake-provider"}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			err := runWithConfig(context.Background(), tt.args, &stdout, &stderr, noEnvironment())
			if (err != nil) != tt.wantErr || !strings.Contains(stdout.String(), tt.want) || stderr.Len() != 0 {
				t.Fatalf("run = %v, stdout %q, stderr %q", err, stdout.String(), stderr.String())
			}
			if err != nil && strings.Contains(err.Error(), "secret-canary") {
				t.Fatal("raw argument leaked")
			}
		})
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("output unavailable") }

func TestRunOutputFailures(t *testing.T) {
	t.Parallel()
	for _, arg := range []string{"-version", "-help", "-check-config"} {
		if err := runWithConfig(context.Background(), []string{arg}, brokenWriter{}, brokenWriter{}, noEnvironment()); err == nil {
			t.Fatalf("%s ignored output failure", arg)
		}
	}
}

func TestRun_Args_RejectsBadInput(t *testing.T) {
	t.Parallel()

	tests := map[string][]string{
		"unknown_flag":         {"-nope"},
		"positional_argument":  {"serve"},
		"argument_after_flags": {"-version", "extra"},
	}

	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr bytes.Buffer
			if err := run(args, &stdout, &stderr); err == nil {
				t.Fatalf("run(%q) = nil, want an error", args)
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout = %q, want empty", stdout.String())
			}
		})
	}
}

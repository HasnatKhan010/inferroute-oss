//nolint:goconst // Contract test tables keep literal inputs and expected field names independent of implementation constants.
package config

import (
	"context"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"
)

func isolated(env map[string]string, args ...string) Options {
	return Options{Args: args, LookupEnv: func(key string) (string, bool) {
		value, ok := env[key]
		return value, ok
	}}
}

func withYAML(text string, env map[string]string, args ...string) Options {
	opts := isolated(env, append([]string{"-config", "fixture.yaml"}, args...)...)
	opts.OpenFile = func(context.Context, string) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(text)), nil
	}
	return opts
}

func requireField(t *testing.T, err error, fieldName, constraint string) {
	t.Helper()
	var validation *ValidationError
	if !errors.As(err, &validation) || validation.Field != fieldName || !strings.Contains(validation.Constraint, constraint) {
		t.Fatalf("error = %v, want field %q and constraint %q", err, fieldName, constraint)
	}
}

func TestLoadDefaultsL01(t *testing.T) {
	t.Parallel()
	got, err := Load(context.Background(), isolated(nil))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Config, Defaults()) || got.CheckConfig || got.Version || got.Help {
		t.Fatalf("unexpected defaults: %+v", got)
	}
}

func TestLoadPrecedence(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		opts Options
		want string
	}{
		{"default", isolated(nil), "info"},
		{"file", withYAML("log_level: debug", nil), "debug"},
		{"environment", withYAML("log_level: debug", map[string]string{"INFERROUTE_LOG_LEVEL": "warn"}), "warn"},
		{"flag", withYAML("log_level: debug", map[string]string{"INFERROUTE_LOG_LEVEL": "warn"}, "--log-level=error"), "error"},
		{"last flag", isolated(nil, "-log-level=debug", "-log-level", "warn"), "warn"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := Load(context.Background(), tt.opts)
			if err != nil || got.Config.LogLevel != tt.want {
				t.Fatalf("Load = %v, %v; want %s", got, err, tt.want)
			}
		})
	}
}

func TestAllFieldsAcrossSources(t *testing.T) {
	t.Parallel()
	values := map[string]string{
		"env": "test", "log_level": "debug", "log_format": "text",
		"http_addr": "127.0.0.1:8081", "metrics_addr": "[::1]:9465",
		"request_timeout": "2m", "shutdown_timeout": "3m",
		"max_body_bytes": "8192", "max_header_bytes": "4096", "max_messages": "8",
		"max_tools": "4", "max_json_depth": "12", "trust_inbound_request_id": "true",
		"cors_allowed_origins": "https://example.com,http://localhost:3000",
		"enable_fake_provider": "true", "allow_insecure_provider_urls": "true",
		"provider_url_allowlist": "localhost,127.0.0.1,::1,api.example.com",
		"enable_pprof":           "true", "pprof_acknowledge_risk": "true", "assume_tls_terminated": "true",
		"log_prompts": "false", "unsafe_allow_prompt_logging": "false",
	}
	env := make(map[string]string)
	var args []string
	var file strings.Builder
	for key, value := range values {
		env[envName(key)] = value
		args = append(args, "--"+strings.ReplaceAll(key, "_", "-")+"="+value)
		file.WriteString(key + ": '" + value + "'\n")
	}
	fromFile, err := Load(context.Background(), withYAML(file.String(), nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, opts := range []Options{isolated(env), isolated(nil, args...)} {
		got, err := Load(context.Background(), opts)
		if err != nil || !reflect.DeepEqual(got.Config, fromFile.Config) {
			t.Fatalf("source mismatch: %+v, %v", got, err)
		}
	}
	if fromFile.Config.Env != "test" || !fromFile.Config.EnablePprof ||
		fromFile.Config.ShutdownTimeout != 3*time.Minute || fromFile.Config.MaxBodyBytes != 8192 ||
		len(fromFile.Config.ProviderURLAllowlist) != 4 || len(fromFile.Config.CORSAllowedOrigins) != 2 {
		t.Fatalf("settings were not applied: %+v", fromFile.Config)
	}
}

func TestInvalidValuesL02(t *testing.T) {
	t.Parallel()
	tests := []struct{ field, value, constraint string }{
		{"env", "staging", "one of"},
		{"log_level", "trace", "one of"},
		{"log_format", "xml", "one of"},
		{"http_addr", "http://localhost", "host:port"},
		{"metrics_addr", ":8080", "differ"},
		{"request_timeout", "0s", "positive"},
		{"shutdown_timeout", "30s", "at least"},
		{"max_body_bytes", "-1", "positive"},
		{"max_header_bytes", "0", "positive"},
		{"max_messages", "many", "positive"},
		{"max_tools", "999999999999999999999999", "positive"},
		{"max_json_depth", "-2", "positive"},
		{"trust_inbound_request_id", "yes", "true or false"},
		{"cors_allowed_origins", "https://example.com/path", "origins"},
		{"enable_fake_provider", "1", "true or false"},
		{"allow_insecure_provider_urls", "TRUE", "true or false"},
		{"provider_url_allowlist", "https://example.com", "exact hostnames"},
		{"enable_pprof", "yes", "true or false"},
		{"pprof_acknowledge_risk", "1", "true or false"},
		{"assume_tls_terminated", "", "true or false"},
		{"log_prompts", "true", "forbidden"},
		{"unsafe_allow_prompt_logging", "true", "forbidden"},
	}
	for _, tt := range tests {
		t.Run(tt.field, func(t *testing.T) {
			t.Parallel()
			for _, opts := range []Options{
				isolated(map[string]string{envName(tt.field): tt.value}),
				isolated(nil, "-"+strings.ReplaceAll(tt.field, "_", "-")+"="+tt.value),
				withYAML(tt.field+": '"+tt.value+"'", nil),
			} {
				_, err := Load(context.Background(), opts)
				requireField(t, err, tt.field, tt.constraint)
			}
		})
	}
}

func TestMalformedYAMLDoesNotEchoInput(t *testing.T) {
	t.Parallel()
	const canary = "sensitive-input-canary"
	tests := []struct{ input, field, constraint string }{
		{"", "config_file", "mapping"},
		{"[" + canary, "config_file", "mapping"},
		{"- " + canary, "config_file", "flat"},
		{"&root {}", "config_file", "flat"},
		{"{}\n---\n{}", "config_file", "one YAML"},
		{canary + ": 1", "config_file", "unknown"},
		{"api_key_pepper: " + canary, "config_file", "non-secret"},
		{"ip_pepper_file: " + canary, "config_file", "non-secret"},
		{"log_level: debug\nlog_level: error", "log_level", "once"},
		{"log_level: null", "log_level", "scalar"},
		{"log_level: [debug]", "log_level", "scalar"},
		{"log_level: {nested: debug}", "log_level", "scalar"},
		{"log_level: &level debug", "log_level", "anchors"},
		{"log_level: *missing", "config_file", "mapping"},
		{"log_level: !private " + canary, "log_level", "scalar"},
		{"log_level: true", "log_level", "string"},
		{"max_body_bytes: 1.5", "max_body_bytes", "scalar"},
		{"<<: {}", "config_file", "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()
			_, err := Load(context.Background(), withYAML(tt.input, nil))
			requireField(t, err, tt.field, tt.constraint)
			if strings.Contains(err.Error(), canary) {
				t.Fatal("input leaked in error")
			}
		})
	}
}

func TestArguments(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"serve"}, {"-"}, {"--", "extra"}, {"-secret-canary"}, {"-api-key-pepper=secret-canary"}, {"-version=maybe"}, {"-http-addr"}, {"-config", "-version"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			t.Parallel()
			_, err := Load(context.Background(), isolated(nil, args...))
			if err == nil || strings.Contains(err.Error(), "secret-canary") {
				t.Fatalf("expected sanitized argument failure, got %v", err)
			}
		})
	}
	for _, arg := range []string{"-version", "--help", "-h"} {
		got, err := Load(context.Background(), Options{Args: []string{arg}, LookupEnv: func(string) (string, bool) {
			t.Fatal("informational command must not load configuration")
			return "", false
		}})
		if err != nil || (!got.Version && !got.Help) {
			t.Fatalf("informational mode = %v, %v", got, err)
		}
	}
	got, err := Load(context.Background(), isolated(nil, "-check-config", "-version=false", "-enable-pprof", "--"))
	if err != nil || !got.CheckConfig || !got.Config.EnablePprof {
		t.Fatalf("boolean flags = %v, %v", got, err)
	}
}

func TestConfigSelectionAndRealFile(t *testing.T) {
	t.Parallel()
	env := map[string]string{"INFERROUTE_CONFIG_FILE": "does-not-exist"}
	got, err := Load(context.Background(), isolated(env, "-config", "testdata/development.yaml"))
	if err != nil || got.Config.HTTPAddr != "127.0.0.1:8181" {
		t.Fatalf("file selection = %v, %v", got, err)
	}
	env["INFERROUTE_CONFIG_FILE"] = "testdata/development.yaml"
	if _, err := Load(context.Background(), isolated(env)); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", "does-not-exist"} {
		_, err := Load(context.Background(), isolated(map[string]string{"INFERROUTE_CONFIG_FILE": path}))
		requireField(t, err, "config_file", "readable")
	}
}

type failingReadCloser struct {
	reader   io.Reader
	closeErr error
	closed   bool
}

func (r *failingReadCloser) Read(p []byte) (int, error) { return r.reader.Read(p) }
func (r *failingReadCloser) Close() error {
	r.closed = true
	return r.closeErr
}

type errorReader struct{}

func (errorReader) Read([]byte) (int, error) { return 0, errors.New("sensitive-read-error") }

func TestFileLimitsAndFailures(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, content, constraint string
		reader                    io.Reader
		closeErr                  error
	}{
		{name: "oversize", content: strings.Repeat(" ", configFileLimit+1), constraint: "size limit"},
		{name: "read error", reader: errorReader{}, constraint: "readable"},
		{name: "close error", content: "{}", closeErr: errors.New("sensitive-close-error"), constraint: "close"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := &failingReadCloser{reader: tt.reader, closeErr: tt.closeErr}
			if r.reader == nil {
				r.reader = strings.NewReader(tt.content)
			}
			opts := isolated(nil, "-config=fixture")
			opts.OpenFile = func(context.Context, string) (io.ReadCloser, error) { return r, nil }
			_, err := Load(context.Background(), opts)
			requireField(t, err, "config_file", tt.constraint)
			if !r.closed || strings.Contains(err.Error(), "sensitive") {
				t.Fatal("file was not closed or error leaked")
			}
		})
	}
	_, err := Load(context.Background(), withYAML("{}"+strings.Repeat(" ", configFileLimit-2), nil))
	if err != nil {
		t.Fatalf("file exactly at limit: %v", err)
	}
}

func TestLoadCancellation(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, opts := range []Options{isolated(nil), isolated(nil, "-config=not-opened")} {
		_, err := Load(ctx, opts)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancellation = %v", err)
		}
	}
	if _, err := openFile(ctx, "not-opened"); !errors.Is(err, context.Canceled) {
		t.Fatalf("open cancellation = %v", err)
	}
}

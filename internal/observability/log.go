// Package observability owns structured logging and, in later tasks, metrics and tracing.
package observability

import (
	"context"
	"errors"
	"inferroute/internal/config"
	"io"
	"log/slog"
	"sync"
	"time"
)

const completionMessage = "request completed"

// Logger owns the output and clock used by request-scoped loggers.
type Logger struct {
	base *slog.Logger
	now  func() time.Time
}

// New constructs a logger without installing global state. Config is validated
// here as well so direct callers cannot bypass production content-logging guards.
func New(cfg *config.Config, out io.Writer, now func() time.Time) (*Logger, error) {
	if cfg == nil {
		return nil, errors.New("logger requires configuration")
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if out == nil || now == nil {
		return nil, errors.New("logger requires an output writer and clock")
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.LogLevel)); err != nil {
		return nil, errors.New("log_level: unsupported logging level")
	}
	opts := &slog.HandlerOptions{Level: level}
	var handler slog.Handler
	if cfg.LogFormat == "text" {
		handler = slog.NewTextHandler(out, opts)
	} else {
		handler = slog.NewJSONHandler(out, opts)
	}
	return &Logger{base: slog.New(&redactingHandler{next: handler, now: now}), now: now}, nil
}

// Slog returns the process logger. Request handlers use FromContext instead.
func (l *Logger) Slog() *slog.Logger { return l.base }

type loggerKey struct{}

// FromContext returns the request logger, without a global fallback that would
// silently lose request correlation.
func FromContext(ctx context.Context) (*slog.Logger, bool) {
	logger, ok := ctx.Value(loggerKey{}).(*slog.Logger)
	return logger, ok
}

// WithRequestID binds the canonical request logger to ctx for middleware-owned requests.
func WithRequestID(ctx context.Context, logger *slog.Logger, requestID string) context.Context {
	return context.WithValue(ctx, loggerKey{}, logger.With(slog.String("request_id", requestID)))
}

// RequestLog owns the single completion emission for a request. It may be
// completed concurrently or from multiple cleanup paths; only the first writes.
type RequestLog struct {
	logger *slog.Logger
	now    func() time.Time
	start  time.Time
	once   sync.Once
	err    error
}

// StartRequest binds an already validated/generated request ID. Its producer is
// IR-014; accepting raw inbound header values here is not a substitute for it.
func (l *Logger) StartRequest(ctx context.Context, requestID string) (context.Context, *RequestLog, error) {
	if requestID == "" {
		return nil, nil, errors.New("request_id: required for request logging")
	}
	logger := l.base.With(slog.String("request_id", requestID))
	return context.WithValue(ctx, loggerKey{}, logger), &RequestLog{
		logger: logger, now: l.now, start: l.now(),
	}, nil
}

// RequestFields is safe metadata supplied by the request owner. Strings must be
// validated identifiers/registry values, never raw headers, body or upstream text.
// Nil measurements mean unavailable, not a fabricated zero.
type RequestFields struct {
	TraceID           string
	Route             string
	Status            int
	APIKeyID          string
	UserID            string
	Model             string
	Provider          string
	UpstreamModel     string
	Strategy          string
	Attempts          int
	Stream            bool
	Cache             string
	PromptTokens      *int64
	CompletionTokens  *int64
	UsageSource       string
	CostUSD           *float64
	GatewayOverheadMS *int64
	ClientIPHash      string
	ErrorKind         string
	ErrorCode         string
}

// Complete emits exactly one INFO record regardless of the ordinary threshold.
// A failed write is returned to the owner; retrying could produce duplicate logs.
func (r *RequestLog) Complete(ctx context.Context, fields RequestFields) error { //nolint:gocritic // Snapshot the request metadata before entering the once-only emission.
	r.once.Do(func() {
		end := r.now()
		record := slog.NewRecord(end, slog.LevelInfo, completionMessage, 0)
		record.AddAttrs(fields.attrs()...)
		record.AddAttrs(slog.Int64("duration_ms", max(0, end.Sub(r.start).Milliseconds())))
		if err := r.logger.Handler().Handle(ctx, record); err != nil {
			// Writer errors can carry file paths or other private sink details.
			r.err = errors.New("request log output unavailable")
		}
	})
	return r.err
}

func (f *RequestFields) attrs() []slog.Attr {
	outcome := "success"
	switch {
	case f.ErrorCode == "no_provider_available":
		outcome = "no_provider"
	case f.Status >= 500:
		outcome = "internal_error"
	case f.Status >= 400:
		outcome = "client_error"
	}
	attrs := []slog.Attr{
		slog.String("trace_id", f.TraceID), slog.String("route", f.Route), slog.Int("status", f.Status),
		slog.String("api_key_id", f.APIKeyID), slog.String("user_id", f.UserID),
		slog.String("model", f.Model), slog.String("provider", f.Provider), slog.String("upstream_model", f.UpstreamModel),
		slog.String("strategy", f.Strategy), slog.Int("attempts", f.Attempts), slog.String("outcome", outcome),
		slog.Bool("stream", f.Stream), slog.String("cache", f.Cache),
		nullableInt("prompt_tokens", f.PromptTokens), nullableInt("completion_tokens", f.CompletionTokens),
		slog.String("usage_source", f.UsageSource), nullableFloat("cost_usd", f.CostUSD),
		nullableInt("gateway_overhead_ms", f.GatewayOverheadMS), slog.String("client_ip_hash", f.ClientIPHash),
	}
	if f.ErrorKind != "" || f.ErrorCode != "" {
		attrs = append(attrs, slog.String("error_kind", f.ErrorKind), slog.String("error_code", f.ErrorCode),
			slog.String("error_message", "request failed"))
	}
	return attrs
}

func nullableInt(name string, value *int64) slog.Attr {
	if value == nil {
		return slog.Any(name, nil)
	}
	return slog.Int64(name, *value)
}

func nullableFloat(name string, value *float64) slog.Attr {
	if value == nil {
		return slog.Any(name, nil)
	}
	return slog.Float64(name, *value)
}

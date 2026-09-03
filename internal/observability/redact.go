package observability

import (
	"context"
	"log/slog"
	"strings"
	"time"
)

const redactedValue = "[REDACTED]"

type redactingHandler struct {
	next slog.Handler
	now  func() time.Time
}

func (h *redactingHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *redactingHandler) Handle(ctx context.Context, record slog.Record) error { //nolint:gocritic // slog.Handler requires a value record; changing the signature would break the interface.
	msg := redactedValue
	if safeMessage(record.Message) {
		msg = record.Message
	}
	// Rebuild rather than mutate: slog records may share backing storage.
	clean := slog.NewRecord(h.now(), record.Level, msg, 0)
	record.Attrs(func(attr slog.Attr) bool {
		clean.AddAttrs(redactAttr(attr))
		return true
	})
	return h.next.Handle(ctx, clean)
}

func (h *redactingHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	clean := make([]slog.Attr, len(attrs))
	for i, attr := range attrs {
		clean[i] = redactAttr(attr)
	}
	return &redactingHandler{next: h.next.WithAttrs(clean), now: h.now}
}

func (h *redactingHandler) WithGroup(name string) slog.Handler {
	if name != "" && !safeKey(name) {
		name = redactedValue
	}
	return &redactingHandler{next: h.next.WithGroup(name), now: h.now}
}

func safeMessage(msg string) bool {
	switch msg {
	case completionMessage, "gateway starting", "gateway ready", "gateway stopping",
		"gateway stopped", "shutdown deadline exceeded", "shutdown flush failed", "panic recovered",
		"HTTP server error", "TLS termination not acknowledged":
		return true
	default:
		return false
	}
}

func safeKey(key string) bool {
	switch key {
	case "request_id", "trace_id", "span_id", "attempt_id", "route", "status", "api_key_id", "user_id",
		"listener", "public_addr", "internal_addr",
		"model", "provider", "upstream_model", "strategy", "attempts", "outcome", "stream", "cache",
		"prompt_tokens", "completion_tokens", "usage_source", "cost_usd", "duration_ms",
		"gateway_overhead_ms", "client_ip_hash", "error_kind", "error_code", "error_message", "attempt_summary":
		return true
	default:
		return false
	}
}

func redactAttr(attr slog.Attr) slog.Attr {
	if attr.Equal(slog.Attr{}) {
		return attr
	}
	if !safeKey(attr.Key) {
		// Attribute names can also be attacker-controlled; do not echo them.
		return slog.String(redactedValue, redactedValue)
	}
	// Do not execute arbitrary LogValuer methods: an object may resolve itself
	// into content-bearing text. Secret and all other objects redact directly.
	value := attr.Value
	if attr.Key == "error_message" && (value.Kind() != slog.KindString || value.String() != "request failed") {
		return slog.String(attr.Key, redactedValue)
	}
	switch value.Kind() {
	case slog.KindString:
		return slog.String(attr.Key, boundedString(value.String()))
	case slog.KindBool, slog.KindInt64, slog.KindUint64, slog.KindFloat64, slog.KindDuration, slog.KindTime:
		return slog.Attr{Key: attr.Key, Value: value}
	case slog.KindGroup:
		group := value.Group()
		clean := make([]slog.Attr, len(group))
		for i, child := range group {
			clean[i] = redactAttr(child)
		}
		return slog.Attr{Key: attr.Key, Value: slog.GroupValue(clean...)}
	case slog.KindAny:
		if value.Any() == nil {
			return slog.Any(attr.Key, nil)
		}
	}
	// No arbitrary Stringer, error, map or struct reaches the encoder.
	return slog.String(attr.Key, redactedValue)
}

func boundedString(value string) string {
	const limit = 512
	return strings.ToValidUTF8(value[:min(len(value), limit)], "")
}

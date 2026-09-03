package observability

import (
	"bytes"
	"context"
	"errors"
	"inferroute/internal/config"
	"log/slog"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

type panicValue struct{}

func (panicValue) LogValue() slog.Value { panic("private-panic-canary") }

type contentValue struct{}

func (contentValue) LogValue() slog.Value { return slog.StringValue("private-panic-canary") }

func TestRedactionAllAttributePaths(t *testing.T) {
	t.Parallel()
	const canary = "private-panic-canary"
	for _, format := range []string{"json", "text"} {
		var output bytes.Buffer
		logger := newTestLogger(t, &output, "debug", format)
		ctx := context.Background()
		attrs := []slog.Attr{
			slog.String(canary, canary), slog.String("Authorization", canary),
			slog.Any("error_message", errors.New(canary)), slog.String("error_message", canary),
			slog.Any("model", map[string]string{"body": canary}),
			slog.Any("provider", config.NewSecret(canary)), slog.Any("upstream_model", panicValue{}),
			slog.Any("model", contentValue{}),
			slog.Group("attempt_summary", slog.String("provider", "fixture"), slog.String("body", canary)),
			slog.Group("body", slog.String("provider", canary)),
		}
		logger.Slog().LogAttrs(ctx, slog.LevelDebug, canary, attrs...)
		bound := slog.New(logger.Slog().Handler().WithAttrs(attrs))
		bound.WarnContext(ctx, "gateway stopping")
		bound.WithGroup(canary).WarnContext(ctx, "gateway stopped", slog.Any("provider", config.NewSecret(canary)))
		bound.WithGroup("attempt_summary").WithGroup("").DebugContext(ctx, "panic recovered", slog.String("provider", "fixture"))
		if strings.Contains(output.String(), canary) || !strings.Contains(output.String(), "[REDACTED]") || !strings.Contains(output.String(), "fixture") {
			t.Fatalf("redaction contract failed in %s format", format)
		}
	}
}

func TestSafeAttributeKindsAndStringBounds(t *testing.T) {
	t.Parallel()
	for _, attr := range []slog.Attr{
		slog.Bool("stream", true), slog.Int("status", 200), slog.Uint64("attempts", 2),
		slog.Float64("cost_usd", 1), slog.Duration("duration_ms", time.Second),
		slog.Time("duration_ms", fixedTime()), slog.Any("cost_usd", nil),
		slog.String("error_message", "request failed"),
		{},
	} {
		if !redactAttr(attr).Equal(attr) {
			t.Fatalf("safe value changed for %s", attr.Key)
		}
	}
	for _, value := range []string{strings.Repeat("x", 600), strings.Repeat("€", 200), "safe\xffsuffix", "short"} {
		got := redactAttr(slog.String("model", value)).Value.String()
		if len(got) > 512 || !utf8.ValidString(got) {
			t.Fatal("metadata string was not bounded to valid UTF-8")
		}
	}
}

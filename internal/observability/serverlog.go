package observability

import (
	"context"
	"log"
	"log/slog"
)

// ServerErrorLog adapts net/http diagnostics without forwarding panic values,
// stack traces or arbitrary request-derived text from the standard logger.
func ServerErrorLog(logger *slog.Logger, listener string) *log.Logger {
	return log.New(serverLogWriter{logger: logger.With(slog.String("listener", listener))}, "", 0)
}

type serverLogWriter struct{ logger *slog.Logger }

func (w serverLogWriter) Write(p []byte) (int, error) {
	w.logger.ErrorContext(context.Background(), "HTTP server error")
	return len(p), nil
}

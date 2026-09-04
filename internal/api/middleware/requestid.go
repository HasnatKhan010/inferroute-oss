// Package middleware contains the public HTTP middleware chain.
package middleware

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"inferroute/internal/observability"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"sync/atomic"
	"time"
)

const requestIDHeader = "X-Request-Id"

var validRequestID = regexp.MustCompile(`^[A-Za-z0-9_.:-]{8,64}$`)

type requestIDKey struct{}

// RequestID returns the validated/generated request ID associated with a request.
func RequestID(ctx context.Context) string {
	id, ok := ctx.Value(requestIDKey{}).(string)
	if !ok {
		return ""
	}
	return id
}

// RequestIDMiddleware generates or adopts a request ID and echoes it on every response.
func RequestIDMiddleware(trust bool, generate func() string, logger *slog.Logger, next http.Handler) http.Handler {
	if generate == nil {
		generate = UUIDv7(time.Now, rand.Reader) //nolint:forbidigo // Composition fallback; production wiring injects the clock.
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(requestIDHeader)
		if !trust || !validRequestID.MatchString(id) {
			id = generate()
		}
		ctx := context.WithValue(r.Context(), requestIDKey{}, id)
		if logger != nil {
			ctx = observability.WithRequestID(ctx, logger, id)
		}
		w.Header().Set(requestIDHeader, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

var fallbackSequence atomic.Uint32 //nolint:gochecknoglobals // Process-local monotonic fallback for unavailable OS entropy.

// UUIDv7 returns an injected-clock, injected-entropy UUIDv7 generator.
// Correlation IDs are not credentials; if the OS entropy source fails, the
// monotonic fallback preserves the UUIDv7 shape and uniqueness for the process.
func UUIDv7(now func() time.Time, entropy io.Reader) func() string {
	return func() string {
		var random [10]byte
		if _, err := io.ReadFull(entropy, random[:]); err != nil {
			binary.BigEndian.PutUint32(random[:4], fallbackSequence.Add(1))
		}
		milliseconds := uint64(now().UnixMilli()) & ((uint64(1) << 48) - 1)
		var uuid [16]byte
		binary.BigEndian.PutUint64(uuid[0:8], milliseconds<<16|uint64(random[0])<<8|uint64(random[1]))
		copy(uuid[8:], random[2:])
		uuid[6] = uuid[6]&0x0f | 0x70
		uuid[8] = uuid[8]&0x3f | 0x80
		return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", binary.BigEndian.Uint32(uuid[0:4]), binary.BigEndian.Uint16(uuid[4:6]), binary.BigEndian.Uint16(uuid[6:8]), binary.BigEndian.Uint16(uuid[8:10]), uint64(uuid[10])<<40|uint64(uuid[11])<<32|uint64(uuid[12])<<24|uint64(uuid[13])<<16|uint64(uuid[14])<<8|uint64(uuid[15]))
	}
}

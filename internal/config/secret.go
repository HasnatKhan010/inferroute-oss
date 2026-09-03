package config

import (
	"fmt"
	"io"
	"log/slog"
)

const redacted = "[REDACTED]"

// Secret prevents accidental disclosure through formatting and serialization.
// It does not erase memory or protect a value deliberately extracted with Reveal.
type Secret struct{ value string }

// NewSecret wraps a value without exposing it to generic printers.
func NewSecret(value string) Secret { return Secret{value: value} }

// Reveal returns the value for the component that consumes the credential.
func (s Secret) Reveal() string { return s.value }

func (Secret) String() string { return redacted }

// Format also covers %#v, %x and other verbs that can bypass String methods.
func (Secret) Format(state fmt.State, _ rune) {
	// Formatting cannot return an error; fmt owns the destination writer.
	_, _ = io.WriteString(state, redacted) //nolint:errcheck // fmt.Formatter cannot return errors; fmt owns this writer.
}

// LogValue protects both text and JSON slog handlers.
func (Secret) LogValue() slog.Value { return slog.StringValue(redacted) }

// MarshalJSON never serializes the underlying credential.
func (Secret) MarshalJSON() ([]byte, error) { return []byte(`"[REDACTED]"`), nil }

// MarshalText protects text encoders such as YAML.
func (Secret) MarshalText() ([]byte, error) { return []byte(redacted), nil }

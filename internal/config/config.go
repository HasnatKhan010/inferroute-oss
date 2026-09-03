// Package config is the sole source of runtime settings and environment access.
// It validates before a logger exists and never includes input values in errors.
package config

import "time"

const (
	production = "production"
	jsonFormat = "json"
	trueValue  = "true"
	falseValue = "false"
)

// Config contains the settings implemented during Phase 1. Provider construction,
// registry definitions and storage settings belong to their later task entries.
type Config struct {
	Env                       string
	LogLevel                  string
	LogFormat                 string
	HTTPAddr                  string
	MetricsAddr               string
	RequestTimeout            time.Duration
	ShutdownTimeout           time.Duration
	MaxBodyBytes              int64
	MaxHeaderBytes            int
	MaxMessages               int
	MaxTools                  int
	MaxJSONDepth              int
	TrustInboundRequestID     bool
	CORSAllowedOrigins        []string
	EnableFakeProvider        bool
	AllowInsecureProviderURLs bool
	ProviderURLAllowlist      []string
	EnablePprof               bool
	PprofAcknowledgeRisk      bool
	AssumeTLSTerminated       bool
	LogPrompts                bool
	UnsafeAllowPromptLogging  bool
	APIKeyPepper              Secret
	IPPepper                  Secret
}

// Defaults returns an independent, valid development configuration.
func Defaults() Config {
	return Config{
		Env: "development", LogLevel: "info", LogFormat: jsonFormat,
		HTTPAddr: ":8080", MetricsAddr: ":9464",
		RequestTimeout: 120 * time.Second, ShutdownTimeout: 120 * time.Second,
		MaxBodyBytes: 4 << 20, MaxHeaderBytes: 64 << 10,
		MaxMessages: 512, MaxTools: 128, MaxJSONDepth: 32,
	}
}

// ValidationError identifies a known field and constraint, never an input value.
type ValidationError struct {
	Field      string
	Constraint string
}

func (e *ValidationError) Error() string { return e.Field + ": " + e.Constraint }

func invalid(field, constraint string) error {
	return &ValidationError{Field: field, Constraint: constraint}
}

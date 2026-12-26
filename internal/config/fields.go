package config

import (
	"strconv"
	"strings"
	"time"
)

// One catalogue defines all three source surfaces. Validators never include raw
// values, even for fields that are not supposed to contain secrets.
type field struct {
	name string
	kind string
	set  func(string) error
}

func fields(c *Config) []field {
	return []field{
		stringField("env", &c.Env),
		stringField("log_level", &c.LogLevel),
		stringField("log_format", &c.LogFormat),
		stringField("http_addr", &c.HTTPAddr),
		stringField("metrics_addr", &c.MetricsAddr),
		durationField("request_timeout", &c.RequestTimeout),
		durationField("shutdown_timeout", &c.ShutdownTimeout),
		{"max_body_bytes", "integer", func(v string) error {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n <= 0 {
				return invalid("max_body_bytes", "must be a positive 64-bit integer")
			}
			c.MaxBodyBytes = n
			return nil
		}},
		intField("max_header_bytes", &c.MaxHeaderBytes),
		intField("max_messages", &c.MaxMessages),
		intField("max_tools", &c.MaxTools),
		intField("max_json_depth", &c.MaxJSONDepth),
		boolField("trust_inbound_request_id", &c.TrustInboundRequestID),
		listField("cors_allowed_origins", &c.CORSAllowedOrigins),
		boolField("enable_fake_provider", &c.EnableFakeProvider),
		boolField("allow_insecure_provider_urls", &c.AllowInsecureProviderURLs),
		listField("provider_url_allowlist", &c.ProviderURLAllowlist),
		boolField("enable_pprof", &c.EnablePprof),
		boolField("pprof_acknowledge_risk", &c.PprofAcknowledgeRisk),
		boolField("assume_tls_terminated", &c.AssumeTLSTerminated),
		boolField("log_prompts", &c.LogPrompts),
		boolField("unsafe_allow_prompt_logging", &c.UnsafeAllowPromptLogging),
	}
}

func stringField(name string, target *string) field {
	return field{name, "string", func(v string) error { *target = v; return nil }}
}

func durationField(name string, target *time.Duration) field {
	return field{name, "duration", func(v string) error {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			return invalid(name, "must be a positive duration, such as 120s")
		}
		*target = d
		return nil
	}}
}

func intField(name string, target *int) field {
	return field{name, "integer", func(v string) error {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			return invalid(name, "must be a positive integer within the platform range")
		}
		*target = n
		return nil
	}}
}

func boolField(name string, target *bool) field {
	return field{name, "boolean", func(v string) error {
		if v != trueValue && v != falseValue {
			return invalid(name, "must be true or false")
		}
		*target = v == trueValue
		return nil
	}}
}

func listField(name string, target *[]string) field {
	return field{name, "list", func(v string) error {
		if v == "" {
			*target = nil
			return nil
		}
		items := strings.Split(v, ",")
		for i := range items {
			items[i] = strings.TrimSpace(items[i])
			if items[i] == "" {
				return invalid(name, "must contain nonempty comma-separated entries")
			}
		}
		*target = items
		return nil
	}}
}

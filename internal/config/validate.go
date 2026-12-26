package config

import (
	"net"
	"net/url"
	"strconv"
	"strings"
)

// Validate checks the final merged configuration. It does not construct any
// server, provider or authentication service.
func (c *Config) Validate() error {
	for _, item := range []struct {
		name, value string
		allowed     []string
	}{
		{"env", c.Env, []string{"development", "test", production}},
		{"log_level", c.LogLevel, []string{"debug", "info", "warn", "error"}},
		{"log_format", c.LogFormat, []string{jsonFormat, "text"}},
	} {
		found := false
		for _, allowed := range item.allowed {
			found = found || item.value == allowed
		}
		if !found {
			return invalid(item.name, "must be one of "+strings.Join(item.allowed, ", "))
		}
	}
	for _, item := range []struct{ name, value string }{
		{"http_addr", c.HTTPAddr}, {"metrics_addr", c.MetricsAddr},
	} {
		host, port, err := net.SplitHostPort(item.value)
		n, numberErr := strconv.Atoi(port)
		if err != nil || numberErr != nil || n < 1 || n > 65535 || (host != "" && !validHost(host)) {
			return invalid(item.name, "must be host:port with a port from 1 to 65535 (IPv6 in brackets)")
		}
	}
	if c.HTTPAddr == c.MetricsAddr {
		return invalid("metrics_addr", "must differ from http_addr")
	}
	if c.RequestTimeout <= 0 {
		return invalid("request_timeout", "must be a positive duration")
	}
	if c.ShutdownTimeout < c.RequestTimeout {
		return invalid("shutdown_timeout", "must be at least request_timeout")
	}
	for _, item := range []struct {
		name  string
		value int64
	}{
		{"max_body_bytes", c.MaxBodyBytes},
		{"max_header_bytes", int64(c.MaxHeaderBytes)},
		{"max_messages", int64(c.MaxMessages)},
		{"max_tools", int64(c.MaxTools)},
		{"max_json_depth", int64(c.MaxJSONDepth)},
	} {
		if item.value <= 0 {
			return invalid(item.name, "must be a positive integer")
		}
	}
	if err := c.validateSafety(); err != nil {
		return err
	}
	return c.ValidatePeppers(false)
}

func (c *Config) validateSafety() error {
	for _, item := range []struct {
		name    string
		enabled bool
	}{
		{"log_prompts", c.LogPrompts}, {"unsafe_allow_prompt_logging", c.UnsafeAllowPromptLogging},
	} {
		if item.enabled {
			return invalid(item.name, "must be false; content logging is forbidden")
		}
	}
	if c.Env == production {
		if c.EnableFakeProvider {
			return invalid("enable_fake_provider", "must be false in production")
		}
		if c.AllowInsecureProviderURLs {
			return invalid("allow_insecure_provider_urls", "must be false in production")
		}
		if c.LogFormat != jsonFormat {
			return invalid("log_format", "must be json in production")
		}
		if c.EnablePprof && !c.PprofAcknowledgeRisk {
			return invalid("enable_pprof", "requires pprof_acknowledge_risk in production")
		}
	}
	for _, origin := range c.CORSAllowedOrigins {
		if origin == "*" {
			if c.Env == production {
				return invalid("cors_allowed_origins", "must not contain a wildcard in production")
			}
			continue
		}
		u, err := url.Parse(origin)
		if err != nil || !validOrigin(u) {
			return invalid("cors_allowed_origins", "must contain only http(s) origins without credentials, paths, queries or fragments")
		}
	}
	for _, host := range c.ProviderURLAllowlist {
		if !validHost(host) {
			return invalid("provider_url_allowlist", "must contain exact hostnames or IP addresses, without schemes, ports or wildcards")
		}
	}
	return nil
}

func validOrigin(u *url.URL) bool {
	if (u.Scheme != "http" && u.Scheme != "https") || !validHost(u.Hostname()) ||
		u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return false
	}
	if strings.HasSuffix(u.Host, ":") {
		return false
	}
	if u.Port() != "" {
		port, err := strconv.Atoi(u.Port())
		return err == nil && port > 0 && port <= 65535
	}
	return true
}

func validHost(host string) bool {
	if net.ParseIP(host) != nil {
		return true
	}
	if len(host) == 0 || len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, ch := range label {
			isLetter := ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z'
			isDigit := ch >= '0' && ch <= '9'
			if !isLetter && !isDigit && ch != '-' {
				return false
			}
		}
	}
	return true
}

// ValidatePeppers is the startup hook for IR-070. Until authentication lands,
// absent peppers are allowed; supplied peppers are always checked.
func (c *Config) ValidatePeppers(required bool) error {
	for _, item := range []struct {
		name   string
		secret Secret
	}{
		{"api_key_pepper", c.APIKeyPepper}, {"ip_pepper", c.IPPepper},
	} {
		value := item.secret.Reveal()
		if !required && value == "" {
			continue
		}
		if len(value) < 32 {
			return invalid(item.name, "must contain at least 32 bytes")
		}
		if c.Env == production && strings.Contains(strings.ToLower(value), "dev-only") {
			return invalid(item.name, "must not contain a development pepper in production")
		}
	}
	return nil
}

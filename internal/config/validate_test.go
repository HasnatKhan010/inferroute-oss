//nolint:goconst // Contract test tables keep literal inputs and expected field names independent of implementation constants.
package config

import (
	"context"
	"strings"
	"testing"
)

func TestProductionRefusals(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, value, constraint string }{
		{"enable_fake_provider", "true", "false in production"},
		{"allow_insecure_provider_urls", "true", "false in production"},
		{"cors_allowed_origins", "https://example.com,*", "wildcard"},
		{"log_format", "text", "json in production"},
		{"enable_pprof", "true", "acknowledge"},
		{"log_prompts", "true", "forbidden"},
		{"unsafe_allow_prompt_logging", "true", "forbidden"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := Load(context.Background(), isolated(map[string]string{
				"INFERROUTE_ENV": "production", envName(tt.name): tt.value,
			}))
			requireField(t, err, tt.name, tt.constraint)
		})
	}
	_, err := Load(context.Background(), isolated(map[string]string{
		"INFERROUTE_ENV": "production", "INFERROUTE_ENABLE_PPROF": "true",
		"INFERROUTE_PPROF_ACKNOWLEDGE_RISK": "true", "INFERROUTE_CORS_ALLOWED_ORIGINS": "https://example.com",
	}))
	if err != nil {
		t.Fatal(err)
	}
	_, err = Load(context.Background(), isolated(nil, "-cors-allowed-origins=*"))
	if err != nil {
		t.Fatalf("development wildcard: %v", err)
	}
}

func TestAddressAndListConstraints(t *testing.T) {
	t.Parallel()
	for _, value := range []string{":0", ":65536", "localhost:http", "bad host:80", "::1:8080", ":-1"} {
		_, err := Load(context.Background(), isolated(nil, "-http-addr="+value))
		requireField(t, err, "http_addr", "host:port")
	}
	for _, value := range []string{
		"https://user:pass@example.com", "https://example.com?q=1", "https://example.com?",
		"https://example.com#fragment", "https://example.com:0", "https://example.com:65536",
		"https://example.com:", "ftp://example.com", "null", "https://*.example.com", "https://[bad",
	} {
		_, err := Load(context.Background(), isolated(nil, "-cors-allowed-origins="+value))
		requireField(t, err, "cors_allowed_origins", "origins")
	}
	for _, value := range []string{"", "https://example.com:443,http://[::1]:3000"} {
		if _, err := Load(context.Background(), isolated(nil, "-cors-allowed-origins="+value)); err != nil {
			t.Fatal(err)
		}
	}
	for _, value := range []string{"*", "a..b", "-host", "host-", "host:443", strings.Repeat("a", 64), strings.Repeat("a", 254)} {
		_, err := Load(context.Background(), isolated(nil, "-provider-url-allowlist="+value))
		requireField(t, err, "provider_url_allowlist", "exact hostnames")
	}
	for _, fieldName := range []string{"provider_url_allowlist", "cors_allowed_origins"} {
		_, err := Load(context.Background(), isolated(map[string]string{envName(fieldName): "a,,b"}))
		requireField(t, err, fieldName, "nonempty")
	}
}

func TestValidateDirectConfig(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		change func(*Config)
	}{
		{"request_timeout", func(c *Config) { c.RequestTimeout = 0 }},
		{"shutdown_timeout", func(c *Config) { c.ShutdownTimeout = 0 }},
		{"max_body_bytes", func(c *Config) { c.MaxBodyBytes = 0 }},
		{"max_header_bytes", func(c *Config) { c.MaxHeaderBytes = 0 }},
		{"max_messages", func(c *Config) { c.MaxMessages = 0 }},
		{"max_tools", func(c *Config) { c.MaxTools = 0 }},
		{"max_json_depth", func(c *Config) { c.MaxJSONDepth = 0 }},
		{"api_key_pepper", func(c *Config) { c.APIKeyPepper = NewSecret("short") }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := Defaults()
			tt.change(&c)
			requireField(t, c.Validate(), tt.name, "must")
		})
	}
}

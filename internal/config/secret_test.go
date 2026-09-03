//nolint:goconst // Contract test tables keep literal environment names and error constraints independent of implementation constants.
package config

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestSecretRedaction(t *testing.T) {
	t.Parallel()
	const canary = "canary-that-must-never-appear-in-output"
	secret := NewSecret(canary)
	if secret.Reveal() != canary {
		t.Fatal("explicit credential access changed value")
	}
	for _, format := range []string{"%v", "%s", "%+v", "%#v", "%q", "%x", "%d", "%100s"} {
		if got := fmt.Sprintf(format, secret); got != redacted {
			t.Fatalf("format %s = %s", format, got)
		}
	}
	cfg := Defaults()
	cfg.APIKeyPepper = secret
	for _, value := range []any{secret, &secret, cfg} {
		for _, marshal := range []func(any) ([]byte, error){json.Marshal, yaml.Marshal} {
			data, err := marshal(value)
			if err != nil || strings.Contains(string(data), canary) || !strings.Contains(string(data), redacted) {
				t.Fatalf("serialization leaked or omitted redaction: %s, %v", data, err)
			}
		}
	}
	if got := fmt.Sprintf("%#v", cfg); strings.Contains(got, canary) {
		t.Fatal("nested formatting leaked")
	}
	var output bytes.Buffer
	for _, handler := range []slog.Handler{slog.NewJSONHandler(&output, nil), slog.NewTextHandler(&output, nil)} {
		slog.New(handler).InfoContext(context.Background(), "canary test", slog.Any("credential", secret), slog.Any("config", cfg))
	}
	if strings.Contains(output.String(), canary) || !strings.Contains(output.String(), redacted) || secret.String() != redacted {
		t.Fatal("logging leaked or omitted redaction")
	}
}

func TestPepperSourcesAndValidationHookL03(t *testing.T) {
	t.Parallel()
	const pepper = "a-deterministic-test-pepper-of-32-plus-bytes"
	for _, name := range []string{"api_key_pepper", "ip_pepper"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, content := range []string{pepper, pepper + "\n", pepper + "\r\n"} {
				opts := isolated(map[string]string{envName(name) + "_FILE": "mounted-secret"})
				opts.OpenFile = func(context.Context, string) (io.ReadCloser, error) {
					return io.NopCloser(strings.NewReader(content)), nil
				}
				got, err := Load(context.Background(), opts)
				if err != nil {
					t.Fatal(err)
				}
				value := got.Config.APIKeyPepper.Reveal()
				if name == "ip_pepper" {
					value = got.Config.IPPepper.Reveal()
				}
				if value != pepper {
					t.Fatal("mounted secret changed")
				}
			}
			for _, value := range []string{"", "short"} {
				_, err := Load(context.Background(), isolated(map[string]string{envName(name): value}))
				requireField(t, err, name, "at least 32")
			}
			_, err := Load(context.Background(), isolated(map[string]string{envName(name): pepper, envName(name) + "_FILE": "file"}))
			requireField(t, err, name, "never both")
			_, err = Load(context.Background(), isolated(map[string]string{"INFERROUTE_ENV": "production", envName(name): "DEV-ONLY-" + pepper}))
			requireField(t, err, name, "development pepper")
		})
	}
	c := Defaults()
	requireField(t, c.ValidatePeppers(true), "api_key_pepper", "32 bytes")
	c.APIKeyPepper = NewSecret(pepper)
	requireField(t, c.ValidatePeppers(true), "ip_pepper", "32 bytes")
	c.IPPepper = NewSecret(pepper)
	if err := c.ValidatePeppers(true); err != nil {
		t.Fatal(err)
	}
	got, err := Load(context.Background(), isolated(map[string]string{"INFERROUTE_API_KEY_PEPPER": pepper}))
	if err != nil || got.Config.APIKeyPepper.Reveal() != pepper {
		t.Fatalf("environment source: %v", err)
	}
}

func TestSecretFileLimits(t *testing.T) {
	t.Parallel()
	for _, size := range []int{0, 31, secretFileLimit, secretFileLimit + 1} {
		opts := isolated(map[string]string{"INFERROUTE_API_KEY_PEPPER_FILE": "file"})
		opts.OpenFile = func(context.Context, string) (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader(strings.Repeat("x", size))), nil
		}
		_, err := Load(context.Background(), opts)
		switch {
		case size < 32:
			requireField(t, err, "api_key_pepper", "32 bytes")
		case size > secretFileLimit:
			requireField(t, err, "api_key_pepper_file", "size limit")
		case err != nil:
			t.Fatal(err)
		}
	}
}

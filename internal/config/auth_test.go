package config

import (
	"strings"
	"testing"
	"time"
)

func TestAuthEnvironment(t *testing.T) {
	for _, name := range strings.Fields("ORIGIN RESEND_KEY MAIL_SENDER MAIL_DEFAULT_LOCALE VERIFICATION_TTL EXCHANGE_TTL SESSION_TTL") {
		t.Setenv(name, "")
	}

	cfg, err := loadAuth()
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Origin != "" || cfg.ResendKey != "" || cfg.Sender != "" || cfg.DefaultLocale != "en" ||
		cfg.VerificationTTL != 15*time.Minute || cfg.ExchangeTTL != time.Minute || cfg.SessionTTL != 24*time.Hour {
		t.Fatal("unexpected defaults")
	}

	t.Setenv("ORIGIN", "https://Api.Example.org:8443/")
	t.Setenv("RESEND_KEY", "example")
	t.Setenv("MAIL_SENDER", "didcat <hello@example.org>")
	t.Setenv("MAIL_DEFAULT_LOCALE", "ca")
	t.Setenv("VERIFICATION_TTL", "1s")
	t.Setenv("EXCHANGE_TTL", "5m")
	t.Setenv("SESSION_TTL", "2160h")

	cfg, err = loadAuth()
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Origin != "https://api.example.org:8443" || cfg.Sender != "didcat <hello@example.org>" ||
		cfg.ResendKey != "example" || cfg.DefaultLocale != "ca" || cfg.VerificationTTL != time.Second ||
		cfg.ExchangeTTL != 5*time.Minute || cfg.SessionTTL != 90*24*time.Hour {
		t.Fatal("environment overrides did not apply")
	}

	for _, tc := range []struct{ field, value string }{
		{"ORIGIN", "http://example.org"},
		{"ORIGIN", "https://example.org/?"},
		{"ORIGIN", "https://example.org/#redact-me"},
		{"ORIGIN", "https://example.org/redact-me"},
		{"ORIGIN", "https://redact-me@example.org"},
		{"MAIL_SENDER", "hello@example.org\nBcc: redact-me@example.org"},
		{"MAIL_DEFAULT_LOCALE", "redact-me"},
		{"VERIFICATION_TTL", "24h1s"},
		{"VERIFICATION_TTL", "redact-me"},
		{"EXCHANGE_TTL", "5m1s"},
		{"SESSION_TTL", "0s"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			t.Setenv(tc.field, tc.value)

			_, err := loadAuth()
			if err == nil || !strings.Contains(err.Error(), tc.field) || strings.Contains(err.Error(), "redact-me") {
				t.Fatal("expected an error identifying only the affected setting")
			}
		})
	}
}

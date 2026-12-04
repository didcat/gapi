package config

import (
	"os"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	t.Setenv("PORT", "")
	if err := os.Unsetenv("PORT"); err != nil {
		t.Fatal(err)
	}

	t.Setenv("DATABASE_URL", "postgresql://localhost/gapi?pool_max_conns=3")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Address != ":8080" || cfg.Database.MaxConns != 3 || cfg.Database.ConnConfig.Database != "gapi" {
		t.Fatal("unexpected default address or PostgreSQL settings")
	}

	for _, port := range []string{"1", "65535"} {
		t.Setenv("PORT", port)

		cfg, err := Load()
		if err != nil || cfg.Address != ":"+port {
			t.Fatalf("port %s: address %q, error %v", port, cfg.Address, err)
		}
	}
}

func TestLoadRejectsInvalidEnvironment(t *testing.T) {
	const valid = "postgres://localhost/gapi"

	for _, tc := range []struct {
		name, port, dsn, field string
	}{
		{"missing database", "8080", "", "DATABASE_URL"},
		{"wrong scheme", "8080", "https://localhost/gapi", "DATABASE_URL"},
		{"malformed escape", "8080", "postgres://redact-me%zz@localhost/gapi", "DATABASE_URL"},
		{"zero pool size", "8080", valid + "?pool_max_conns=0", "DATABASE_URL"},
		{"negative pool minimum", "8080", valid + "?pool_min_conns=-1", "DATABASE_URL"},
		{"excess minimum", "8080", valid + "?pool_min_conns=3&pool_max_conns=2", "DATABASE_URL"},
		{"excess idle minimum", "8080", valid + "?pool_min_idle_conns=3&pool_max_conns=2", "DATABASE_URL"},
		{"zero check period", "8080", valid + "?pool_health_check_period=0s", "DATABASE_URL"},
		{"negative ping timeout", "8080", valid + "?pool_ping_timeout=-1s", "DATABASE_URL"},
		{"empty port", "", valid, "PORT"},
		{"zero port", "0", valid, "PORT"},
		{"large port", "65536", valid, "PORT"},
		{"nonnumeric port", "redact-me", valid, "PORT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PORT", tc.port)
			t.Setenv("DATABASE_URL", tc.dsn)

			_, err := Load()
			if err == nil || !strings.Contains(err.Error(), tc.field) || strings.Contains(err.Error(), "redact-me") {
				t.Fatal("expected a configuration error naming only the affected setting")
			}
		})
	}
}

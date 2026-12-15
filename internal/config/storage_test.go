package config

import (
	"strings"
	"testing"
)

func TestStorageEnvironment(t *testing.T) {
	for _, name := range strings.Fields("S3_ENDPOINT S3_BUCKET S3_REGION S3_ACCESS_KEY_ID S3_SECRET_ACCESS_KEY S3_PUBLIC_BASE_URL") {
		t.Setenv(name, "")
	}

	if cfg, err := loadStorage(""); err != nil || cfg != (Storage{}) {
		t.Fatal("storage must be optional")
	}

	t.Setenv("S3_ENDPOINT", "https://objects.example.org/")
	t.Setenv("S3_BUCKET", "avatars")
	t.Setenv("S3_REGION", "auto")
	t.Setenv("S3_ACCESS_KEY_ID", "test")
	t.Setenv("S3_SECRET_ACCESS_KEY", "test")

	if _, err := loadStorage(""); err == nil || !strings.Contains(err.Error(), "ORIGIN") {
		t.Fatal("private pictures require the API origin")
	}

	cfg, err := loadStorage("https://api.example.org")
	if err != nil || cfg.Endpoint != "https://objects.example.org" || cfg.PublicBaseURL != "" {
		t.Fatal("expected normalized endpoint and private delivery by default")
	}

	t.Setenv("S3_PUBLIC_BASE_URL", "https://cdn.example.org/pictures/")
	cfg, err = loadStorage("")
	if err != nil || cfg.PublicBaseURL != "https://cdn.example.org/pictures" {
		t.Fatal("expected configured public base URL")
	}

	for _, tc := range []struct{ name, value string }{
		{"S3_SECRET_ACCESS_KEY", ""},
		{"S3_BUCKET", "../invalid"},
		{"S3_REGION", "invalid/region"},
		{"S3_ENDPOINT", "https://redact-me@objects.example.org"},
		{"S3_ENDPOINT", "http://objects.example.org"},
		{"S3_ENDPOINT", "https://objects.example.org/bucket"},
		{"S3_PUBLIC_BASE_URL", "https://cdn.example.org/?key=redact-me"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(tc.name, tc.value)

			_, err := loadStorage("")
			if err == nil || !strings.Contains(err.Error(), tc.name) || strings.Contains(err.Error(), "redact-me") {
				t.Fatal("expected a configuration error without secret values")
			}
		})
	}
}

package config

import (
	"errors"
	"net/mail"
	"os"
	"strings"
	"time"

	"did.cat/gapi/internal/redirect"
)

type Auth struct {
	Origin          string
	ResendKey       string
	Sender          string
	DefaultLocale   string
	VerificationTTL time.Duration
	ExchangeTTL     time.Duration
	SessionTTL      time.Duration
}

func loadAuth() (Auth, error) {
	cfg := Auth{
		Origin:        os.Getenv("ORIGIN"),
		ResendKey:     os.Getenv("RESEND_KEY"),
		Sender:        os.Getenv("MAIL_SENDER"),
		DefaultLocale: os.Getenv("MAIL_DEFAULT_LOCALE"),
	}

	if cfg.Origin != "" {
		u, err := redirect.Parse(cfg.Origin)
		if err != nil || u.Path != "/" || u.RawQuery != "" || u.ForceQuery {
			return Auth{}, errors.New("ORIGIN must be an absolute HTTPS origin or HTTP loopback origin")
		}

		cfg.Origin = u.Scheme + "://" + u.Host
	}

	if cfg.Sender != "" {
		if _, err := mail.ParseAddress(cfg.Sender); err != nil || strings.ContainsAny(cfg.Sender, "\r\n") {
			return Auth{}, errors.New("MAIL_SENDER must be a single email address")
		}
	}

	switch cfg.DefaultLocale {
	case "":
		cfg.DefaultLocale = "en"
	case "en", "pt", "ca":
	default:
		return Auth{}, errors.New("MAIL_DEFAULT_LOCALE must be en, pt or ca")
	}

	var err error
	cfg.VerificationTTL, err = lifetime("VERIFICATION_TTL", 15*time.Minute, 24*time.Hour)
	if err != nil {
		return Auth{}, err
	}

	cfg.ExchangeTTL, err = lifetime("EXCHANGE_TTL", time.Minute, 5*time.Minute)
	if err != nil {
		return Auth{}, err
	}

	cfg.SessionTTL, err = lifetime("SESSION_TTL", 24*time.Hour, 90*24*time.Hour)
	if err != nil {
		return Auth{}, err
	}

	return cfg, nil
}

func lifetime(name string, fallback, max time.Duration) (time.Duration, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback, nil
	}

	d, err := time.ParseDuration(raw)
	if err != nil || d < time.Second || d > max {
		return 0, errors.New(name + " must be a duration between 1s and " + max.String())
	}

	return d, nil
}

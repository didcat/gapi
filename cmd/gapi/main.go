package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"did.cat/gapi/internal/api"
	"did.cat/gapi/internal/apikey"
	"did.cat/gapi/internal/config"
	"did.cat/gapi/internal/email"
	"did.cat/gapi/internal/postgres"
	"did.cat/gapi/internal/registration"
	"did.cat/gapi/internal/server"
	"did.cat/gapi/internal/storage"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx)
	stop()

	if err != nil && !errors.Is(err, context.Canceled) {
		log.Print(err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	startup, cancel := context.WithTimeout(ctx, 5*time.Second)
	pool, err := postgres.Open(startup, cfg.Database)
	cancel()

	if err != nil {
		return err
	}
	defer pool.Close()

	if err := postgres.Migrate(ctx, pool); err != nil {
		return err
	}

	store := registration.NewStore(pool, cfg.Auth.VerificationTTL, cfg.Auth.ExchangeTTL, cfg.Auth.SessionTTL)
	sender := email.NewSender(cfg.Auth.ResendKey, cfg.Auth.Sender)
	auth := api.NewAuth(cfg.Auth, store, sender.Send, storage.New(cfg.Storage))

	return server.Listen(ctx, cfg.Address, api.Routes(pool.Ping, apikey.NewVerifier(pool), auth))
}

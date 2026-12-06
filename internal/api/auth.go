package api

import (
	"context"
	"errors"
	"log"
	"net/url"
	"time"

	"did.cat/gapi/internal/api/response"
	"did.cat/gapi/internal/config"
	"did.cat/gapi/internal/email"
	"did.cat/gapi/internal/registration"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

const verifyPath = "/v1/auth/verify"

type Auth struct {
	store  *registration.Store
	send   func(context.Context, string, email.Message) error
	origin string
	locale string
	ttl    time.Duration
}

func NewAuth(cfg config.Auth, store *registration.Store, send func(context.Context, string, email.Message) error) *Auth {
	if cfg.ResendKey == "" || cfg.Sender == "" || cfg.Origin == "" {
		send = nil
	}

	return &Auth{store: store, send: send, origin: cfg.Origin, locale: cfg.DefaultLocale, ttl: cfg.VerificationTTL}
}

func (a *Auth) routes(app *fiber.App) {
	add := func(method, path string, max int, handler fiber.Handler) {
		access, preflight := authCORS(method, a.store.AllowsOrigin)
		limit := limiter.New(limiter.Config{
			Max:          max,
			Expiration:   time.Minute,
			LimitReached: rateLimited,
		})

		app.Add([]string{method}, path, access, limit, handler)
		app.Options(path, access, preflight)
		app.All(path, func(c fiber.Ctx) error {
			c.Set(fiber.HeaderAllow, method+", OPTIONS")

			return response.Error(c, fiber.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
		})
	}

	add(fiber.MethodPost, "/v1/auth/register", 10, a.register)
	add(fiber.MethodGet, verifyPath, 30, a.verify)
	add(fiber.MethodPost, "/v1/auth/exchange", 30, a.exchange)
}

func rateLimited(c fiber.Ctx) error {
	c.Set(fiber.HeaderAccessControlExposeHeaders, fiber.HeaderRetryAfter)

	return response.Error(c, fiber.StatusTooManyRequests, "rate_limited", "Too many requests. Try again later.")
}

func (a *Auth) register(c fiber.Ctx) error {
	var req registrationInput
	if !readJSON(c, &req) || req.RedirectURL == "" {
		return invalidRequest(c)
	}

	address, ok := mailbox(req.Email)
	if !ok {
		return invalidRequest(c)
	}

	if req.Locale == "" {
		req.Locale = a.locale
	}

	switch req.Locale {
	case "en", "pt", "ca":
	default:
		return invalidRequest(c)
	}

	if a.send == nil {
		return unavailable(c)
	}

	ctx, cancel := context.WithTimeout(c.Context(), 8*time.Second)
	defer cancel()

	token, err := a.store.Start(ctx, address, req.RedirectURL)
	if err != nil {
		return authError(c, err)
	}

	msg, err := email.Registration(req.Locale, a.origin+verifyPath+"?token="+url.QueryEscape(token), a.ttl)
	if err == nil {
		err = a.send(ctx, address, msg)
	}

	if err != nil {
		cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer stop()

		if err := a.store.Discard(cleanup, token); err != nil {
			log.Print("could not remove an undelivered registration request")
		}

		return unavailable(c)
	}

	c.Status(fiber.StatusAccepted)

	return response.Status(c, "accepted")
}

func (a *Auth) verify(c fiber.Ctx) error {
	c.Set("Referrer-Policy", "no-referrer")
	c.Set(fiber.HeaderCacheControl, "no-store")

	query, err := url.ParseQuery(string(c.Request().URI().QueryString()))
	if err != nil || len(query) != 1 || len(query["token"]) != 1 ||
		c.Request().Header.ContentLength() > 0 || c.Get(fiber.HeaderTransferEncoding) != "" {
		return invalidRequest(c)
	}

	ctx, cancel := context.WithTimeout(c.Context(), verifyTimeout)
	defer cancel()

	location, err := a.store.Verify(ctx, query.Get("token"))
	if err != nil {
		return authError(c, err)
	}

	c.Set(fiber.HeaderLocation, location)

	return c.Status(fiber.StatusSeeOther).Send(nil)
}

func (a *Auth) exchange(c fiber.Ctx) error {
	var req struct {
		Token string `json:"token"`
	}

	if !readJSON(c, &req) || req.Token == "" {
		return invalidRequest(c)
	}

	ctx, cancel := context.WithTimeout(c.Context(), verifyTimeout)
	defer cancel()

	session, err := a.store.Exchange(ctx, req.Token)
	if err != nil {
		return authError(c, err)
	}

	c.Set(fiber.HeaderCacheControl, "no-store")

	return c.JSON(struct {
		Data registration.Session `json:"data"`
	}{Data: session})
}

func authError(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, registration.ErrRedirect):
		return response.Error(c, fiber.StatusBadRequest, "invalid_redirect", "Redirect URL is not approved.")
	case errors.Is(err, registration.ErrToken):
		return response.Error(c, fiber.StatusBadRequest, "invalid_token", "The token is invalid or expired.")
	default:
		return unavailable(c)
	}
}

func unavailable(c fiber.Ctx) error {
	return response.Error(c, fiber.StatusServiceUnavailable, "service_unavailable", "Service is unavailable.")
}

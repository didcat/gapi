package api

import (
	"context"
	"errors"
	"log"
	"net/url"
	"strings"
	"time"

	"did.cat/gapi/internal/api/response"
	"did.cat/gapi/internal/api/router"
	"did.cat/gapi/internal/config"
	"did.cat/gapi/internal/email"
	"did.cat/gapi/internal/registration"
	"did.cat/gapi/internal/storage"

	"github.com/gofiber/fiber/v3"
)

type Auth struct {
	store    *registration.Store
	pictures *storage.Client
	send     func(context.Context, string, email.Message) error
	origin   string
	locale   string
	ttl      time.Duration
}

func NewAuth(cfg config.Auth, store *registration.Store, send func(context.Context, string, email.Message) error, pictures *storage.Client) *Auth {
	if cfg.ResendKey == "" || cfg.Sender == "" || cfg.Origin == "" {
		send = nil
	}

	return &Auth{store: store, pictures: pictures, send: send, origin: cfg.Origin, locale: cfg.DefaultLocale, ttl: cfg.VerificationTTL}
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

	token, err := a.store.Start(ctx, address, req.RedirectURL, req.Locale)
	if err != nil {
		return authError(c, err)
	}

	msg, err := email.Registration(req.Locale, a.origin+router.VerifyEmailPath+"?token="+url.QueryEscape(token), a.ttl)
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

	session.User = a.presentUser(session.User)

	return c.JSON(struct {
		Data registration.Session `json:"data"`
	}{Data: session})
}

type sessionHandler func(fiber.Ctx, context.Context, string) error

func withSessionToken(next sessionHandler) fiber.Handler {
	return func(c fiber.Ctx) error {
		if c.Request().Header.ContentLength() > 0 || c.Get(fiber.HeaderTransferEncoding) != "" {
			return invalidRequest(c)
		}

		return sessionRequest(c, verifyTimeout, next)
	}
}

func sessionRequest(c fiber.Ctx, timeout time.Duration, next sessionHandler) error {
	req := c.Request()
	if len(req.URI().QueryString()) > 0 {
		return invalidRequest(c)
	}

	headers := req.Header.PeekAll(fiber.HeaderAuthorization)
	if len(headers) != 1 {
		return sessionRequired(c)
	}

	scheme, token, ok := strings.Cut(string(headers[0]), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return sessionRequired(c)
	}

	ctx, cancel := context.WithTimeout(c.Context(), timeout)
	defer cancel()

	c.Set(fiber.HeaderCacheControl, "no-store")

	return next(c, ctx, strings.TrimLeft(token, " "))
}

func (a *Auth) me(c fiber.Ctx, ctx context.Context, token string) error {
	user, err := a.store.SessionUser(ctx, token)
	if err != nil {
		return sessionError(c, err)
	}

	return a.userResponse(c, user)
}

func (a *Auth) userResponse(c fiber.Ctx, user registration.User) error {
	return c.JSON(struct {
		Data registration.User `json:"data"`
	}{Data: a.presentUser(user)})
}

func (a *Auth) logout(c fiber.Ctx, ctx context.Context, token string) error {
	if err := a.store.Logout(ctx, token); err != nil {
		return sessionError(c, err)
	}

	return c.SendStatus(fiber.StatusNoContent)
}

func sessionError(c fiber.Ctx, err error) error {
	if errors.Is(err, registration.ErrToken) {
		return sessionRequired(c)
	}

	return unavailable(c)
}

func sessionRequired(c fiber.Ctx) error {
	c.Set(fiber.HeaderWWWAuthenticate, `Bearer realm="gapi"`)

	return response.Error(c, fiber.StatusUnauthorized, "unauthorized", "A valid session token is required.")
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

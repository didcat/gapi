package api

import (
	"context"
	"errors"
	"time"

	"did.cat/gapi/internal/api/response"
	"did.cat/gapi/internal/apikey"

	"github.com/gofiber/fiber/v3"
)

const keyHeader = apikey.Header
const verifyTimeout = 2 * time.Second

func requireScope(verify apikey.Verifier, scope string) fiber.Handler {
	return func(c fiber.Ctx) error {
		keys := c.Request().Header.PeekAll(keyHeader)
		if len(keys) != 1 || len(keys[0]) == 0 {
			return unauthorized(c)
		}

		ctx, cancel := context.WithTimeout(c.Context(), verifyTimeout)
		err := verify(ctx, string(keys[0]), scope)
		cancel()

		switch {
		case err == nil:
			return c.Next()
		case errors.Is(err, apikey.ErrInvalid):
			return unauthorized(c)
		case errors.Is(err, apikey.ErrScope):
			return response.Error(c, fiber.StatusForbidden, "insufficient_scope", "API key lacks the required scope.")
		default:
			return response.Error(c, fiber.StatusServiceUnavailable, "service_unavailable", "Service is unavailable.")
		}
	}
}

func unauthorized(c fiber.Ctx) error {
	c.Set(fiber.HeaderWWWAuthenticate, `ApiKey realm="gapi"`)

	return response.Error(c, fiber.StatusUnauthorized, "unauthorized", "A valid API key is required.")
}

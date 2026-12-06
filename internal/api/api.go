package api

import (
	"context"

	"did.cat/gapi/internal/api/response"
	"did.cat/gapi/internal/api/router"
	"did.cat/gapi/internal/apikey"

	"github.com/gofiber/fiber/v3"
)

func Routes(ping func(context.Context) error, verify apikey.Verifier, auth *Auth) func(*fiber.App) {
	return func(app *fiber.App) {
		authAccess := func(method string, headers ...string) (fiber.Handler, fiber.Handler) {
			return authCORS(method, auth.store.AllowsOrigin, headers...)
		}

		require := func(scope string) fiber.Handler {
			return requireScope(verify, scope)
		}

		router.Auth(app, authAccess, require, auth.register, auth.verify, auth.exchange,
			withSessionToken(auth.me), withSessionToken(auth.logout))

		reads := []string{fiber.MethodGet, fiber.MethodHead}
		access, preflight := corsHandlers(reads)

		app.Use(access)
		router.Probes(app, reads, require(apikey.MetricsRead), preflight, ping)

		app.Use(func(c fiber.Ctx) error {
			return response.Error(c, fiber.StatusNotFound, "not_found", "Route not found.")
		})
	}
}

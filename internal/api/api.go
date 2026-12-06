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
		authAccess := func(method string) (fiber.Handler, fiber.Handler) {
			return authCORS(method, auth.store.AllowsOrigin)
		}

		router.Auth(app, authAccess, auth.register, auth.verify, auth.exchange)

		reads := []string{fiber.MethodGet, fiber.MethodHead}
		access, preflight := corsHandlers(reads)

		app.Use(access)
		router.Probes(app, reads, requireScope(verify, apikey.MetricsRead), preflight, ping)

		app.Use(func(c fiber.Ctx) error {
			return response.Error(c, fiber.StatusNotFound, "not_found", "Route not found.")
		})
	}
}

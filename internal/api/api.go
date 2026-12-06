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
		reads := []string{fiber.MethodGet, fiber.MethodHead}
		access, preflight := corsHandlers(reads)

		auth.routes(app)

		app.Use(access)
		router.Probes(app, reads, requireScope(verify, apikey.MetricsRead), preflight, ping)

		app.Use(func(c fiber.Ctx) error {
			return response.Error(c, fiber.StatusNotFound, "not_found", "Route not found.")
		})
	}
}

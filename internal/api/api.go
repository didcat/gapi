package api

import (
	"context"

	"did.cat/gapi/internal/api/response"
	"did.cat/gapi/internal/api/router"

	"github.com/gofiber/fiber/v3"
)

func Routes(ping func(context.Context) error) func(*fiber.App) {
	return func(app *fiber.App) {
		reads := []string{fiber.MethodGet, fiber.MethodHead}
		access, preflight := corsHandlers(reads)

		app.Use(access)
		router.Probes(app, reads, preflight, ping)

		app.Use(func(c fiber.Ctx) error {
			return response.Error(c, fiber.StatusNotFound, "not_found", "Route not found.")
		})
	}
}

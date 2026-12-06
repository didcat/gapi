package router

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"
)

const readyTimeout = 2 * time.Second
const probeMethods = "GET, HEAD, OPTIONS"

func Routes(ping func(context.Context) error) func(*fiber.App) {
	return func(app *fiber.App) {
		reads := []string{fiber.MethodGet, fiber.MethodHead}
		access, preflight := corsHandlers(reads)

		app.Use(access)

		probe := func(path string, read fiber.Handler) {
			app.Add(reads, path, validateProbe, read)
			app.Options(path, validateProbe, preflight)
			app.All(path, func(c fiber.Ctx) error {
				c.Set(fiber.HeaderAllow, probeMethods)

				return writeError(c, fiber.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
			})
		}

		probe("/v1/health", func(c fiber.Ctx) error {
			return writeStatus(c, "ok")
		})

		probe("/v1/ready", func(c fiber.Ctx) error {
			ctx, cancel := context.WithTimeout(c.Context(), readyTimeout)
			defer cancel()

			if err := ping(ctx); err != nil {
				return writeError(c, fiber.StatusServiceUnavailable, "not_ready", "Service is unavailable.")
			}

			return writeStatus(c, "ready")
		})

		app.Use(func(c fiber.Ctx) error {
			return writeError(c, fiber.StatusNotFound, "not_found", "Route not found.")
		})
	}
}

func validateProbe(c fiber.Ctx) error {
	r := c.Request()

	if len(r.URI().QueryString()) > 0 || r.Header.ContentLength() > 0 || c.Get(fiber.HeaderTransferEncoding) != "" {
		return writeError(c, fiber.StatusBadRequest, "invalid_request", "Probes accept no query parameters or body.")
	}

	return c.Next()
}

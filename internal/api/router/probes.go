package router

import (
	"context"
	"time"

	"did.cat/gapi/internal/api/response"

	"github.com/gofiber/fiber/v3"
)

const readyTimeout = 2 * time.Second
const probeMethods = "GET, HEAD, OPTIONS"

func Probes(app *fiber.App, reads []string, authorize, preflight fiber.Handler, ping func(context.Context) error) {
	probe := func(path string, read fiber.Handler) {
		app.Add(reads, path, authorize, validateProbe, read)
		app.Options(path, validateProbe, func(c fiber.Ctx) error {
			c.Set(fiber.HeaderAllow, probeMethods)

			return preflight(c)
		})

		app.All(path, func(c fiber.Ctx) error {
			c.Set(fiber.HeaderAllow, probeMethods)

			return response.Error(c, fiber.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
		})
	}

	probe("/v1/health", func(c fiber.Ctx) error {
		return response.Status(c, "ok")
	})

	probe("/v1/ready", func(c fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.Context(), readyTimeout)
		defer cancel()

		if err := ping(ctx); err != nil {
			return response.Error(c, fiber.StatusServiceUnavailable, "not_ready", "Service is unavailable.")
		}

		return response.Status(c, "ready")
	})
}

func validateProbe(c fiber.Ctx) error {
	r := c.Request()

	if len(r.URI().QueryString()) > 0 || r.Header.ContentLength() > 0 || c.Get(fiber.HeaderTransferEncoding) != "" {
		return response.Error(c, fiber.StatusBadRequest, "invalid_request", "Probes accept no query parameters or body.")
	}

	return c.Next()
}

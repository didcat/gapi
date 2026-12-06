package api

import (
	"context"
	"strings"

	"did.cat/gapi/internal/api/response"
	"did.cat/gapi/internal/redirect"

	"github.com/gofiber/fiber/v3"
)

type approvedOrigin struct{}

func authCORS(method string, approved func(context.Context, string) (bool, error)) (fiber.Handler, fiber.Handler) {
	access := func(c fiber.Ctx) error {
		c.Vary(fiber.HeaderOrigin)

		options := c.Method() == fiber.MethodOptions
		if options {
			c.Vary(fiber.HeaderAccessControlRequestMethod, fiber.HeaderAccessControlRequestHeaders)
		}

		origins := c.Request().Header.PeekAll(fiber.HeaderOrigin)
		if len(origins) == 0 {
			return c.Next()
		}

		origin := string(origins[0])
		if len(origins) != 1 || !redirect.ValidOrigin(origin) {
			return response.Error(c, fiber.StatusForbidden, "origin_denied", "Origin is not allowed.")
		}

		if !allowedOrigin(origin) {
			ctx, cancel := context.WithTimeout(c.Context(), verifyTimeout)
			ok, err := approved(ctx, origin)
			cancel()

			if err != nil {
				return response.Error(c, fiber.StatusServiceUnavailable, "service_unavailable", "Service is unavailable.")
			}

			if !ok {
				return response.Error(c, fiber.StatusForbidden, "origin_denied", "Origin is not allowed.")
			}
		}

		if options {
			c.Locals(approvedOrigin{}, origin)
		} else {
			c.Set(fiber.HeaderAccessControlAllowOrigin, origin)
		}

		return c.Next()
	}

	headers := []string{fiber.HeaderContentType}
	if method == fiber.MethodPost {
		headers = append(headers, keyHeader)
	}

	preflight := preflightHandler([]string{method}, headers, func(c fiber.Ctx, withHeaders bool) error {
		origin, ok := c.Locals(approvedOrigin{}).(string)
		if !ok {
			return response.Error(c, fiber.StatusForbidden, "origin_denied", "Origin is not allowed.")
		}

		c.Set(fiber.HeaderAccessControlAllowOrigin, origin)
		c.Set(fiber.HeaderAccessControlAllowMethods, method)

		if withHeaders {
			c.Set(fiber.HeaderAccessControlAllowHeaders, strings.Join(headers, ", "))
		}

		return c.SendStatus(fiber.StatusNoContent)
	})

	return access, func(c fiber.Ctx) error {
		c.Set(fiber.HeaderAllow, method+", OPTIONS")

		return preflight(c)
	}
}

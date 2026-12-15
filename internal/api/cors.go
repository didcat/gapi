package api

import (
	"regexp"
	"slices"
	"strings"

	"did.cat/gapi/internal/api/response"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
)

var didcatHost = regexp.MustCompile(`^([A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?\.)+(?i:did\.cat)$`)

func allowedOrigin(origin string) bool {
	host, https := strings.CutPrefix(origin, "https://")
	host = strings.TrimSuffix(host, ":443")

	return https && len(host) <= 253 && didcatHost.MatchString(host)
}

func corsHandlers(reads []string) (fiber.Handler, fiber.Handler) {
	cfg := cors.Config{AllowOriginsFunc: allowedOrigin, AllowMethods: reads}
	allow := cors.New(cfg)

	cfg.AllowHeaders = []string{fiber.HeaderContentType, keyHeader}
	allowHeaders := cors.New(cfg)

	access := func(c fiber.Ctx) error {
		options := c.Method() == fiber.MethodOptions

		if options {
			c.Vary(fiber.HeaderOrigin, fiber.HeaderAccessControlRequestMethod, fiber.HeaderAccessControlRequestHeaders)
		}

		origins := c.Request().Header.PeekAll(fiber.HeaderOrigin)

		if len(origins) > 1 || (len(origins) == 1 && !allowedOrigin(string(origins[0]))) {
			c.Vary(fiber.HeaderOrigin)

			return response.Error(c, fiber.StatusForbidden, "origin_denied", "Origin is not allowed.")
		}

		if options {
			return c.Next()
		}

		return allow(c)
	}

	headers := make(map[string][]string, len(reads))
	for _, method := range reads {
		headers[method] = cfg.AllowHeaders
	}

	preflight := preflightHandler(headers, func(c fiber.Ctx, _ string, withHeaders bool) error {
		if withHeaders {
			return allowHeaders(c)
		}

		return allow(c)
	})

	return access, preflight
}

func preflightHandler(methods map[string][]string, reply func(fiber.Ctx, string, bool) error) fiber.Handler {
	return func(c fiber.Ctx) error {
		h := c.GetReqHeaders()
		requested := h[fiber.HeaderAccessControlRequestMethod]
		headers := h[fiber.HeaderAccessControlRequestHeaders]

		if len(requested) == 0 && len(headers) == 0 {
			return c.SendStatus(fiber.StatusNoContent)
		}

		if len(requested) != 1 || c.Get(fiber.HeaderOrigin) == "" {
			return response.Error(c, fiber.StatusBadRequest, "invalid_preflight", "Preflight requires one method and origin.")
		}

		allowed, ok := methods[requested[0]]
		if !ok || !allowedHeaders(headers, allowed) {
			return response.Error(c, fiber.StatusForbidden, "preflight_denied", "Requested method or headers are not allowed.")
		}

		return reply(c, requested[0], len(headers) > 0)
	}
}

func allowedHeaders(headers, allowed []string) bool {
	for _, line := range headers {
		for name := range strings.SplitSeq(line, ",") {
			name = strings.Trim(name, " \t")
			if !slices.ContainsFunc(allowed, func(h string) bool { return strings.EqualFold(name, h) }) {
				return false
			}
		}
	}

	return true
}

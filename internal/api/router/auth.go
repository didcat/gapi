package router

import (
	"time"

	"did.cat/gapi/internal/api/response"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

const VerifyEmailPath = "/v1/auth/verify"

func Auth(app *fiber.App, cors func(string) (fiber.Handler, fiber.Handler), register, verify, exchange fiber.Handler) {
	add := func(method, path string, max int, handler fiber.Handler) {
		access, preflight := cors(method)
		limit := limiter.New(limiter.Config{
			Max:          max,
			Expiration:   time.Minute,
			LimitReached: rateLimited,
		})

		app.Add([]string{method}, path, access, limit, handler)
		app.Options(path, access, preflight)
		app.All(path, func(c fiber.Ctx) error {
			c.Set(fiber.HeaderAllow, method+", OPTIONS")

			return response.Error(c, fiber.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
		})
	}

	add(fiber.MethodPost, "/v1/auth/register", 10, register)
	add(fiber.MethodGet, VerifyEmailPath, 30, verify)
	add(fiber.MethodPost, "/v1/auth/exchange", 30, exchange)
}

func rateLimited(c fiber.Ctx) error {
	c.Set(fiber.HeaderAccessControlExposeHeaders, fiber.HeaderRetryAfter)

	return response.Error(c, fiber.StatusTooManyRequests, "rate_limited", "Too many requests. Try again later.")
}

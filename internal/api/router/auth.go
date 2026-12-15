package router

import (
	"strings"
	"time"

	"did.cat/gapi/internal/api/response"
	"did.cat/gapi/internal/apikey"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

const VerifyEmailPath = "/v1/auth/verify"

type AuthHandlers struct {
	Register fiber.Handler
	Verify   fiber.Handler
	Exchange fiber.Handler
	Me       fiber.Handler
	Update   fiber.Handler
	Logout   fiber.Handler
}

func Auth(app *fiber.App, cors func(map[string][]string) (fiber.Handler, fiber.Handler), require func(string) fiber.Handler, handlers AuthHandlers) {
	type method struct {
		verb      string
		max       int
		authorize fiber.Handler
		handler   fiber.Handler
		headers   []string
	}

	add := func(path string, methods ...method) {
		headers := make(map[string][]string, len(methods))
		verbs := make([]string, 0, len(methods)+1)
		for _, m := range methods {
			headers[m.verb] = m.headers
			verbs = append(verbs, m.verb)
		}

		allow := strings.Join(append(verbs, fiber.MethodOptions), ", ")
		access, preflight := cors(headers)

		for _, m := range methods {
			limit := limiter.New(limiter.Config{
				Max:          m.max,
				Expiration:   time.Minute,
				LimitReached: rateLimited,
			})

			app.Add([]string{m.verb}, path, access, limit, m.authorize, m.handler)
		}

		app.Options(path, access, func(c fiber.Ctx) error {
			c.Set(fiber.HeaderAllow, allow)

			return preflight(c)
		})
		app.All(path, func(c fiber.Ctx) error {
			c.Set(fiber.HeaderAllow, allow)

			return response.Error(c, fiber.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
		})
	}

	json := []string{fiber.HeaderContentType, apikey.Header}
	session := []string{apikey.Header, fiber.HeaderAuthorization}
	form := []string{fiber.HeaderContentType, apikey.Header, fiber.HeaderAuthorization}
	register := require(apikey.AuthRegister)
	verify := require(apikey.AuthVerify)

	add("/v1/auth/register", method{fiber.MethodPost, 10, register, handlers.Register, json})
	add(VerifyEmailPath, method{fiber.MethodGet, 30, fiber.Ctx.Next, handlers.Verify, []string{fiber.HeaderContentType}})
	add("/v1/auth/exchange", method{fiber.MethodPost, 30, verify, handlers.Exchange, json})
	add("/v1/auth/me",
		method{fiber.MethodGet, 30, verify, handlers.Me, session},
		method{fiber.MethodPatch, 30, register, handlers.Update, form},
	)
	add("/v1/auth/logout", method{fiber.MethodPost, 30, register, handlers.Logout, session})
}

func rateLimited(c fiber.Ctx) error {
	c.Set(fiber.HeaderAccessControlExposeHeaders, fiber.HeaderRetryAfter)

	return response.Error(c, fiber.StatusTooManyRequests, "rate_limited", "Too many requests. Try again later.")
}

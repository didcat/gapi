package router

import (
	"did.cat/gapi/internal/api/response"

	"github.com/gofiber/fiber/v3"
)

const ProfilePicturePrefix = "/v1/profile-pictures/"

func ProfilePictures(app *fiber.App, read fiber.Handler) {
	const path = ProfilePicturePrefix + ":user/:file"
	const allow = "GET, HEAD, OPTIONS"

	app.Add([]string{fiber.MethodGet, fiber.MethodHead}, path, read)
	app.Options(path, func(c fiber.Ctx) error {
		c.Set(fiber.HeaderAllow, allow)

		return c.SendStatus(fiber.StatusNoContent)
	})

	app.All(path, func(c fiber.Ctx) error {
		c.Set(fiber.HeaderAllow, allow)

		return response.Error(c, fiber.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
	})
}

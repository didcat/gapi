package api

import (
	"context"
	"strconv"
	"strings"

	"did.cat/gapi/internal/api/response"
	"did.cat/gapi/internal/api/router"
	"did.cat/gapi/internal/registration"
	"did.cat/gapi/internal/storage"

	"github.com/gofiber/fiber/v3"
)

func (a *Auth) pictureURL(key string) string {
	if a.pictures == nil || !storage.ValidPictureKey(key) {
		return ""
	}

	if url := a.pictures.URL(key); url != "" {
		return url
	}

	if a.origin == "" {
		return ""
	}

	return a.origin + router.ProfilePicturePrefix + strings.TrimPrefix(key, "avatars/")
}

func (a *Auth) presentUser(user registration.User) registration.User {
	if url := a.pictureURL(user.ProfilePictureKey); url != "" {
		user.ProfilePictureURL = &url
	}

	return user
}

func (a *Auth) readPicture(c fiber.Ctx) error {
	c.Set(fiber.HeaderCacheControl, "no-store")
	c.Set("Referrer-Policy", "no-referrer")

	req := c.Request()
	if len(req.URI().QueryString()) > 0 || req.Header.ContentLength() > 0 || c.Get(fiber.HeaderTransferEncoding) != "" {
		return response.Error(c, fiber.StatusBadRequest, "invalid_request", "Picture links accept no query parameters or body.")
	}

	owner := c.Params("user")
	key := "avatars/" + owner + "/" + c.Params("file")
	id, err := strconv.ParseInt(owner, 10, 64)
	if err != nil || !storage.ValidPictureKey(key) {
		return pictureNotFound(c)
	}

	if a.pictures == nil {
		return unavailable(c)
	}

	ctx, cancel := context.WithTimeout(c.Context(), verifyTimeout)
	defer cancel()

	current, err := a.store.HasProfilePicture(ctx, id, key)
	if err != nil {
		return unavailable(c)
	}
	if !current {
		return pictureNotFound(c)
	}

	url, err := a.pictures.Presign(c.Method(), key)
	if err != nil {
		return unavailable(c)
	}

	c.Set(fiber.HeaderLocation, url)

	return c.Status(fiber.StatusFound).Send(nil)
}

func pictureNotFound(c fiber.Ctx) error {
	return response.Error(c, fiber.StatusNotFound, "not_found", "Picture not found.")
}

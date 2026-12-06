package api

import (
	"context"
	"errors"
	"log"
	"time"

	"did.cat/gapi/internal/api/response"
	"did.cat/gapi/internal/registration"
	"did.cat/gapi/internal/storage"

	"github.com/gofiber/fiber/v3"
)

func (a *Auth) patch(c fiber.Ctx) error {
	return sessionRequest(c, 8*time.Second, a.updateProfile)
}

func (a *Auth) updateProfile(c fiber.Ctx, ctx context.Context, token string) error {
	current, err := a.store.SessionUser(ctx, token)
	if err != nil {
		return sessionError(c, err)
	}

	form, err := readProfileForm(c)
	switch {
	case errors.Is(err, errProfileTooLarge):
		return response.Error(c, fiber.StatusRequestEntityTooLarge, "payload_too_large", "Profile upload exceeds the size limit.")
	case errors.Is(err, errProfileMedia):
		return response.Error(c, fiber.StatusUnsupportedMediaType, "unsupported_media_type", "Use multipart/form-data.")
	case err != nil:
		return invalidRequest(c)
	}

	if form.Picture != nil {
		if a.pictures == nil {
			return unavailable(c)
		}

		key, err := storage.NewKey(current.ID, form.ContentType)
		if err != nil {
			return unavailable(c)
		}

		url := a.pictureURL(key)
		if url == "" {
			return unavailable(c)
		}

		if err := a.pictures.Put(ctx, key, form.ContentType, form.Picture); err != nil {
			a.discardPicture(ctx, key)

			return unavailable(c)
		}

		form.Patch.PictureKey = &key
		form.Patch.PictureURL = &url
	}

	user, oldKey, err := a.store.UpdateProfile(ctx, token, form.Patch)
	if err != nil {
		if form.Patch.PictureKey != nil && !errors.Is(err, registration.ErrCommitUnknown) {
			a.discardPicture(ctx, *form.Patch.PictureKey)
		}

		switch {
		case errors.Is(err, registration.ErrUsernameTaken):
			return response.Error(c, fiber.StatusConflict, "username_taken", "Username is already taken.")
		case errors.Is(err, registration.ErrInvalidProfile):
			return invalidRequest(c)
		default:
			return sessionError(c, err)
		}
	}

	if oldKey != "" {
		a.discardPicture(ctx, oldKey)
	}

	return a.userResponse(c, user)
}

func (a *Auth) discardPicture(ctx context.Context, key string) {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()

	if a.pictures == nil || a.pictures.Delete(cleanup, key) != nil {
		log.Print("could not remove an unused profile picture")
	}
}

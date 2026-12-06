package api

import (
	"bytes"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"regexp"
	"unicode/utf8"

	"did.cat/gapi/internal/registration"

	"github.com/gofiber/fiber/v3"
)

const maxFormBytes = maxPictureBytes + (64 << 10)

var (
	errProfileForm  = errors.New("invalid profile form")
	errProfileMedia = errors.New("expected multipart/form-data")
	profileUsername = regexp.MustCompile(`^[A-Za-z0-9]{3,32}$`)
	formBoundary    = regexp.MustCompile(`^[A-Za-z0-9'()+_,./:=? -]{0,69}[A-Za-z0-9'()+_,./:=?-]$`)
)

type profileForm struct {
	Patch       registration.ProfilePatch
	Picture     []byte
	ContentType string
}

func readProfileForm(c fiber.Ctx) (profileForm, error) {
	req := c.Request()
	if len(req.URI().QueryString()) != 0 || len(req.Header.PeekAll(fiber.HeaderContentEncoding)) != 0 {
		return profileForm{}, errProfileForm
	}

	if len(req.Header.PeekAll(fiber.HeaderContentType)) != 1 {
		return profileForm{}, errProfileMedia
	}

	media, params, err := mime.ParseMediaType(c.Get(fiber.HeaderContentType))
	if media != "multipart/form-data" {
		return profileForm{}, errProfileMedia
	}

	if err != nil || !formBoundary.MatchString(params["boundary"]) {
		return profileForm{}, errProfileForm
	}

	if req.Header.ContentLength() > maxFormBytes {
		return profileForm{}, errProfileTooLarge
	}

	var body io.Reader
	if req.IsBodyStream() {
		body = req.BodyStream()
	} else {
		body = bytes.NewReader(req.Body())
	}

	limited := &io.LimitedReader{R: body, N: maxFormBytes + 1}
	parts := multipart.NewReader(limited, params["boundary"])
	seen := make(map[string]bool)

	var form profileForm
	for {
		part, err := parts.NextRawPart()
		if err == io.EOF {
			break
		}

		if limited.N == 0 {
			return profileForm{}, errProfileTooLarge
		}

		if err != nil {
			return profileForm{}, errProfileForm
		}

		err = form.readPart(part, seen)
		if limited.N == 0 {
			return profileForm{}, errProfileTooLarge
		}
		if err != nil {
			return profileForm{}, err
		}
	}

	_, err = io.Copy(io.Discard, limited)
	if limited.N == 0 {
		return profileForm{}, errProfileTooLarge
	}

	if err != nil {
		return profileForm{}, errProfileForm
	}

	if form.Picture != nil {
		form.Picture, form.ContentType, err = encodePicture(form.Picture)
		if err != nil {
			return profileForm{}, err
		}
	}

	return form, nil
}

func (f *profileForm) readPart(part *multipart.Part, seen map[string]bool) error {
	if len(part.Header.Values("Content-Disposition")) != 1 || len(part.Header.Values("Content-Transfer-Encoding")) != 0 ||
		len(part.Header.Values("Content-Encoding")) != 0 {
		return errProfileForm
	}

	disposition, params, err := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
	name := params["name"]
	if err != nil || disposition != "form-data" || name == "" || seen[name] {
		return errProfileForm
	}

	seen[name] = true
	filename, file := params["filename"]
	if name == "profile_picture" {
		data, err := io.ReadAll(io.LimitReader(part, maxPictureBytes+1))
		if len(data) > maxPictureBytes {
			return errProfileTooLarge
		}

		if err != nil {
			return errProfileForm
		}

		if len(data) == 0 {
			empty := ""
			f.Patch.PictureURL = &empty

			return nil
		}

		if filename == "" {
			return errProfileForm
		}

		f.Picture = data

		return nil
	}

	const maxTextBytes = 500 * utf8.UTFMax

	data, err := io.ReadAll(io.LimitReader(part, maxTextBytes+1))
	if err != nil || len(data) > maxTextBytes || !utf8.Valid(data) || bytes.IndexByte(data, 0) != -1 || file {
		return errProfileForm
	}

	value := string(data)
	switch name {
	case "username":
		if !profileUsername.MatchString(value) {
			return errProfileForm
		}

		f.Patch.Username = &value

	case "display_name":
		if value == "" || utf8.RuneCount(data) > 64 {
			return errProfileForm
		}

		f.Patch.DisplayName = &value

	case "bio":
		if utf8.RuneCount(data) > 500 {
			return errProfileForm
		}

		f.Patch.Bio = &value

	default:
		return errProfileForm
	}

	return nil
}

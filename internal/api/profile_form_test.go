package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
)

type formField struct {
	name  string
	value string
	file  bool
}

func formRequest(t *testing.T, fields ...formField) *http.Request {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, field := range fields {
		var part io.Writer
		var err error
		if field.file {
			name := "picture.bin"
			if field.value == "" {
				name = ""
			}

			part, err = writer.CreateFormFile(field.name, name)
		} else {
			part, err = writer.CreateFormField(field.name)
		}

		if err != nil {
			t.Fatal(err)
		}

		if _, err := io.WriteString(part, field.value); err != nil {
			t.Fatal(err)
		}
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPatch, "/form", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	return req
}

func submitForm(t *testing.T) func(*http.Request, int) profileForm {
	t.Helper()

	send := routeClient(t, func(app *fiber.App) {
		app.Patch("/form", func(c fiber.Ctx) error {
			form, err := readProfileForm(c)
			switch {
			case errors.Is(err, errProfileTooLarge):
				return c.SendStatus(413)
			case errors.Is(err, errProfileMedia):
				return c.SendStatus(415)
			case err != nil:
				return c.SendStatus(400)
			}

			return c.JSON(form)
		})
	})

	return func(req *http.Request, status int) profileForm {
		t.Helper()

		res, body := send(req)
		if res.StatusCode != status {
			t.Fatalf("got HTTP %d, want %d", res.StatusCode, status)
		}

		var form profileForm
		if status == 200 {
			if err := json.Unmarshal([]byte(body), &form); err != nil {
				t.Fatal(err)
			}
		}

		return form
	}
}

func TestProfileFormValues(t *testing.T) {
	send := submitForm(t)
	empty := send(formRequest(t), 200)
	if empty.Patch.Username != nil || empty.Patch.DisplayName != nil || empty.Patch.Bio != nil || empty.Patch.PictureURL != nil || empty.Picture != nil {
		t.Fatal("empty form must preserve all fields")
	}

	clearName := send(formRequest(t, formField{"display_name", "", false}), 200)
	if clearName.Patch.DisplayName == nil || *clearName.Patch.DisplayName != "" {
		t.Fatal("empty display name must clear the stored value")
	}

	display := strings.Repeat("猫", 64)
	fields := []formField{{"username", "SomeCat", false}, {"display_name", display, false}, {"bio", "", false}}
	for _, file := range []bool{false, true} {
		form := send(formRequest(t, append(fields, formField{"profile_picture", "", file})...), 200)
		if form.Patch.Username == nil || *form.Patch.Username != "SomeCat" || form.Patch.DisplayName == nil ||
			*form.Patch.DisplayName != display || form.Patch.Bio == nil || *form.Patch.Bio != "" ||
			form.Patch.PictureURL == nil || *form.Patch.PictureURL != "" || form.Picture != nil {
			t.Fatal("profile patch lost a supplied field")
		}
	}

	req := httptest.NewRequest(http.MethodPatch, "/form", strings.NewReader("--x\r\nContent-Disposition: form-data; name=\"profile_picture\"; filename=\"empty.png\"\r\n\r\n\r\n--x--\r\n"))
	req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	cleared := send(req, 200)
	if cleared.Patch.PictureURL == nil || *cleared.Patch.PictureURL != "" || cleared.Picture != nil {
		t.Fatal("zero-byte picture must clear the field")
	}

	png := pictureData(t, image.Rect(0, 0, 3, 2), "png")
	form := send(formRequest(t, formField{"profile_picture", string(png), true}), 200)
	if len(form.Picture) == 0 || form.ContentType != "image/png" || form.Patch.PictureURL != nil {
		t.Fatal("expected file content and detected MIME type")
	}
}

func TestProfileFormRejections(t *testing.T) {
	send := submitForm(t)
	for _, tc := range []struct {
		name, value string
		file        bool
	}{
		{"email", "x@example.com", false}, {"unknown", "x", false},
		{"username", "ab", false}, {"username", "bad-name", false}, {"username", strings.Repeat("a", 33), false},
		{"username", "", false}, {"display_name", strings.Repeat("é", 65), false},
		{"bio", strings.Repeat("猫", 501), false}, {"bio", "\xff", false}, {"bio", "text\x00", false},
		{"bio", "file", true}, {"profile_picture", "https://example.org/photo", false}, {"profile_picture", "corrupt", true},
	} {
		send(formRequest(t, formField(tc)), 400)
	}

	send(formRequest(t, formField{"bio", "", false}, formField{"bio", "again", false}), 400)

	req := formRequest(t)
	req.URL.RawQuery = "email=ignored"
	send(req, 400)

	req = formRequest(t)
	req.Header.Set("Content-Encoding", "gzip")
	send(req, 400)

	for _, tc := range []struct {
		contentType, body string
		status            int
	}{
		{"application/json", "{}", 415},
		{"multipart/form-data", "", 400},
		{"multipart/form-data; boundary=x", "--x\r\nContent-Disposition: form-data; name=\"bio\"\r\n\r\nunfinished", 400},
	} {
		req := httptest.NewRequest(http.MethodPatch, "/form", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", tc.contentType)
		send(req, tc.status)
	}
}

func TestProfileFormLimits(t *testing.T) {
	send := submitForm(t)

	file := formRequest(t, formField{"profile_picture", strings.Repeat("x", maxPictureBytes+1), true})
	file.ContentLength = -1
	send(file, 413)

	body := formRequest(t)
	body.Body = io.NopCloser(io.MultiReader(body.Body, strings.NewReader(strings.Repeat("x", maxFormBytes))))
	body.ContentLength = -1
	send(body, 413)
}

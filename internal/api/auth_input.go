package api

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/mail"
	"strings"

	"did.cat/gapi/internal/api/response"

	"github.com/gofiber/fiber/v3"
)

const maxAuthBody = 8 << 10

type registrationInput struct {
	Email       string `json:"email"`
	RedirectURL string `json:"redirect_url"`
	Locale      string `json:"locale"`
}

func readJSON(c fiber.Ctx, dst any) bool {
	req := c.Request()
	media, _, err := mime.ParseMediaType(c.Get(fiber.HeaderContentType))
	if err != nil || media != fiber.MIMEApplicationJSON || len(req.URI().QueryString()) != 0 ||
		req.Header.ContentLength() > maxAuthBody || c.Get(fiber.HeaderContentEncoding) != "" {
		return false
	}

	var body []byte
	if req.IsBodyStream() {
		body, err = io.ReadAll(io.LimitReader(req.BodyStream(), maxAuthBody+1))
	} else {
		body = req.Body()
	}

	if err != nil || len(body) > maxAuthBody {
		return false
	}

	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()

	return decoder.Decode(dst) == nil && decoder.Decode(new(json.RawMessage)) == io.EOF
}

func mailbox(raw string) (string, bool) {
	if len(raw) > 254 || strings.ContainsAny(raw, "\r\n") {
		return "", false
	}

	address, err := mail.ParseAddress(raw)
	if err != nil || address.Address != raw || address.Name != "" {
		return "", false
	}

	local, domain, ok := strings.Cut(raw, "@")
	if !ok || len(local) > 64 || !strings.Contains(domain, ".") {
		return "", false
	}

	for _, ch := range raw {
		if ch < '!' || ch > '~' {
			return "", false
		}
	}

	return strings.ToLower(raw), true
}

func invalidRequest(c fiber.Ctx) error {
	return response.Error(c, fiber.StatusBadRequest, "invalid_request", "Invalid authentication request.")
}

package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
)

func TestMailbox(t *testing.T) {
	if address, ok := mailbox("User+tag@Example.org"); !ok || address != "user+tag@example.org" {
		t.Fatal("expected a canonical address with its tag")
	}

	for _, address := range []string{
		"", "user", "Name <user@example.org>", "user@example.org\r\nBcc: other@example.org",
		"user@example.org,other@example.org", strings.Repeat("x", 65) + "@example.org",
	} {
		if _, ok := mailbox(address); ok {
			t.Fatal("expected an invalid mailbox")
		}
	}
}

func TestAuthRequestBody(t *testing.T) {
	const valid = `{"email":"user@example.org","redirect_url":"https://did.cat/callback"}`
	send := routeClient(t, func(app *fiber.App) {
		app.Post("/", func(c fiber.Ctx) error {
			var input registrationInput
			if !readJSON(c, &input) {
				return invalidRequest(c)
			}

			return c.SendStatus(http.StatusNoContent)
		})
	})

	for _, tc := range []struct {
		content, body, path string
		stream              bool
		status              int
	}{
		{"application/json", valid, "/", false, 204},
		{"application/json; charset=utf-8", valid, "/", true, 204},
		{"text/plain", valid, "/", false, 400},
		{"application/json", valid, "/?token=example", false, 400},
		{"application/json", `{"unexpected":true}`, "/", false, 400},
		{"application/json", valid + "{}", "/", false, 400},
		{"application/json", strings.Repeat(" ", maxAuthBody) + valid, "/", true, 400},
	} {
		var body io.Reader = strings.NewReader(tc.body)
		if tc.stream {
			body = io.LimitReader(body, int64(len(tc.body)))
		}

		req := httptest.NewRequest(http.MethodPost, tc.path, body)
		req.Header.Set("Content-Type", tc.content)

		if res, _ := send(req); res.StatusCode != tc.status {
			t.Fatalf("content %q, stream=%t: got %d, want %d", tc.content, tc.stream, res.StatusCode, tc.status)
		}
	}
}

package api

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"did.cat/gapi/internal/apikey"

	"github.com/gofiber/fiber/v3"
)

func TestScopeGuard(t *testing.T) {
	var calls atomic.Int32
	verify := func(ctx context.Context, key, scope string) error {
		calls.Add(1)
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > verifyTimeout || scope != apikey.MetricsRead {
			t.Error("incorrect verification scope or deadline")
		}

		switch key {
		case "allowed":
			return nil
		case "denied":
			return apikey.ErrScope
		case "unavailable":
			return errors.New("private database details")
		default:
			return apikey.ErrInvalid
		}
	}

	send := routeClient(t, func(app *fiber.App) {
		app.Get("/", requireScope(verify, apikey.MetricsRead), func(c fiber.Ctx) error {
			return c.SendStatus(fiber.StatusNoContent)
		})
	})

	for _, tc := range []struct {
		keys   []string
		status int
		code   string
		calls  int32
	}{
		{nil, 401, "unauthorized", 0},
		{[]string{""}, 401, "unauthorized", 0},
		{[]string{"allowed", "allowed"}, 401, "unauthorized", 0},
		{[]string{"unknown"}, 401, "unauthorized", 1},
		{[]string{"denied"}, 403, "insufficient_scope", 1},
		{[]string{"unavailable"}, 503, "service_unavailable", 1},
		{[]string{"allowed"}, 204, "", 1},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		for _, key := range tc.keys {
			r.Header.Add(keyHeader, key)
		}

		res, body := send(r)
		if res.StatusCode != tc.status || calls.Swap(0) != tc.calls {
			t.Fatalf("expected %d and %d lookups, got status %d", tc.status, tc.calls, res.StatusCode)
		}

		if tc.code != "" && (!strings.Contains(body, `"code":"`+tc.code+`"`) ||
			strings.Contains(body, "private") || res.Header.Get("Cache-Control") != "no-store") {
			t.Fatalf("unexpected authorization response %s", body)
		}
	}
}

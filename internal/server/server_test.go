package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
)

func TestShutdownWithActiveRequest(t *testing.T) {
	for _, tc := range []struct {
		name   string
		finish bool
		grace  time.Duration
	}{
		{"drain", true, 3 * time.Second},
		{"force close", false, 50 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}

			ctx, stop := context.WithCancel(t.Context())
			defer stop()

			release := make(chan struct{})
			finished := make(chan struct{})
			routes := func(app *fiber.App) {
				app.Get("/", func(c fiber.Ctx) error {
					defer close(finished)
					stop()

					select {
					case <-release:
						return c.SendStatus(fiber.StatusNoContent)
					case <-c.Context().Done():
						return c.Context().Err()
					}
				})

				if tc.finish {
					app.Hooks().OnPreShutdown(func() error {
						close(release)

						return nil
					})
				}
			}

			done := make(chan error, 1)
			go func() {
				done <- Serve(ctx, ln, tc.grace, routes)
			}()

			client := http.Client{Timeout: 5 * time.Second}
			resp, reqErr := client.Get("http://" + ln.Addr().String())
			if resp != nil {
				defer resp.Body.Close()
			}

			stop()

			select {
			case err := <-done:
				if tc.finish {
					if err != nil || reqErr != nil || resp.StatusCode != http.StatusNoContent {
						t.Fatalf("request did not drain cleanly: serve %v, request %v", err, reqErr)
					}
				} else if !errors.Is(err, context.DeadlineExceeded) || reqErr == nil {
					t.Fatalf("expected forced closure: serve %v, request %v", err, reqErr)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("server did not stop")
			}

			select {
			case <-finished:
			case <-time.After(time.Second):
				t.Fatal("request handler did not exit")
			}
		})
	}
}

func TestCancelBeforeServing(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	ctx, stop := context.WithCancel(t.Context())
	defer stop()

	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, ln, time.Second, func(*fiber.App) { stop() })
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("startup cancellation did not stop the listener")
	}
}

func TestListenRejectsOccupiedAddress(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	if err := Listen(t.Context(), ln.Addr().String(), nil); err == nil {
		t.Fatal("expected a listen error")
	}
}

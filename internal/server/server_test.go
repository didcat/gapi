package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
	"time"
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
			srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				defer close(finished)
				stop()

				select {
				case <-release:
					w.WriteHeader(http.StatusNoContent)
				case <-r.Context().Done():
				}
			})}

			if tc.finish {
				srv.RegisterOnShutdown(func() { close(release) })
			}

			done := make(chan error, 1)
			go func() {
				done <- serve(ctx, srv, ln, tc.grace)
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

func TestListenRejectsOccupiedAddress(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	if err := Listen(t.Context(), ln.Addr().String(), http.NotFoundHandler()); err == nil {
		t.Fatal("expected a listen error")
	}
}

package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"
)

func Listen(ctx context.Context, address string, handler http.Handler) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", address)
	if err != nil {
		return fmt.Errorf("listen for HTTP: %w", err)
	}

	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       time.Minute,
		BaseContext: func(net.Listener) context.Context {
			return context.WithoutCancel(ctx)
		},
	}

	return serve(ctx, srv, ln, 10*time.Second)
}

func serve(ctx context.Context, srv *http.Server, ln net.Listener, grace time.Duration) error {
	stopped := make(chan struct{})
	drained := make(chan error, 1)

	go func() {
		select {
		case <-ctx.Done():
		case <-stopped:
		}

		drain, cancel := context.WithTimeout(context.WithoutCancel(ctx), grace)
		defer cancel()

		err := srv.Shutdown(drain)
		if err != nil {
			err = errors.Join(err, srv.Close())
		}

		drained <- err
	}()

	err := srv.Serve(ln)
	close(stopped)

	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}

	return errors.Join(err, <-drained)
}

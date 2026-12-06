package server

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/valyala/fasthttp"
)

func Serve(ctx context.Context, ln net.Listener, grace time.Duration, routes func(*fiber.App)) error {
	app := fiber.New(fiber.Config{
		CaseSensitive:                true,
		StrictRouting:                true,
		StreamRequestBody:            true,
		DisablePreParseMultipartForm: true,
		ReadTimeout:                  5 * time.Second,
		WriteTimeout:                 10 * time.Second,
		IdleTimeout:                  time.Minute,
	})

	base, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()

	app.Use(func(c fiber.Ctx) error {
		req, end := context.WithCancel(base)
		defer end()

		c.SetContext(req)

		err := c.Next()

		rejected := err != nil || c.Response().StatusCode() >= fiber.StatusBadRequest
		if rejected && hasUpload(&c.Request().Header) {
			if conn, ok := c.RequestCtx().Conn().(*uploadConn); ok {
				conn.rejected.Store(true)
			}
		}

		return err
	})

	routes(app)

	srv := app.Server()
	srv.HeaderReceived = func(h *fasthttp.RequestHeader) fasthttp.RequestConfig {
		if hasUpload(h) {
			// The probes reject bodies without consuming the stream.
			h.SetConnectionClose()
		}

		return fasthttp.RequestConfig{ReadTimeout: 10 * time.Second}
	}
	srv.CloseOnShutdown = true
	srv.SecureErrorLogMessage = true

	var mu sync.Mutex
	conns := make(map[net.Conn]struct{})
	srv.ConnState = func(conn net.Conn, state fasthttp.ConnState) {
		switch state {
		case fasthttp.StateNew:
			mu.Lock()
			conns[conn] = struct{}{}
			mu.Unlock()
		case fasthttp.StateClosed, fasthttp.StateHijacked:
			mu.Lock()
			delete(conns, conn)
			mu.Unlock()
		}
	}

	stop := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stop()

	err := app.Listener(uploadListener{ln}, fiber.ListenConfig{DisableStartupMessage: true})
	drainErr := app.ShutdownWithTimeout(grace)
	if errors.Is(drainErr, net.ErrClosed) {
		drainErr = nil
	}

	if drainErr != nil {
		mu.Lock()
		for conn := range conns {
			if tcp, ok := conn.(*uploadConn); ok {
				conn = tcp.TCPConn
			}

			_ = conn.Close()
		}
		mu.Unlock()
	}

	return errors.Join(err, drainErr)
}

func hasUpload(h *fasthttp.RequestHeader) bool {
	length := h.ContentLength()

	return length > 0 || length == -1
}

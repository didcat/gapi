package server

import (
	"io"
	"net"
	"sync/atomic"
	"time"
)

const closeTimeout = 500 * time.Millisecond
const closeReadLimit = 256 << 10

type uploadListener struct {
	net.Listener
}

func (ln uploadListener) Accept() (net.Conn, error) {
	conn, err := ln.Listener.Accept()
	if err != nil {
		return nil, err
	}

	if tcp, ok := conn.(*net.TCPConn); ok {
		return &uploadConn{TCPConn: tcp}, nil
	}

	return conn, nil
}

type uploadConn struct {
	*net.TCPConn
	rejected atomic.Bool
}

func (c *uploadConn) Close() error {
	// After fasthttp flushes the response, half-close before discarding outstanding upload bytes.
	if c.rejected.Swap(false) && c.CloseWrite() == nil {
		if err := c.SetReadDeadline(time.Now().Add(closeTimeout)); err == nil {
			_, _ = io.CopyN(io.Discard, c.TCPConn, closeReadLimit)
		}
	}

	return c.TCPConn.Close()
}

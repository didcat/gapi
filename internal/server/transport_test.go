package server

import (
	"io"
	"net"
	"testing"
	"time"
)

func TestRejectedUploadClose(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	for _, name := range []string{"finished", "stalled"} {
		t.Run(name, func(t *testing.T) {
			client, err := net.DialTCP("tcp4", nil, ln.Addr().(*net.TCPAddr))
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()

			conn, err := (uploadListener{ln}).Accept()
			if err != nil {
				t.Fatal(err)
			}
			server := conn.(*uploadConn)
			defer server.TCPConn.Close()

			if _, err := io.WriteString(server, "rejected"); err != nil {
				t.Fatal(err)
			}
			server.rejected.Store(true)

			done := make(chan error, 1)
			go func() { done <- server.Close() }()

			if err := client.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
				t.Fatal(err)
			}
			reply, err := io.ReadAll(client)
			if err != nil || string(reply) != "rejected" {
				t.Fatalf("incomplete rejection: %q, %v", reply, err)
			}

			select {
			case <-done:
				t.Fatal("the connection closed before the client finished its upload")
			default:
			}

			if name == "finished" {
				if _, err := io.WriteString(client, "last bytes"); err != nil {
					t.Fatal(err)
				}

				if err := client.CloseWrite(); err != nil {
					t.Fatal(err)
				}
			}

			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(closeTimeout + time.Second):
				t.Fatal("the connection exceeded the close deadline")
			}
		})
	}
}

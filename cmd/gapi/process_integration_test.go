//go:build integration && unix

package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestServiceProcess(t *testing.T) {
	dsn := os.Getenv("GAPI_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("set GAPI_TEST_DATABASE_URL to a disposable PostgreSQL instance")
	}

	bin := filepath.Join(t.TempDir(), "gapi")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build gapi: %v\n%s", err, out)
	}

	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	address := ln.Addr().String()
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		t.Fatal(err)
	}

	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PORT", port)
	t.Setenv("DATABASE_URL", dsn)

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, bin)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	var exitErr error

	go func() {
		exitErr = cmd.Wait()
		close(done)
	}()

	defer func() {
		cancel()
		<-done
	}()

	client := http.Client{Timeout: time.Second}
	for {
		resp, err := client.Get("http://" + address + "/v1/ready")
		if err == nil {
			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()

			if err != nil || resp.StatusCode != http.StatusOK || strings.TrimSpace(string(body)) != `{"data":{"status":"ready"}}` {
				t.Fatal("the service did not return the ready response")
			}

			break
		}

		select {
		case <-done:
			t.Fatalf("service exited before readiness: %v", exitErr)
		case <-time.After(20 * time.Millisecond):
		}
	}

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}

	<-done
	if exitErr != nil {
		t.Fatalf("service did not exit cleanly on SIGTERM: %v", exitErr)
	}
}

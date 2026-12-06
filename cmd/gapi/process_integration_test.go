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

	"github.com/jackc/pgx/v5"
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

			if err != nil || resp.StatusCode != http.StatusUnauthorized || !strings.Contains(string(body), `"code":"unauthorized"`) {
				t.Fatal("the service did not require an API key")
			}

			break
		}

		select {
		case <-done:
			t.Fatalf("service exited before readiness: %v", exitErr)
		case <-time.After(20 * time.Millisecond):
		}
	}

	checkProcessKey(t, ctx, &client, dsn, address)

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}

	<-done
	if exitErr != nil {
		t.Fatalf("service did not exit cleanly on SIGTERM: %v", exitErr)
	}
}

func checkProcessKey(t *testing.T, ctx context.Context, client *http.Client, dsn, address string) {
	t.Helper()

	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)

	var key, fingerprint string
	err = conn.QueryRow(ctx, "SELECT * FROM issue_api_key('process-test', ARRAY['metrics:read'])").Scan(&key, &fingerprint)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if _, err := conn.Exec(ctx, "DELETE FROM api_keys WHERE key_hash = decode($1, 'hex')", fingerprint); err != nil {
			t.Error(err)
		}
	}()

	check := func(method, path string, status int, want string) {
		t.Helper()

		req, err := http.NewRequestWithContext(ctx, method, "http://"+address+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-API-Key", key)

		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()

		body, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != status || strings.TrimSpace(string(body)) != want {
			t.Fatalf("%s %s: expected %d and %q, got status %d", method, path, status, want, res.StatusCode)
		}
	}

	check("GET", "/v1/ready", 200, `{"data":{"status":"ready"}}`)
	check("HEAD", "/v1/health", 200, "")

	if _, err := conn.Exec(ctx, "UPDATE api_keys SET scopes = '{}' WHERE key_hash = decode($1, 'hex')", fingerprint); err != nil {
		t.Fatal(err)
	}
	check("HEAD", "/v1/ready", 403, "")

	if _, err := conn.Exec(ctx, "UPDATE api_keys SET revoked_at = now() WHERE key_hash = decode($1, 'hex')", fingerprint); err != nil {
		t.Fatal(err)
	}
	check("GET", "/v1/health", 401, `{"error":{"code":"unauthorized","message":"A valid API key is required."}}`)
	check("HEAD", "/v1/ready", 401, "")
}

//go:build integration

package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"did.cat/gapi/internal/apikey"
	"did.cat/gapi/internal/config"
	"did.cat/gapi/internal/registration"
	"did.cat/gapi/internal/server"
	"did.cat/gapi/internal/storage"
)

func TestPrivatePictureHTTP(t *testing.T) {
	const origin = "https://api.example.org"
	const me = "/v1/auth/me"
	const prefix = "/v1/profile-pictures/"
	const file = "1234567890abcdef1234567890abcdef.jpg"
	const external = "https://legacy.example.org/picture.png"

	ctx := t.Context()
	pool := authDatabase(t)
	objects := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if (req.Method != "PUT" && req.Method != "DELETE") || !strings.HasPrefix(req.URL.Path, "/pictures/avatars/") {
			t.Error("unexpected object request")
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	t.Cleanup(objects.Close)

	cfg := config.Storage{Endpoint: objects.URL, Bucket: "pictures", Region: "us-east-1", AccessKeyID: "fixture", SecretAccessKey: "fixture"}
	store := registration.NewStore(pool, time.Minute, time.Minute, time.Hour)
	auth := NewAuth(config.Auth{Origin: origin}, store, nil, storage.New(cfg))

	var id int64
	if err := pool.QueryRow(ctx, "INSERT INTO users (email) VALUES ('picture@example.org') RETURNING id").Scan(&id); err != nil {
		t.Fatal(err)
	}
	folder := strconv.FormatInt(id, 10) + "/"
	key := "avatars/" + folder + file
	const setPicture = "UPDATE users SET profile_picture_key = $1, profile_picture_url = $2 WHERE id = $3"
	if _, err := pool.Exec(ctx, setPicture, key, objects.URL+"/pictures/"+key, id); err != nil {
		t.Fatal(err)
	}

	token := strings.Repeat("x", 43)
	hash := sha256.Sum256([]byte(token))
	const session = `INSERT INTO sessions (user_id, exchange_hash, exchange_expires_at, expires_at)
		VALUES ($1, $2, now() + interval '1 min', now() + interval '1 hour')`
	if _, err := pool.Exec(ctx, session, id, hash[:]); err != nil {
		t.Fatal(err)
	}
	var appKey string
	if err := pool.QueryRow(ctx, "SELECT api_key FROM issue_api_key('pictures', ARRAY['auth:verify','auth:register'])").Scan(&appKey); err != nil {
		t.Fatal("cannot issue test application key")
	}

	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	run, stop := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- server.Serve(run, ln, time.Second, Routes(pool.Ping, apikey.NewVerifier(pool), auth)) }()
	t.Cleanup(func() {
		stop()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})

	client := http.Client{
		Transport: &http.Transport{}, Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	t.Cleanup(client.CloseIdleConnections)

	send := func(req *http.Request, status int, dest any) http.Header {
		t.Helper()

		req.URL.Scheme = "http"
		req.URL.Host = ln.Addr().String()
		req.RequestURI = ""

		res, err := client.Do(req)
		if err != nil {
			t.Fatal("test HTTP request failed")
		}
		defer res.Body.Close()

		if res.StatusCode != status {
			t.Fatalf("%s %s returned %d, want %d", req.Method, req.URL.Path, res.StatusCode, status)
		}

		if dest != nil {
			if err := json.NewDecoder(res.Body).Decode(dest); err != nil {
				t.Fatal("invalid profile response")
			}
		}

		return res.Header
	}

	req := httptest.NewRequest("POST", "/v1/auth/exchange", strings.NewReader(`{"token":"`+token+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(keyHeader, appKey)
	var exchange struct{ Data registration.Session }
	send(req, 200, &exchange)
	stable := origin + prefix + folder + file
	if exchange.Data.Token == "" || exchange.Data.User.ProfilePictureURL == nil || *exchange.Data.User.ProfilePictureURL != stable {
		t.Fatal("exchange did not expose the stable picture URL for an existing managed object")
	}

	profile := func(req *http.Request) string {
		t.Helper()

		req.URL.Path = me
		req.Header.Set(keyHeader, appKey)
		req.Header.Set("Authorization", "Bearer "+exchange.Data.Token)
		var reply struct{ Data registration.User }
		send(req, 200, &reply)

		if reply.Data.ProfilePictureURL == nil {
			return ""
		}
		return *reply.Data.ProfilePictureURL
	}

	if profile(httptest.NewRequest("GET", me, nil)) != stable || profile(formRequest(t, formField{"bio", "Hi", false})) != stable {
		t.Fatal("profile read or edit exposed an unstable picture URL")
	}

	cdn := cfg
	cdn.PublicBaseURL = "https://cdn.example.org/assets"
	cdnAuth := NewAuth(config.Auth{Origin: origin}, store, nil, storage.New(cdn))
	cdnSend := routeClient(t, Routes(pool.Ping, apikey.NewVerifier(pool), cdnAuth))
	req = httptest.NewRequest("GET", me, nil)
	req.Header.Set(keyHeader, appKey)
	req.Header.Set("Authorization", "Bearer "+exchange.Data.Token)
	res, body := cdnSend(req)
	var reply struct{ Data registration.User }
	if res.StatusCode != 200 || json.Unmarshal([]byte(body), &reply) != nil || reply.Data.ProfilePictureURL == nil ||
		*reply.Data.ProfilePictureURL != cdn.PublicBaseURL+"/"+key {
		t.Fatal("existing managed object did not use the configured CDN URL")
	}

	path := prefix + folder + file
	for _, method := range []string{"GET", "HEAD"} {
		headers := send(httptest.NewRequest(method, path, nil), 302, nil)
		if headers.Get("Cache-Control") != "no-store" || headers.Get("Referrer-Policy") != "no-referrer" {
			t.Fatal("missing private redirect headers")
		}
		signed, err := url.Parse(headers.Get("Location"))
		if err != nil || signed.Scheme+"://"+signed.Host != objects.URL || signed.Path != "/pictures/"+key ||
			signed.Query().Get("X-Amz-Expires") != "300" || !pictureSignature(method, signed, cfg) {
			t.Fatal("invalid short-lived object redirect for " + method)
		}
	}

	picture := pictureData(t, image.Rect(0, 0, 2, 2), "png")
	next := profile(formRequest(t, formField{"profile_picture", string(picture), true}))
	base := origin + prefix + folder
	if !strings.HasPrefix(next, base) || !regexp.MustCompile(`^[a-f0-9]{32}\.png$`).MatchString(strings.TrimPrefix(next, base)) {
		t.Fatal("uploaded picture omitted the stable PNG URL")
	}

	missing := func(path string) {
		t.Helper()

		headers := send(httptest.NewRequest("GET", path, nil), 404, nil)
		if headers.Get("Location") != "" {
			t.Fatal("unexpected redirect for an unknown picture")
		}
	}
	missing(path)
	missing(prefix + "other-bucket/" + file)
	missing(prefix + strconv.FormatInt(id+1, 10) + "/" + strings.TrimPrefix(next, base))

	if profile(formRequest(t, formField{"profile_picture", "", false})) != "" {
		t.Fatal("cleared picture still exposed a URL")
	}
	missing(strings.TrimPrefix(next, origin))

	if _, err := pool.Exec(ctx, setPicture, nil, external, id); err != nil {
		t.Fatal(err)
	}
	if profile(httptest.NewRequest("GET", me, nil)) != external {
		t.Fatal("legacy external URL changed")
	}
}

func pictureSignature(method string, u *url.URL, cfg config.Storage) bool {
	query := u.Query()
	stamp := query.Get("X-Amz-Date")
	if _, err := time.Parse("20060102T150405Z", stamp); err != nil {
		return false
	}

	scope := stamp[:8] + "/" + cfg.Region + "/s3/aws4_request"
	const algorithm = "AWS4-HMAC-SHA256"
	if query.Get("X-Amz-Algorithm") != algorithm || query.Get("X-Amz-Credential") != cfg.AccessKeyID+"/"+scope || query.Get("X-Amz-SignedHeaders") != "host" {
		return false
	}

	got, err := hex.DecodeString(query.Get("X-Amz-Signature"))
	if err != nil {
		return false
	}
	query.Del("X-Amz-Signature")
	canonical := method + "\n" + u.EscapedPath() + "\n" + query.Encode() + "\nhost:" + u.Host + "\n\nhost\nUNSIGNED-PAYLOAD"
	sum := sha256.Sum256([]byte(canonical))
	key := []byte("AWS4" + cfg.SecretAccessKey)
	for _, value := range strings.Split(scope, "/") {
		h := hmac.New(sha256.New, key)
		io.WriteString(h, value)
		key = h.Sum(nil)
	}

	h := hmac.New(sha256.New, key)
	io.WriteString(h, algorithm+"\n"+stamp+"\n"+scope+"\n"+hex.EncodeToString(sum[:]))

	return hmac.Equal(got, h.Sum(nil))
}

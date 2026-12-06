package storage

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"did.cat/gapi/internal/config"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestAWSSignature(t *testing.T) {
	client := &Client{cfg: config.Storage{
		Region: "us-east-1", AccessKeyID: "AKIAIOSFODNN7EXAMPLE", SecretAccessKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
	}}

	req, err := http.NewRequest(http.MethodGet, "https://examplebucket.s3.amazonaws.com/?lifecycle=", nil)
	if err != nil {
		t.Fatal(err)
	}

	client.sign(req, nil, time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC))

	const expected = "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request, SignedHeaders=host;x-amz-content-sha256;x-amz-date, Signature=fea454ca298b7da1c68078a5d1bdbfbbe0d65c699e0f91ac7a200a0136783543"
	if req.Header.Get("Authorization") != expected {
		t.Fatal("signature differs from the published AWS S3 example")
	}
}

func TestPictureObjects(t *testing.T) {
	client := New(config.Storage{Endpoint: "https://storage.example.org", PublicBaseURL: "https://cdn.example.org", Bucket: "test"})
	key, err := NewKey(42, "image/jpeg")
	if err != nil || !strings.HasPrefix(key, "avatars/42/") || !strings.HasSuffix(key, ".jpg") {
		t.Fatal("expected an account-specific JPEG key")
	}

	if next, err := NewKey(42, "image/jpeg"); err != nil || next == key || client.URL(next) != "https://cdn.example.org/"+next {
		t.Fatal("expected a new object URL")
	}

	calls := 0
	status := http.StatusOK
	client.client.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.String() != client.cfg.Endpoint+"/test/"+key || req.Header.Get("Authorization") == "" {
			t.Fatal("incorrect storage request")
		}

		if req.Method == http.MethodPut {
			if req.Header.Get("Content-Type") != "image/jpeg" || !strings.Contains(req.Header.Get("Authorization"), "SignedHeaders=content-type;host;") {
				t.Fatal("incorrect content type or signed headers")
			}
		} else if req.Method != http.MethodDelete || req.Header.Get("Content-Type") != "" {
			t.Fatal("incorrect delete request")
		}

		return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("private"))}, nil
	})

	ctx := t.Context()
	if err := client.Put(ctx, key, "image/jpeg", []byte("picture")); err != nil {
		t.Fatal(err)
	}

	if err := client.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}

	if err := client.Delete(ctx, "../bucket"); err == nil || client.URL("../bucket") != "" {
		t.Fatal("accepted arbitrary object key")
	}

	if err := client.Put(ctx, key, "image/png", []byte("png")); err == nil {
		t.Fatal("accepted mismatched media type")
	}

	if err := client.Put(ctx, key, "image/jpeg", make([]byte, MaxPictureBytes+1)); err == nil || calls != 2 {
		t.Fatal("invalid data reached storage")
	}

	status = http.StatusForbidden
	if err := client.Delete(ctx, key); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("expected a sanitized storage error")
	}

	client.client.Transport = roundTrip(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("private transport details")
	})
	cancelled, cancel := context.WithCancel(ctx)
	cancel()

	if err := client.Delete(cancelled, key); !errors.Is(err, context.Canceled) {
		t.Fatal("expected cancellation")
	}
}

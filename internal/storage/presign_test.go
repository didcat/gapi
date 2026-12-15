package storage

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"did.cat/gapi/internal/config"
)

func TestAWSPresignExample(t *testing.T) {
	client := &Client{cfg: config.Storage{
		Region: "us-east-1", AccessKeyID: "AKIAIOSFODNN7EXAMPLE", SecretAccessKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
	}}
	object := url.URL{Scheme: "https", Host: "examplebucket.s3.amazonaws.com", Path: "/test.txt"}
	now := time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC)
	signed, err := url.Parse(client.presign(http.MethodGet, object, now, 24*time.Hour))

	const expected = "aeeed9bbccd4d02ee5c0109b86d86835f995330da4c265957d157751f604d404"
	if err != nil || signed.Query().Get("X-Amz-Signature") != expected {
		t.Fatal("signature differs from the published AWS presigned GET example")
	}
}

func TestPathStylePresign(t *testing.T) {
	client := New(config.Storage{
		Endpoint: "https://objects.example.org:8443", Bucket: "avatars", Region: "auto",
		AccessKeyID: "test", SecretAccessKey: "local-only-test",
	})
	const key = "avatars/5/0123456789abcdef0123456789abcdef.png"
	object, err := client.objectURL(key)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2025, 12, 30, 0, 0, 0, 0, time.UTC)
	for method, expected := range map[string]string{
		http.MethodGet:  "47e4ab04349402590746c9f09ac46bc19dd4b2079dee5119f155e99d4ca3281c",
		http.MethodHead: "313a172558c9a0a311b336ff88903f4f331111f23a71b5d4c548e41388389f46",
	} {
		signed, err := url.Parse(client.presign(method, *object, now, 5*time.Minute))
		if err != nil || signed.Query().Get("X-Amz-Signature") != expected {
			t.Fatal("path-style signature differs from botocore")
		}

		raw, err := client.Presign(method, key)
		if err != nil {
			t.Fatal("managed object presigning failed")
		}

		u, err := url.Parse(raw)
		if err != nil || u.Host != "objects.example.org:8443" || u.Path != "/avatars/"+key ||
			u.Query().Get("X-Amz-Expires") != "300" || u.Query().Get("X-Amz-SignedHeaders") != "host" {
			t.Fatal("unexpected object endpoint, lifetime or required headers")
		}
	}

	if client.URL(key) != "" {
		t.Fatal("private object should have no CDN URL")
	}

	for _, tc := range []struct{ method, key string }{
		{http.MethodPut, key}, {http.MethodDelete, key}, {http.MethodGet, "../secret"}, {http.MethodHead, key + "?extra=1"},
	} {
		if result, err := client.Presign(tc.method, tc.key); err == nil || result != "" {
			t.Fatal("invalid method or key accepted")
		}
	}

	client.cfg.Endpoint = "https://objects.example.org:443"
	object, err = client.objectURL(key)
	if err != nil || object.Host != "objects.example.org" {
		t.Fatal("signed host must match the browser's default port serialization")
	}
}

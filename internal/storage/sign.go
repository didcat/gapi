package storage

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const signatureTime = "20060102T150405Z"

func digest(body []byte) string {
	sum := sha256.Sum256(body)

	return hex.EncodeToString(sum[:])
}

func mac(key []byte, text string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(text))

	return h.Sum(nil)
}

func (c *Client) sign(req *http.Request, body []byte, now time.Time) {
	stamp := now.UTC().Format(signatureTime)
	payload := digest(body)
	req.Header.Set("X-Amz-Date", stamp)
	req.Header.Set("X-Amz-Content-Sha256", payload)

	headers := "host:" + req.URL.Host + "\nx-amz-content-sha256:" + payload + "\nx-amz-date:" + stamp + "\n"
	names := "host;x-amz-content-sha256;x-amz-date"
	if kind := req.Header.Get("Content-Type"); kind != "" {
		headers = "content-type:" + kind + "\n" + headers
		names = "content-type;" + names
	}

	canonical := strings.Join([]string{req.Method, req.URL.EscapedPath(), req.URL.RawQuery, headers, names, payload}, "\n")
	scope := c.scope(stamp)
	signature := c.signature(canonical, stamp, scope)

	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+c.cfg.AccessKeyID+"/"+scope+", SignedHeaders="+names+", Signature="+signature)
}

func (c *Client) Presign(method, key string) (string, error) {
	if method != http.MethodGet && method != http.MethodHead {
		return "", errors.New("unsupported picture read method")
	}

	object, err := c.objectURL(key)
	if err != nil {
		return "", err
	}

	return c.presign(method, *object, time.Now(), 5*time.Minute), nil
}

func (c *Client) presign(method string, object url.URL, now time.Time, ttl time.Duration) string {
	stamp := now.UTC().Format(signatureTime)
	scope := c.scope(stamp)
	query := url.Values{
		"X-Amz-Algorithm":     {"AWS4-HMAC-SHA256"},
		"X-Amz-Credential":    {c.cfg.AccessKeyID + "/" + scope},
		"X-Amz-Date":          {stamp},
		"X-Amz-Expires":       {strconv.FormatInt(int64(ttl/time.Second), 10)},
		"X-Amz-SignedHeaders": {"host"},
	}

	object.RawQuery = strings.ReplaceAll(query.Encode(), "+", "%20")
	headers := "host:" + object.Host + "\n"
	canonical := strings.Join([]string{method, object.EscapedPath(), object.RawQuery, headers, "host", "UNSIGNED-PAYLOAD"}, "\n")
	object.RawQuery += "&X-Amz-Signature=" + c.signature(canonical, stamp, scope)

	return object.String()
}

func (c *Client) scope(stamp string) string {
	return stamp[:8] + "/" + c.cfg.Region + "/s3/aws4_request"
}

func (c *Client) signature(canonical, stamp, scope string) string {
	toSign := "AWS4-HMAC-SHA256\n" + stamp + "\n" + scope + "\n" + digest([]byte(canonical))

	dateKey := mac([]byte("AWS4"+c.cfg.SecretAccessKey), stamp[:8])
	regionKey := mac(dateKey, c.cfg.Region)
	signingKey := mac(mac(regionKey, "s3"), "aws4_request")

	return hex.EncodeToString(mac(signingKey, toSign))
}

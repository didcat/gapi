package storage

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"
)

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
	stamp := now.UTC().Format("20060102T150405Z")
	day := stamp[:8]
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
	scope := day + "/" + c.cfg.Region + "/s3/aws4_request"
	toSign := "AWS4-HMAC-SHA256\n" + stamp + "\n" + scope + "\n" + digest([]byte(canonical))

	dateKey := mac([]byte("AWS4"+c.cfg.SecretAccessKey), day)
	regionKey := mac(dateKey, c.cfg.Region)
	signingKey := mac(mac(regionKey, "s3"), "aws4_request")
	signature := hex.EncodeToString(mac(signingKey, toSign))

	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+c.cfg.AccessKeyID+"/"+scope+", SignedHeaders="+names+", Signature="+signature)
}

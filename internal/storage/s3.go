package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"did.cat/gapi/internal/config"
)

const MaxPictureBytes = 2 << 20

var pictureKey = regexp.MustCompile(`^avatars/[1-9][0-9]{0,18}/[0-9a-f]{32}\.(png|jpg)$`)

type Client struct {
	cfg    config.Storage
	client *http.Client
}

func New(cfg config.Storage) *Client {
	if cfg.Endpoint == "" {
		return nil
	}

	return &Client{
		cfg: cfg,
		client: &http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func ValidPictureKey(key string) bool {
	return pictureKey.MatchString(key)
}

func NewKey(userID int64, contentType string) (string, error) {
	ext := extension(contentType)
	if userID < 1 || ext == "" {
		return "", errors.New("invalid profile picture key parameters")
	}

	var id [16]byte
	rand.Read(id[:])

	return "avatars/" + strconv.FormatInt(userID, 10) + "/" + hex.EncodeToString(id[:]) + ext, nil
}

func extension(contentType string) string {
	switch contentType {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	default:
		return ""
	}
}

func (c *Client) URL(key string) string {
	if c.cfg.PublicBaseURL == "" || !ValidPictureKey(key) {
		return ""
	}

	return c.cfg.PublicBaseURL + "/" + key
}

func (c *Client) Put(ctx context.Context, key, contentType string, body []byte) error {
	ext := extension(contentType)
	if ext == "" || !strings.HasSuffix(key, ext) || len(body) == 0 || len(body) > MaxPictureBytes {
		return errors.New("invalid profile picture")
	}

	return c.request(ctx, http.MethodPut, key, contentType, body)
}

func (c *Client) Delete(ctx context.Context, key string) error {
	return c.request(ctx, http.MethodDelete, key, "", nil)
}

func (c *Client) objectURL(key string) (*url.URL, error) {
	if !ValidPictureKey(key) {
		return nil, errors.New("invalid profile picture key")
	}

	object, err := url.Parse(c.cfg.Endpoint + "/" + c.cfg.Bucket + "/" + key)
	if err != nil {
		return nil, errors.New("invalid storage endpoint")
	}

	port := object.Port()
	if (object.Scheme == "https" && port == "443") || (object.Scheme == "http" && port == "80") {
		object.Host = strings.TrimSuffix(object.Host, ":"+port)
	}

	return object, nil
}

func (c *Client) request(ctx context.Context, method, key, contentType string, body []byte) error {
	object, err := c.objectURL(key)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, method, object.String(), bytes.NewReader(body))
	if err != nil {
		return errors.New("cannot create storage request")
	}

	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	c.sign(req, body, time.Now())
	res, err := c.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		return errors.New("storage transport failed")
	}
	defer res.Body.Close()

	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 8192))

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("storage request failed (status %d)", res.StatusCode)
	}

	return nil
}

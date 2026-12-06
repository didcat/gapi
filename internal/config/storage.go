package config

import (
	"errors"
	"os"
	"regexp"
	"strings"

	"did.cat/gapi/internal/redirect"
)

type Storage struct {
	Endpoint        string
	Bucket          string
	Region          string
	AccessKeyID     string
	SecretAccessKey string
	PublicBaseURL   string
}

var (
	bucketName = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	regionName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
)

func loadStorage(origin string) (Storage, error) {
	cfg := Storage{
		Endpoint:        os.Getenv("S3_ENDPOINT"),
		Bucket:          os.Getenv("S3_BUCKET"),
		Region:          os.Getenv("S3_REGION"),
		AccessKeyID:     os.Getenv("S3_ACCESS_KEY_ID"),
		SecretAccessKey: os.Getenv("S3_SECRET_ACCESS_KEY"),
		PublicBaseURL:   os.Getenv("S3_PUBLIC_BASE_URL"),
	}

	if cfg == (Storage{}) {
		return cfg, nil
	}

	if cfg.Endpoint == "" || cfg.Bucket == "" || cfg.Region == "" || cfg.AccessKeyID == "" || cfg.SecretAccessKey == "" {
		return Storage{}, errors.New("S3_ENDPOINT, S3_BUCKET, S3_REGION, S3_ACCESS_KEY_ID and S3_SECRET_ACCESS_KEY must be configured together")
	}

	if !bucketName.MatchString(cfg.Bucket) || strings.Contains(cfg.Bucket, "..") {
		return Storage{}, errors.New("S3_BUCKET must be a bucket name")
	}

	if !regionName.MatchString(cfg.Region) {
		return Storage{}, errors.New("S3_REGION must be a region name")
	}

	endpoint, err := redirect.Parse(cfg.Endpoint)
	if err != nil || endpoint.Path != "/" || endpoint.RawQuery != "" || endpoint.ForceQuery {
		return Storage{}, errors.New("S3_ENDPOINT must be an HTTPS origin or HTTP loopback origin")
	}
	cfg.Endpoint = endpoint.Scheme + "://" + endpoint.Host

	if cfg.PublicBaseURL == "" {
		if origin == "" {
			return Storage{}, errors.New("ORIGIN is required to serve private bucket pictures")
		}
	} else {
		base, err := redirect.Parse(cfg.PublicBaseURL)
		if err != nil || base.RawQuery != "" || base.ForceQuery {
			return Storage{}, errors.New("S3_PUBLIC_BASE_URL must be an HTTPS or HTTP loopback URL without a query")
		}

		cfg.PublicBaseURL = strings.TrimSuffix(base.String(), "/")
	}

	return cfg, nil
}

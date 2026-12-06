package registration

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/url"
	"time"

	"did.cat/gapi/internal/redirect"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrRedirect = errors.New("unapproved redirect")
	ErrToken    = errors.New("invalid or expired token")
)

type Store struct {
	pool        *pgxpool.Pool
	verifyTTL   time.Duration
	exchangeTTL time.Duration
	sessionTTL  time.Duration
}

func NewStore(pool *pgxpool.Pool, verificationTTL, exchangeTTL, sessionTTL time.Duration) *Store {
	return &Store{
		pool:        pool,
		verifyTTL:   verificationTTL,
		exchangeTTL: exchangeTTL,
		sessionTTL:  sessionTTL,
	}
}

const tokenBytes = 32

func newToken() string {
	var secret [tokenBytes]byte
	rand.Read(secret[:])

	return base64.RawURLEncoding.EncodeToString(secret[:])
}

func digest(token string) []byte {
	sum := sha256.Sum256([]byte(token))

	return sum[:]
}

func approved(ctx context.Context, tx pgx.Tx, raw string) (*url.URL, error) {
	target, err := redirect.Parse(raw)
	if err != nil {
		return nil, ErrRedirect
	}

	rows, err := tx.Query(ctx, "SELECT pattern FROM registration_redirects ORDER BY pattern FOR SHARE")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var pattern string
		if err := rows.Scan(&pattern); err != nil {
			return nil, err
		}

		if redirect.Match(pattern, target) {
			return target, nil
		}
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return nil, ErrRedirect
}

func (s *Store) Start(ctx context.Context, email, rawRedirect, locale string) (string, error) {
	token := newToken()
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		target, err := approved(ctx, tx, rawRedirect)
		if err != nil {
			return err
		}

		const insert = `
			INSERT INTO registration_requests (token_hash, email, redirect_url, locale, expires_at)
			VALUES ($1, $2, $3, $4, clock_timestamp() + $5::interval)`
		_, err = tx.Exec(ctx, insert, digest(token), email, target.String(), locale, s.verifyTTL)

		return err
	})
	if err != nil {
		return "", err
	}

	return token, nil
}

func (s *Store) Discard(ctx context.Context, token string) error {
	_, err := s.pool.Exec(ctx, "DELETE FROM registration_requests WHERE token_hash = $1", digest(token))

	return err
}

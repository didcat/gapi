package apikey

import (
	"context"
	"crypto/sha256"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const MetricsRead = "metrics:read"

var (
	ErrInvalid = errors.New("invalid API key")
	ErrScope   = errors.New("insufficient API key scope")
)

type Verifier func(ctx context.Context, key, scope string) error

func NewVerifier(pool *pgxpool.Pool) Verifier {
	return func(ctx context.Context, key, scope string) error {
		const query = `SELECT scopes @> ARRAY[$2::text] FROM api_keys WHERE key_hash = $1 AND revoked_at IS NULL`

		digest := sha256.Sum256([]byte(key))
		var allowed bool

		err := pool.QueryRow(ctx, query, digest[:], scope).Scan(&allowed)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalid
		}

		if err != nil {
			return err
		}

		if !allowed {
			return ErrScope
		}

		return nil
	}
}

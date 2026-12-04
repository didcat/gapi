package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

func Open(ctx context.Context, cfg *pgxpool.Config) (*pgxpool.Pool, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, errors.New("cannot initialise PostgreSQL pool")
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()

		if err := ctx.Err(); err != nil {
			return nil, err
		}

		return nil, errors.New("cannot connect to PostgreSQL")
	}

	return pool, nil
}

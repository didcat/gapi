package postgres

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrations embed.FS

func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	return migrate(ctx, pool, migrations)
}

func migrate(ctx context.Context, pool *pgxpool.Pool, files fs.FS) error {
	opts := pgx.TxOptions{IsoLevel: pgx.ReadCommitted}

	return pgx.BeginTxFunc(ctx, pool, opts, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('gapi:migrations', 0))"); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, "CREATE TABLE IF NOT EXISTS schema_migrations (version text PRIMARY KEY)"); err != nil {
			return err
		}

		entries, err := fs.ReadDir(files, "migrations")
		if err != nil {
			return err
		}

		for _, entry := range entries {
			version := entry.Name()
			tag, err := tx.Exec(ctx, "INSERT INTO schema_migrations (version) VALUES ($1) ON CONFLICT DO NOTHING", version)
			if err != nil {
				return err
			}

			if tag.RowsAffected() == 0 {
				continue
			}

			sql, err := fs.ReadFile(files, "migrations/"+version)
			if err != nil {
				return err
			}

			if _, err := tx.Exec(ctx, string(sql)); err != nil {
				return fmt.Errorf("apply migration %s: %w", version, err)
			}
		}

		return nil
	})
}

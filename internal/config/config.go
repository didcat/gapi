package config

import (
	"errors"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Config struct {
	Address  string
	Database *pgxpool.Config
	Auth     Auth
	Storage  Storage
}

func Load() (Config, error) {
	port, ok := os.LookupEnv("PORT")
	if !ok {
		port = "8080"
	}

	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 {
		return Config{}, errors.New("PORT must be an integer between 1 and 65535")
	}

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}

	if !strings.HasPrefix(dsn, "postgres://") && !strings.HasPrefix(dsn, "postgresql://") {
		return Config{}, errors.New("DATABASE_URL must be a PostgreSQL URL")
	}

	db, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return Config{}, errors.New("DATABASE_URL contains invalid connection settings")
	}

	if min(db.MinConns, db.MinIdleConns) < 0 || max(db.MinConns, db.MinIdleConns) > db.MaxConns {
		return Config{}, errors.New("DATABASE_URL contains invalid pool limits")
	}

	if db.HealthCheckPeriod <= 0 || min(db.MaxConnLifetime, db.MaxConnLifetimeJitter, db.MaxConnIdleTime, db.PingTimeout) < 0 {
		return Config{}, errors.New("DATABASE_URL contains invalid pool durations")
	}

	auth, err := loadAuth()
	if err != nil {
		return Config{}, err
	}

	storage, err := loadStorage(auth.Origin)
	if err != nil {
		return Config{}, err
	}

	return Config{
		Storage:  storage,
		Auth:     auth,
		Address:  net.JoinHostPort("", strconv.FormatUint(n, 10)),
		Database: db,
	}, nil
}

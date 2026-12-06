package registration

import (
	"context"
	"encoding/base64"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type User struct {
	ID                int64     `json:"id"`
	Email             string    `json:"email"`
	Username          string    `json:"username"`
	DisplayName       string    `json:"display_name"`
	Bio               string    `json:"bio"`
	VerifiedAt        time.Time `json:"verified_at"`
	ProfilePictureURL *string   `json:"profile_picture_url,omitempty"`
	ProfilePictureKey string    `json:"-"`
}

type Session struct {
	User      User      `json:"user"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (s *Store) Verify(ctx context.Context, token string) (string, error) {
	if len(token) != base64.RawURLEncoding.EncodedLen(tokenBytes) {
		return "", ErrToken
	}

	var location string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		hash := digest(token)
		const find = `
			SELECT email, redirect_url, locale FROM registration_requests
			WHERE token_hash = $1 AND expires_at > clock_timestamp() FOR UPDATE`
		var email, raw, locale string
		if err := tx.QueryRow(ctx, find, hash).Scan(&email, &raw, &locale); err != nil {
			return tokenError(err)
		}

		target, err := approved(ctx, tx, raw)
		if err != nil {
			return err
		}

		id, err := findOrCreateUser(ctx, tx, email, locale)
		if err != nil {
			return err
		}

		exchange := newToken()
		const addSession = `
			INSERT INTO sessions (user_id, exchange_hash, exchange_expires_at, expires_at)
			VALUES ($1, $2, clock_timestamp() + $3::interval, clock_timestamp() + $4::interval)`
		if _, err := tx.Exec(ctx, addSession, id, digest(exchange), s.exchangeTTL, s.sessionTTL); err != nil {
			return err
		}

		const consume = "DELETE FROM registration_requests WHERE token_hash = $1 AND expires_at > clock_timestamp()"
		tag, err := tx.Exec(ctx, consume, hash)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrToken
		}

		query := target.Query()
		query.Set("token", exchange)
		target.RawQuery = query.Encode()
		location = target.String()

		return nil
	})
	if err != nil {
		return "", err
	}

	return location, nil
}

func findOrCreateUser(ctx context.Context, tx pgx.Tx, email, locale string) (int64, error) {
	const maxAttempts = 8
	const find = "SELECT id FROM users WHERE email = $1"
	const create = `
		INSERT INTO users (email, username) VALUES ($1, generate_username($2))
		ON CONFLICT DO NOTHING RETURNING id`

	var id int64
	for range maxAttempts {
		err := tx.QueryRow(ctx, find, email).Scan(&id)
		if !errors.Is(err, pgx.ErrNoRows) {
			return id, err
		}

		err = tx.QueryRow(ctx, create, email, locale).Scan(&id)
		if !errors.Is(err, pgx.ErrNoRows) {
			return id, err
		}
	}

	return 0, errors.New("could not allocate a unique username")
}

func (s *Store) Exchange(ctx context.Context, token string) (Session, error) {
	if len(token) != base64.RawURLEncoding.EncodedLen(tokenBytes) {
		return Session{}, ErrToken
	}

	var session Session
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var id int64
		const find = "SELECT id FROM sessions WHERE exchange_hash = $1 FOR UPDATE"
		if err := tx.QueryRow(ctx, find, digest(token)).Scan(&id); err != nil {
			return tokenError(err)
		}

		session.Token = newToken()
		const swap = `
			UPDATE sessions AS s SET token_hash = $1, exchange_hash = NULL, exchange_expires_at = NULL
			FROM users AS u
			WHERE s.id = $2 AND u.id = s.user_id
				AND s.exchange_expires_at > clock_timestamp() AND s.expires_at > clock_timestamp()
			RETURNING s.expires_at, u.id, u.email, u.verified_at, u.profile_picture_url,
				u.username, coalesce(u.display_name, u.username), u.bio, coalesce(u.profile_picture_key, '')`
		row := tx.QueryRow(ctx, swap, digest(session.Token), id)
		user := &session.User
		err := row.Scan(&session.ExpiresAt, &user.ID, &user.Email, &user.VerifiedAt, &user.ProfilePictureURL,
			&user.Username, &user.DisplayName, &user.Bio, &user.ProfilePictureKey)

		return tokenError(err)
	})
	if err != nil {
		return Session{}, err
	}

	return session, nil
}

func (s *Store) SessionUser(ctx context.Context, token string) (User, error) {
	if len(token) != base64.RawURLEncoding.EncodedLen(tokenBytes) {
		return User{}, ErrToken
	}

	const find = `
		SELECT u.id, u.email, u.verified_at, u.profile_picture_url, u.username,
			coalesce(u.display_name, u.username), u.bio, coalesce(u.profile_picture_key, '')
		FROM sessions AS s JOIN users AS u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > clock_timestamp()`
	var user User
	err := s.pool.QueryRow(ctx, find, digest(token)).Scan(&user.ID, &user.Email, &user.VerifiedAt, &user.ProfilePictureURL,
		&user.Username, &user.DisplayName, &user.Bio, &user.ProfilePictureKey)
	if err != nil {
		return User{}, tokenError(err)
	}

	return user, nil
}

func (s *Store) Logout(ctx context.Context, token string) error {
	if len(token) != base64.RawURLEncoding.EncodedLen(tokenBytes) {
		return ErrToken
	}

	const remove = "DELETE FROM sessions WHERE token_hash = $1 AND expires_at > clock_timestamp()"
	tag, err := s.pool.Exec(ctx, remove, digest(token))
	if err != nil {
		return err
	}

	if tag.RowsAffected() == 0 {
		return ErrToken
	}

	return nil
}

func tokenError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrToken
	}

	return err
}

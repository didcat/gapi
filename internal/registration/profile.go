package registration

import (
	"context"
	"encoding/base64"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrUsernameTaken  = errors.New("username is already taken")
	ErrInvalidProfile = errors.New("invalid profile")
	ErrCommitUnknown  = errors.New("profile commit outcome is unknown")
)

type ProfilePatch struct {
	Username    *string
	DisplayName *string
	Bio         *string
	PictureURL  *string
	PictureKey  *string
}

func (s *Store) UpdateProfile(ctx context.Context, token string, patch ProfilePatch) (User, string, error) {
	if patch == (ProfilePatch{}) {
		user, err := s.SessionUser(ctx, token)

		return user, "", err
	}

	if len(token) != base64.RawURLEncoding.EncodedLen(tokenBytes) {
		return User{}, "", ErrToken
	}

	hasPicture := patch.PictureURL != nil && *patch.PictureURL != ""
	hasKey := patch.PictureKey != nil && *patch.PictureKey != ""
	if hasPicture != hasKey || (patch.PictureURL == nil && patch.PictureKey != nil) {
		return User{}, "", ErrInvalidProfile
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return User{}, "", err
	}
	defer tx.Rollback(ctx)

	const lock = `
		SELECT s.id, coalesce(u.profile_picture_key, '')
		FROM sessions AS s JOIN users AS u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > clock_timestamp()
		FOR UPDATE OF s, u`
	var id int64
	var oldKey string
	if err := tx.QueryRow(ctx, lock, digest(token)).Scan(&id, &oldKey); err != nil {
		return User{}, "", tokenError(err)
	}

	const update = `
		UPDATE users AS u SET
			username = coalesce($2, u.username),
			display_name = CASE WHEN $3::text IS NULL THEN u.display_name ELSE nullif($3, '') END,
			bio = coalesce($4, u.bio),
			profile_picture_url = CASE WHEN $5::text IS NULL THEN u.profile_picture_url ELSE nullif($5, '') END,
			profile_picture_key = CASE WHEN $5::text IS NULL THEN u.profile_picture_key ELSE nullif($6::text, '') END
		FROM sessions AS s
		WHERE s.id = $1 AND u.id = s.user_id AND s.expires_at > clock_timestamp()
		RETURNING u.id, u.email, u.username, coalesce(u.display_name, u.username), u.bio, u.verified_at,
			u.profile_picture_url, coalesce(u.profile_picture_key, '')`
	var user User
	row := tx.QueryRow(ctx, update, id, patch.Username, patch.DisplayName, patch.Bio, patch.PictureURL, patch.PictureKey)
	err = row.Scan(&user.ID, &user.Email, &user.Username, &user.DisplayName, &user.Bio, &user.VerifiedAt,
		&user.ProfilePictureURL, &user.ProfilePictureKey)
	if err != nil {
		return User{}, "", profileError(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return User{}, "", commitError(err)
	}

	if patch.PictureURL == nil || (hasKey && *patch.PictureKey == oldKey) {
		oldKey = ""
	}

	return user, oldKey, nil
}

func (s *Store) HasProfilePicture(ctx context.Context, userID int64, key string) (bool, error) {
	const query = "SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND profile_picture_key = $2)"

	var found bool
	err := s.pool.QueryRow(ctx, query, userID, key).Scan(&found)

	return found, err
}

func profileError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23505" && pgErr.ConstraintName == "users_username_ci_key":
			return ErrUsernameTaken
		case pgErr.Code == "23514":
			switch pgErr.ConstraintName {
			case "users_username_check", "users_display_name_check", "users_bio_check", "users_profile_picture_key_check":
				return ErrInvalidProfile
			}
		case pgErr.Code == "22021":
			return ErrInvalidProfile
		}
	}

	return tokenError(err)
}

func commitError(err error) error {
	if errors.Is(err, pgx.ErrTxCommitRollback) || pgconn.SafeToRetry(err) {
		return err
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.SeverityUnlocalized == "ERROR" && pgErr.Code != "40003" && pgErr.Code != "08007" {
		return profileError(err)
	}

	return errors.Join(ErrCommitUnknown, err)
}

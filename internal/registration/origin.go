package registration

import (
	"context"

	"did.cat/gapi/internal/redirect"
)

func (s *Store) AllowsOrigin(ctx context.Context, origin string) (bool, error) {
	rows, err := s.pool.Query(ctx, "SELECT pattern FROM registration_redirects")
	if err != nil {
		return false, err
	}
	defer rows.Close()

	for rows.Next() {
		var pattern string
		if err := rows.Scan(&pattern); err != nil {
			return false, err
		}

		if redirect.MatchOrigin(pattern, origin) {
			return true, nil
		}
	}

	return false, rows.Err()
}

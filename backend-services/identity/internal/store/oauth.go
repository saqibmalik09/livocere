package store

import "context"

// OAuth providers.
const (
	ProviderGoogle   int16 = 1
	ProviderApple    int16 = 2
	ProviderFacebook int16 = 3
)

// GetOAuthUser resolves a provider identity to a user id.
func (s *Store) GetOAuthUser(ctx context.Context, provider int16, providerUID string) (int64, error) {
	var userID int64
	err := s.pool.QueryRow(ctx,
		`SELECT user_id FROM oauth_identities WHERE provider = $1 AND provider_uid = $2`,
		provider, providerUID,
	).Scan(&userID)
	if noRows(err) {
		return 0, ErrNotFound
	}
	return userID, err
}

// LinkOAuth attaches a provider identity to an existing account.
func (s *Store) LinkOAuth(ctx context.Context, provider int16, providerUID string, userID int64, email string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO oauth_identities (provider, provider_uid, user_id, email)
		 VALUES ($1, $2, $3, nullif($4,''))
		 ON CONFLICT (provider, provider_uid) DO NOTHING`,
		provider, providerUID, userID, email,
	)
	return err
}

// HasOAuth reports whether the account has any social identity linked —
// used to explain "password login not activated" on login attempts.
func (s *Store) HasOAuth(ctx context.Context, userID int64) (bool, error) {
	var one int
	err := s.pool.QueryRow(ctx,
		`SELECT 1 FROM oauth_identities WHERE user_id = $1 LIMIT 1`, userID,
	).Scan(&one)
	if noRows(err) {
		return false, nil
	}
	return err == nil, err
}

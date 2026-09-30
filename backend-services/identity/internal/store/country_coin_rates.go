package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// CountryCoinRate is the server price of coins in one country: N USD cents
// buy M coins. The client never decides this; the console writes it.
type CountryCoinRate struct {
	CountryID int16     `json:"country_id"`
	ISO2      string    `json:"iso2"`
	Name      string    `json:"name"`
	USDCents  int64     `json:"usd_cents"`
	Coins     int64     `json:"coins"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ListCountryCoinRates is the full catalog — one row per country, bounded by
// the country table itself (~250), newest edits first after name order.
func (s *Store) ListCountryCoinRates(ctx context.Context) ([]CountryCoinRate, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT r.country_id, c.iso2, c.name, r.usd_cents, r.coins, r.updated_at
		 FROM country_coin_rates r
		 JOIN countries c ON c.id = r.country_id
		 ORDER BY c.name
		 LIMIT 300`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CountryCoinRate, 0, 64)
	for rows.Next() {
		var r CountryCoinRate
		if err := rows.Scan(&r.CountryID, &r.ISO2, &r.Name, &r.USDCents, &r.Coins, &r.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetCountryCoinRate loads one country's price.
func (s *Store) GetCountryCoinRate(ctx context.Context, countryID int16) (CountryCoinRate, error) {
	var r CountryCoinRate
	err := s.pool.QueryRow(ctx,
		`SELECT r.country_id, c.iso2, c.name, r.usd_cents, r.coins, r.updated_at
		 FROM country_coin_rates r
		 JOIN countries c ON c.id = r.country_id
		 WHERE r.country_id = $1`, countryID,
	).Scan(&r.CountryID, &r.ISO2, &r.Name, &r.USDCents, &r.Coins, &r.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return CountryCoinRate{}, ErrNotFound
	}
	return r, err
}

// UpsertCountryCoinRate creates or replaces a country's dollar → coins price.
func (s *Store) UpsertCountryCoinRate(ctx context.Context, countryID int16, usdCents, coins int64) (CountryCoinRate, error) {
	if usdCents < 1 || usdCents > 1_000_000_000 || coins < 1 || coins > 1_000_000_000_000 {
		return CountryCoinRate{}, ErrBadCoinRate
	}
	tag, err := s.pool.Exec(ctx,
		`INSERT INTO country_coin_rates (country_id, usd_cents, coins)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (country_id) DO UPDATE
		 SET usd_cents = EXCLUDED.usd_cents, coins = EXCLUDED.coins, updated_at = now()`,
		countryID, usdCents, coins)
	if err != nil {
		if ForeignKey(err) {
			return CountryCoinRate{}, ErrNotFound
		}
		return CountryCoinRate{}, err
	}
	if tag.RowsAffected() == 0 {
		return CountryCoinRate{}, ErrNotFound
	}
	return s.GetCountryCoinRate(ctx, countryID)
}

// DeleteCountryCoinRate drops a country's price.
func (s *Store) DeleteCountryCoinRate(ctx context.Context, countryID int16) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM country_coin_rates WHERE country_id = $1`, countryID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ErrBadCoinRate is an out-of-range dollar or coin amount.
var ErrBadCoinRate = errors.New("bad coin rate")

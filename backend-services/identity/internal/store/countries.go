package store

import "context"

// Country is one ISO 3166-1 row. ID is the ISO numeric code.
type Country struct {
	ID        int16  `json:"id"`
	ISO2      string `json:"iso2"`       // "PK"
	ISO3      string `json:"iso3"`       // "PAK"
	Name      string `json:"name"`       // "Pakistan"
	PhoneCode int16  `json:"phone_code"` // 92
	Allowed   bool   `json:"allowed"`
}

// LoadCountries reads the whole table (~240 rows) for the in-process cache.
// This runs at boot and on refresh, never on a request.
func (s *Store) LoadCountries(ctx context.Context) ([]Country, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, iso2, iso3, name, phone_code, allowed
		 FROM countries ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Country, 0, 256)
	for rows.Next() {
		var c Country
		if err := rows.Scan(&c.ID, &c.ISO2, &c.ISO3, &c.Name, &c.PhoneCode, &c.Allowed); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SetCountryAllowed flips the geo gate for a country (dashboard action).
func (s *Store) SetCountryAllowed(ctx context.Context, id int16, allowed bool) error {
	_, err := s.pool.Exec(ctx, `UPDATE countries SET allowed = $2 WHERE id = $1`, id, allowed)
	return err
}

package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// AppVersion is one released app build and its gate. Turning [Enabled] off
// blocks every device reporting this exact [Version] string, showing [Message]
// and a WhatsApp button for [WhatsApp]. [IsDefault] marks the current build for
// the dashboard; at most one row carries it.
type AppVersion struct {
	ID        int64     `json:"id,string"`
	Version   string    `json:"version"`
	Enabled   bool      `json:"enabled"`
	IsDefault bool      `json:"is_default"`
	Message   string    `json:"message"`
	WhatsApp  string    `json:"whatsapp"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

const appVersionCols = `id, version, enabled, is_default, message, whatsapp, created_at, updated_at`

func scanAppVersion(row pgx.Row) (AppVersion, error) {
	var v AppVersion
	err := row.Scan(&v.ID, &v.Version, &v.Enabled, &v.IsDefault, &v.Message, &v.WhatsApp, &v.CreatedAt, &v.UpdatedAt)
	return v, err
}

// ListAppVersions returns every version, default first, then newest edited.
func (s *Store) ListAppVersions(ctx context.Context) ([]AppVersion, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+appVersionCols+` FROM app_versions
		 ORDER BY is_default DESC, created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AppVersion, 0, 16)
	for rows.Next() {
		v, err := scanAppVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// CreateAppVersion inserts a version. A duplicate version string is reported as
// ErrConflict so the handler can answer 409 rather than a generic 500.
func (s *Store) CreateAppVersion(ctx context.Context, id int64, version, message, whatsapp string, enabled, isDefault bool) (AppVersion, error) {
	version = strings.TrimSpace(version)
	if version == "" {
		return AppVersion{}, errors.New("version required")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AppVersion{}, err
	}
	defer tx.Rollback(ctx)

	if isDefault {
		if _, err := tx.Exec(ctx,
			`UPDATE app_versions SET is_default = FALSE, updated_at = now() WHERE is_default`); err != nil {
			return AppVersion{}, err
		}
	}
	v, err := scanAppVersion(tx.QueryRow(ctx,
		`INSERT INTO app_versions (id, version, enabled, is_default, message, whatsapp)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 RETURNING `+appVersionCols,
		id, version, enabled, isDefault, strings.TrimSpace(message), strings.TrimSpace(whatsapp)))
	if err != nil {
		if _, dup := UniqueViolation(err); dup {
			return AppVersion{}, ErrConflict
		}
		return AppVersion{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AppVersion{}, err
	}
	return v, nil
}

// UpdateAppVersion replaces one version's fields. Setting it default clears any
// other default in the same transaction.
func (s *Store) UpdateAppVersion(ctx context.Context, id int64, version, message, whatsapp string, enabled, isDefault bool) (AppVersion, error) {
	version = strings.TrimSpace(version)
	if version == "" {
		return AppVersion{}, errors.New("version required")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AppVersion{}, err
	}
	defer tx.Rollback(ctx)

	if isDefault {
		if _, err := tx.Exec(ctx,
			`UPDATE app_versions SET is_default = FALSE, updated_at = now() WHERE is_default AND id <> $1`, id); err != nil {
			return AppVersion{}, err
		}
	}
	v, err := scanAppVersion(tx.QueryRow(ctx,
		`UPDATE app_versions
		 SET version = $2, enabled = $3, is_default = $4, message = $5, whatsapp = $6, updated_at = now()
		 WHERE id = $1
		 RETURNING `+appVersionCols,
		id, version, enabled, isDefault, strings.TrimSpace(message), strings.TrimSpace(whatsapp)))
	if errors.Is(err, pgx.ErrNoRows) {
		return AppVersion{}, ErrNotFound
	}
	if err != nil {
		if _, dup := UniqueViolation(err); dup {
			return AppVersion{}, ErrConflict
		}
		return AppVersion{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AppVersion{}, err
	}
	return v, nil
}

// DeleteAppVersion removes a version. A missing row is ErrNotFound.
func (s *Store) DeleteAppVersion(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM app_versions WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// AppVersionGate answers whether a reported version is blocked. A version with
// no row is allowed (never shipped through here); a row found with enabled =
// false is blocked and carries its own message and WhatsApp contact.
func (s *Store) AppVersionGate(ctx context.Context, version string) (found, blocked bool, message, whatsapp string, err error) {
	version = strings.TrimSpace(version)
	if version == "" {
		return false, false, "", "", nil
	}
	var enabled bool
	err = s.pool.QueryRow(ctx,
		`SELECT enabled, message, whatsapp FROM app_versions WHERE version = $1`, version,
	).Scan(&enabled, &message, &whatsapp)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, "", "", nil
	}
	if err != nil {
		return false, false, "", "", err
	}
	return true, !enabled, message, whatsapp, nil
}

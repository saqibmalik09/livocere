package store

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ContactSync is one account's find-friends state. It never contains a
// contact — only whether the user opted in, how many raw numbers are stored,
// how many matched, and the gallery permission they reported.
type ContactSync struct {
	UserID         int64      `json:"user_id,string"`
	Enabled        bool       `json:"enabled"`
	GalleryAllowed bool       `json:"gallery_allowed"`
	ContactsCount  int        `json:"contacts_count"`
	MatchedCount   int        `json:"matched_count"`
	EnabledAt      *time.Time `json:"enabled_at,omitempty"`
	LastSyncedAt   *time.Time `json:"last_synced_at,omitempty"`
}

// GetContactSync returns the row, or a zeroed value (all false/0) when the
// user has never touched find-friends.
func (s *Store) GetContactSync(ctx context.Context, userID int64) (ContactSync, error) {
	var c ContactSync
	c.UserID = userID

	err := s.pool.QueryRow(ctx,
		`SELECT enabled, gallery_allowed, contacts_count, matched_count, enabled_at, last_synced_at
		   FROM contact_sync WHERE user_id = $1`, userID,
	).Scan(
		&c.Enabled,
		&c.GalleryAllowed,
		&c.ContactsCount,
		&c.MatchedCount,
		&c.EnabledAt,
		&c.LastSyncedAt,
	)

	if err != nil {
		if noRows(err) {
			return c, nil
		}
		return ContactSync{}, err
	}

	return c, nil
}

// SetContactSyncEnabled flips find-friends consent. Enabling stamps enabled_at
// the first time; the caller purges raw contact numbers on disable.
func (s *Store) SetContactSyncEnabled(ctx context.Context, userID int64, enabled bool) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO contact_sync (user_id, enabled, enabled_at, updated_at)
		 VALUES ($1, $2, CASE WHEN $2 THEN now() END, now())
		 ON CONFLICT (user_id) DO UPDATE SET
		     enabled = EXCLUDED.enabled,
		     enabled_at = CASE
		         WHEN EXCLUDED.enabled AND contact_sync.enabled_at IS NULL THEN now()
		         ELSE contact_sync.enabled_at END,
		     updated_at = now()`,
		userID, enabled,
	)

	return err
}

// SetGalleryAllowed records the OS gallery permission the device reported.
func (s *Store) SetGalleryAllowed(ctx context.Context, userID int64, allowed bool) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO contact_sync (user_id, gallery_allowed, updated_at)
		 VALUES ($1, $2, now())
		 ON CONFLICT (user_id) DO UPDATE SET
		     gallery_allowed = EXCLUDED.gallery_allowed, updated_at = now()`,
		userID, allowed,
	)

	return err
}

// AddContactNumbers stores new raw address-book numbers, ignoring ones already
// held (the delta "sync new only"). Numbers are stored exactly as received.
// No normalization, E.164 conversion, hashing, or trimming is performed.
//
// Returns how many rows were actually inserted.
func (s *Store) AddContactNumbers(ctx context.Context, userID int64, numbers []string) (int, error) {
	if len(numbers) == 0 {
		return 0, nil
	}

	rows := make([][]any, 0, len(numbers))

	for _, phone := range numbers {
		if phone == "" {
			continue
		}

		rows = append(rows, []any{userID, phone})
	}

	if len(rows) == 0 {
		return 0, nil
	}

	// CopyFrom cannot skip conflicts, so stage into a temp table and insert
	// the difference in one statement — no per-row round trips.
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}

	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx,
		`CREATE TEMP TABLE _incoming (
			phone TEXT NOT NULL
		) ON COMMIT DROP`,
	); err != nil {
		return 0, err
	}

	src := make([][]any, len(rows))

	for i, r := range rows {
		src[i] = []any{r[1]}
	}

	if _, err := tx.CopyFrom(
		ctx,
		pgx.Identifier{"_incoming"},
		[]string{"phone"},
		pgx.CopyFromRows(src),
	); err != nil {
		return 0, err
	}

	tag, err := tx.Exec(ctx,
		`INSERT INTO contact_numbers (user_id, phone)
		 SELECT $1, phone
		 FROM _incoming
		 ON CONFLICT (user_id, phone) DO NOTHING`,
		userID,
	)

	if err != nil {
		return 0, err
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}

	return int(tag.RowsAffected()), nil
}

// RefreshContactCounts recomputes the stored/matched totals and stamps the
// sync time, so the dashboard reads a number instead of counting on open.
func (s *Store) RefreshContactCounts(ctx context.Context, userID int64) (contacts, matched int, err error) {
	err = s.pool.QueryRow(ctx,
		`WITH c AS (
			SELECT count(*) n
			FROM contact_numbers
			WHERE user_id = $1
		),
		m AS (
			SELECT count(*) n
			FROM contact_numbers cn
			JOIN user_phone_number upn
			  ON upn.phone = cn.phone
			WHERE cn.user_id = $1
			  AND upn.user_id <> $1
		)
		SELECT c.n, m.n
		FROM c, m`,
		userID,
	).Scan(&contacts, &matched)

	if err != nil {
		return 0, 0, err
	}

	_, err = s.pool.Exec(ctx,
		`INSERT INTO contact_sync (
			user_id,
			contacts_count,
			matched_count,
			last_synced_at,
			updated_at
		)
		VALUES ($1, $2, $3, now(), now())
		ON CONFLICT (user_id) DO UPDATE SET
			contacts_count = EXCLUDED.contacts_count,
			matched_count = EXCLUDED.matched_count,
			last_synced_at = now(),
			updated_at = now()`,
		userID,
		contacts,
		matched,
	)

	return contacts, matched, err
}

// PurgeContactNumbers drops everything a user uploaded (find-friends off, or
// account deletion cascades handle the rest).
func (s *Store) PurgeContactNumbers(ctx context.Context, userID int64) error {
	_, err := s.pool.Exec(
		ctx,
		`DELETE FROM contact_numbers WHERE user_id = $1`,
		userID,
	)

	return err
}

// ContactMatchIDs returns registered users whose own raw number is in the
// caller's contacts — "people you may know who are on the app".
// Matching is an exact raw string comparison. Newest accounts first.
func (s *Store) ContactMatchIDs(ctx context.Context, userID int64, limit int) ([]int64, error) {
	if limit <= 0 || limit > 200 {
		limit = 60
	}

	rows, err := s.pool.Query(ctx,
		`SELECT upn.user_id
		   FROM contact_numbers cn
		   JOIN user_phone_number upn
		     ON upn.phone = cn.phone
		  WHERE cn.user_id = $1
		    AND upn.user_id <> $1
		  ORDER BY upn.user_id DESC
		  LIMIT $2`,
		userID,
		limit,
	)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	out := make([]int64, 0, limit)

	for rows.Next() {
		var id int64

		if err := rows.Scan(&id); err != nil {
			return nil, err
		}

		out = append(out, id)
	}

	return out, rows.Err()
}

// UpsertUserPhoneNumber records (or updates) a registered user's own raw
// phone number so other people's uploaded contacts can match it.
func (s *Store) UpsertUserPhoneNumber(ctx context.Context, userID int64, phone string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO user_phone_number (user_id, phone, updated_at)
		 VALUES ($1, $2, now())
		 ON CONFLICT (user_id) DO UPDATE SET
		     phone = EXCLUDED.phone,
		     updated_at = now()`,
		userID,
		phone,
	)

	return err
}

// PhoneBackfillRow is one account that has a phone but no own-number record yet.
type PhoneBackfillRow struct {
	ID    int64
	Phone string
}

// PhonesMissingNumber returns a keyset batch of accounts that have a phone but
// still need an own-number record. Bounded and ordered by id so a background
// backfill can walk the table without OFFSET or a full load.
func (s *Store) PhonesMissingNumber(ctx context.Context, afterID int64, limit int) ([]PhoneBackfillRow, error) {
	if limit <= 0 || limit > 1000 {
		limit = 500
	}

	rows, err := s.pool.Query(ctx,
		`SELECT u.id, u.phone
		   FROM users u
		   LEFT JOIN user_phone_number upn
		     ON upn.user_id = u.id
		  WHERE u.phone IS NOT NULL
		    AND u.phone <> ''
		    AND upn.user_id IS NULL
		    AND u.id > $1
		  ORDER BY u.id
		  LIMIT $2`,
		afterID,
		limit,
	)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	out := make([]PhoneBackfillRow, 0, limit)

	for rows.Next() {
		var r PhoneBackfillRow

		if err := rows.Scan(&r.ID, &r.Phone); err != nil {
			return nil, err
		}

		out = append(out, r)
	}

	return out, rows.Err()
}

// UserPhone returns the account's stored phone, or "".
func (s *Store) UserPhone(ctx context.Context, userID int64) (string, error) {
	var phone string

	err := s.pool.QueryRow(
		ctx,
		`SELECT coalesce(phone, '') FROM users WHERE id = $1`,
		userID,
	).Scan(&phone)

	if err != nil {
		if noRows(err) {
			return "", nil
		}

		return "", err
	}

	return phone, nil
}

// ContactSyncRow is one line of the admin find-friends directory: identity
// plus status and counts. Never a contact.
type ContactSyncRow struct {
	ID             int64      `json:"id,string"`
	Username       string     `json:"username"`
	FullName       string     `json:"full_name"`
	AvatarURL      string     `json:"avatar_url"`
	Enabled        bool       `json:"enabled"`
	GalleryAllowed bool       `json:"gallery_allowed"`
	ContactsCount  int        `json:"contacts_count"`
	MatchedCount   int        `json:"matched_count"`
	LastSyncedAt   *time.Time `json:"last_synced_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

// ListContactSyncUsers is the admin directory: accounts that have reported any
// find-friends or gallery state, newest first, keyset-paginated on (id). An
// optional username prefix narrows it via the unique index (never LIKE).
func (s *Store) ListContactSyncUsers(ctx context.Context, q string, afterID int64, limit int) ([]ContactSyncRow, error) {
	if limit <= 0 || limit > 100 {
		limit = 40
	}

	lower := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(q, "@")))

	const cols = `u.id, u.username, coalesce(p.full_name,''), coalesce(p.avatar_url,''),
		cs.enabled, cs.gallery_allowed, cs.contacts_count, cs.matched_count, cs.last_synced_at, u.created_at`

	const from = ` FROM contact_sync cs
		JOIN users u ON u.id = cs.user_id
		LEFT JOIN profiles p ON p.user_id = u.id `

	var rows pgx.Rows
	var err error

	switch {
	case lower != "" && afterID == 0:
		rows, err = s.pool.Query(ctx,
			`SELECT `+cols+from+`
			 WHERE u.username >= $1 AND u.username < $2
			 ORDER BY u.id DESC LIMIT $3`,
			lower,
			lower+"~",
			limit,
		)

	case lower != "":
		rows, err = s.pool.Query(ctx,
			`SELECT `+cols+from+`
			 WHERE u.username >= $1 AND u.username < $2 AND u.id < $3
			 ORDER BY u.id DESC LIMIT $4`,
			lower,
			lower+"~",
			afterID,
			limit,
		)

	case afterID == 0:
		rows, err = s.pool.Query(ctx,
			`SELECT `+cols+from+`
			 ORDER BY u.id DESC LIMIT $1`,
			limit,
		)

	default:
		rows, err = s.pool.Query(ctx,
			`SELECT `+cols+from+`
			 WHERE u.id < $1
			 ORDER BY u.id DESC LIMIT $2`,
			afterID,
			limit,
		)
	}

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	out := make([]ContactSyncRow, 0, limit)

	for rows.Next() {
		var r ContactSyncRow

		if err := rows.Scan(
			&r.ID,
			&r.Username,
			&r.FullName,
			&r.AvatarURL,
			&r.Enabled,
			&r.GalleryAllowed,
			&r.ContactsCount,
			&r.MatchedCount,
			&r.LastSyncedAt,
			&r.CreatedAt,
		); err != nil {
			return nil, err
		}

		out = append(out, r)
	}

	return out, rows.Err()
}
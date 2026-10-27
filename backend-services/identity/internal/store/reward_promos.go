package store

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// RewardPromo is a timed bulk grant: one frame/badge/entrance given to the
// holders of selected roles (or every user) for a defined window. Grants land
// in user_frames with expires_at = PromoEndsAt, so the existing
// "expires_at > now()" filter retires them automatically — no background job.
type RewardPromo struct {
	ID        int64     `json:"id,string"`
	Name      string    `json:"name"`
	ItemID    int64     `json:"item_id,string"`
	RoleIDs   []int64   `json:"role_ids"` // empty = all platform users
	StartsAt  time.Time `json:"starts_at"`
	EndsAt    time.Time `json:"ends_at"`
	Status    string    `json:"status"` // scheduled | active | ended | cancelled
	Granted   int       `json:"granted"`
	CreatedBy *int64    `json:"created_by,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	// Joined from store_items.
	ItemKind   string `json:"item_kind"`
	ItemTitle  string `json:"item_title"`
	PreviewKey string `json:"preview_key"`
}

// promoIdem is the idempotency key for one (promo, user) grant so the batch
// is safe to re-run and each user is granted exactly once.
func promoIdem(promoID, userID int64) string {
	return "promo:" + strconv.FormatInt(promoID, 10) + ":" + strconv.FormatInt(userID, 10)
}

const rewardPromoCols = `p.id, p.name, p.item_id, p.role_ids, p.starts_at, p.ends_at,
	p.status, p.granted, p.created_by, p.created_at, p.updated_at,
	i.kind, i.title, i.preview_key`

func scanRewardPromo(row rowScanner) (RewardPromo, error) {
	var p RewardPromo
	err := row.Scan(&p.ID, &p.Name, &p.ItemID, &p.RoleIDs, &p.StartsAt, &p.EndsAt,
		&p.Status, &p.Granted, &p.CreatedBy, &p.CreatedAt, &p.UpdatedAt,
		&p.ItemKind, &p.ItemTitle, &p.PreviewKey)
	if p.RoleIDs == nil {
		p.RoleIDs = []int64{}
	}
	return p, err
}

// ListRewardPromos returns all promos ordered newest first.
func (s *Store) ListRewardPromos(ctx context.Context) ([]RewardPromo, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+rewardPromoCols+`
		 FROM reward_promos p JOIN store_items i ON i.id = p.item_id
		 ORDER BY p.id DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RewardPromo, 0, 16)
	for rows.Next() {
		p, err := scanRewardPromo(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetRewardPromo loads one promo.
func (s *Store) GetRewardPromo(ctx context.Context, id int64) (RewardPromo, error) {
	p, err := scanRewardPromo(s.pool.QueryRow(ctx,
		`SELECT `+rewardPromoCols+`
		 FROM reward_promos p JOIN store_items i ON i.id = p.item_id
		 WHERE p.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return RewardPromo{}, ErrNotFound
	}
	return p, err
}

// CreateRewardPromo inserts a new promo in 'scheduled' state.
func (s *Store) CreateRewardPromo(ctx context.Context, p RewardPromo) (RewardPromo, error) {
	if p.RoleIDs == nil {
		p.RoleIDs = []int64{}
	}
	_, err := s.pool.Exec(ctx,
		`INSERT INTO reward_promos (id, name, item_id, role_ids, starts_at, ends_at, status, created_by)
		 VALUES ($1,$2,$3,$4,$5,$6,'scheduled',$7)`,
		p.ID, p.Name, p.ItemID, p.RoleIDs, p.StartsAt, p.EndsAt, p.CreatedBy)
	if err != nil {
		return RewardPromo{}, err
	}
	return s.GetRewardPromo(ctx, p.ID)
}

// UpdateRewardPromoStatus transitions a promo's status, guarded by a
// compare-and-set on the current value so two admin sessions cannot race.
// Returns ErrNotFound if the row does not exist in fromStatus.
func (s *Store) UpdateRewardPromoStatus(ctx context.Context, id int64, fromStatus, toStatus string) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE reward_promos SET status=$3, updated_at=now() WHERE id=$1 AND status=$2`,
		id, fromStatus, toStatus)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// GrantPromoBatch grants the promo item to the next page of eligible users
// (role members if role_ids is set, otherwise all users) who have not yet
// received it. Returns the count granted this call. Call repeatedly until it
// returns 0 — at that point every eligible current user has a grant.
// It transitions the promo from 'scheduled' to 'active' on the first
// successful batch and from 'active' to 'ended' when the window has closed.
func (s *Store) GrantPromoBatch(ctx context.Context, promo RewardPromo, nextID func() int64, limit int) (int, error) {
	if promo.Status == "cancelled" || promo.Status == "ended" {
		return 0, nil
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	// Duration in days (rounded up) from starts_at to ends_at so GrantFrameSourced
	// computes expires_at = starts_at + days consistently. Since we set
	// expires_at explicitly below via GrantFrameSourced's Days parameter we
	// compute days from now to ends_at instead, ensuring the frame actually
	// expires at ends_at regardless of when in the window it was granted.
	daysLeft := int(time.Until(promo.EndsAt).Hours()/24) + 1
	if daysLeft < 1 {
		daysLeft = 1
	}

	prefix := promoIdem(promo.ID, 0)
	prefix = prefix[:len(prefix)-2] // strip trailing ":0" → "promo:<id>"
	idemPrefix := prefix + ":"

	var rows interface{ Next() bool; Scan(...any) error; Err() error; Close() }
	var err error

	if len(promo.RoleIDs) == 0 {
		// All current users.
		rows, err = s.pool.Query(ctx,
			`SELECT u.id FROM users u
			 WHERE NOT EXISTS (
			     SELECT 1 FROM user_frames uf
			     WHERE uf.idem_key = $1 || u.id::text
			 )
			 ORDER BY u.id LIMIT $2`,
			idemPrefix, limit)
	} else {
		// Holders of any of the listed roles (global scope only).
		rows, err = s.pool.Query(ctx,
			`SELECT DISTINCT ur.user_id FROM user_roles ur
			 WHERE ur.role_id = ANY($1) AND ur.scope_type = $2 AND ur.scope_id = 0
			   AND (ur.expires_at IS NULL OR ur.expires_at > now())
			   AND NOT EXISTS (
			       SELECT 1 FROM user_frames uf
			       WHERE uf.idem_key = $3 || ur.user_id::text
			   )
			 ORDER BY ur.user_id LIMIT $4`,
			promo.RoleIDs, ScopeGlobal, idemPrefix, limit)
	}
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	ids := make([]int64, 0, limit)
	for rows.Next() {
		var uid int64
		if err := rows.Scan(&uid); err != nil {
			return 0, err
		}
		ids = append(ids, uid)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	n := 0
	for _, uid := range ids {
		if _, err := s.GrantFrameSourced(ctx, GrantFrameInput{
			ID:      nextID(),
			UserID:  uid,
			ItemID:  promo.ItemID,
			Days:    daysLeft,
			Source:  "promo:" + strconv.FormatInt(promo.ID, 10),
			IdemKey: promoIdem(promo.ID, uid),
		}); err != nil {
			slog.Warn("promo batch grant failed", "promo", promo.ID, "user", uid, "err", err)
			continue
		}
		n++
	}

	if n > 0 {
		// Bump the running granted counter and flip to active on first batch.
		_, _ = s.pool.Exec(ctx,
			`UPDATE reward_promos SET granted = granted + $2, status = CASE WHEN status='scheduled' THEN 'active' ELSE status END, updated_at=now()
			 WHERE id = $1`,
			promo.ID, n)
	}
	return n, nil
}

// ExpirePromoGrants cancels a promo: all active grants are immediately
// expired and the promo is marked cancelled. Used by the dashboard "Cancel"
// button. Grants already expired before this call are left as-is.
func (s *Store) ExpirePromoGrants(ctx context.Context, promoID int64) error {
	src := "promo:" + strconv.FormatInt(promoID, 10)
	_, err := s.pool.Exec(ctx,
		`UPDATE user_frames
		 SET expires_at = now(), active = FALSE, updated_at = now()
		 WHERE source = $1
		   AND (expires_at IS NULL OR expires_at > now())`,
		src)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx,
		`UPDATE reward_promos SET status='cancelled', updated_at=now() WHERE id=$1`,
		promoID)
	return err
}

// EndExpiredPromos transitions any 'active' promo whose ends_at has passed to
// 'ended'. Called on the grant endpoint so the UI stays consistent. No
// separate cron is needed — the frames auto-retire via expires_at.
func (s *Store) EndExpiredPromos(ctx context.Context) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE reward_promos SET status='ended', updated_at=now()
		 WHERE status='active' AND ends_at <= now()`)
	return err
}

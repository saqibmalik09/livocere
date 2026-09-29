package store

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// RewardRule is one optional My Bag grant: new signup, or anyone given a role.
type RewardRule struct {
	ID         int64     `json:"id,string"`
	Trigger    string    `json:"trigger"`
	RoleID     *int16    `json:"role_id,omitempty"`
	ItemID     int64     `json:"item_id,string"`
	Days       int       `json:"days"`
	Enabled    bool      `json:"enabled"`
	CreatedAt  time.Time `json:"created_at"`
	ItemKind   string    `json:"item_kind"`
	ItemTitle  string    `json:"item_title"`
	PreviewKey string    `json:"preview_key"`
	RoleName   string    `json:"role_name,omitempty"`
}

// RewardPerson is one eligible or already-granted account for a rule.
type RewardPerson struct {
	UserID    int64      `json:"user_id,string"`
	Username  string     `json:"username"`
	FullName  string     `json:"full_name"`
	Assigned  bool       `json:"assigned"`
	Expired   bool       `json:"expired"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	GrantedAt *time.Time `json:"granted_at,omitempty"`
}

func rewardIdem(ruleID, userID int64) string {
	return "reward:" + strconv.FormatInt(ruleID, 10) + ":" + strconv.FormatInt(userID, 10)
}

func scanRewardRule(row rowScanner) (RewardRule, error) {
	var r RewardRule
	var roleID *int16
	err := row.Scan(&r.ID, &r.Trigger, &roleID, &r.ItemID, &r.Days, &r.Enabled, &r.CreatedAt,
		&r.ItemKind, &r.ItemTitle, &r.PreviewKey, &r.RoleName)
	r.RoleID = roleID
	return r, err
}

const rewardRuleCols = `r.id, r.trigger, r.role_id, r.item_id, r.days, r.enabled, r.created_at,
	i.kind, i.title, i.preview_key, coalesce(ro.name,'')`

// ListRewardRules returns every pack, newest last so the form stays stable.
func (s *Store) ListRewardRules(ctx context.Context) ([]RewardRule, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+rewardRuleCols+`
		 FROM reward_rules r
		 JOIN store_items i ON i.id = r.item_id
		 LEFT JOIN roles ro ON ro.id = r.role_id
		 ORDER BY r.trigger, r.role_id NULLS FIRST, r.id
		 LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RewardRule, 0, 16)
	for rows.Next() {
		r, err := scanRewardRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetRewardRule loads one pack.
func (s *Store) GetRewardRule(ctx context.Context, id int64) (RewardRule, error) {
	r, err := scanRewardRule(s.pool.QueryRow(ctx,
		`SELECT `+rewardRuleCols+`
		 FROM reward_rules r
		 JOIN store_items i ON i.id = r.item_id
		 LEFT JOIN roles ro ON ro.id = r.role_id
		 WHERE r.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return RewardRule{}, ErrNotFound
	}
	return r, err
}

// UpsertRewardRule adds or refreshes days for the same trigger+item(+role).
func (s *Store) UpsertRewardRule(ctx context.Context, r RewardRule) (RewardRule, error) {
	r.Trigger = strings.ToLower(strings.TrimSpace(r.Trigger))
	if r.Trigger != "signup" && r.Trigger != "role" {
		return RewardRule{}, errors.New("invalid trigger")
	}
	if r.Days < 0 {
		r.Days = 0
	}
	if r.Days > 3650 {
		r.Days = 3650
	}
	if r.Trigger == "signup" {
		r.RoleID = nil
	} else if r.RoleID == nil || *r.RoleID < 1 {
		return RewardRule{}, errors.New("role required")
	}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO reward_rules (id, trigger, role_id, item_id, days, enabled)
		 VALUES ($1, $2, $3, $4, $5, TRUE)
		 RETURNING id`,
		r.ID, r.Trigger, r.RoleID, r.ItemID, r.Days,
	).Scan(&r.ID)
	if err != nil {
		if _, ok := UniqueViolation(err); !ok {
			return RewardRule{}, err
		}
		err = s.pool.QueryRow(ctx,
			`UPDATE reward_rules SET days = $1, enabled = TRUE
			 WHERE trigger = $2 AND item_id = $3
			   AND role_id IS NOT DISTINCT FROM $4
			 RETURNING id`,
			r.Days, r.Trigger, r.ItemID, r.RoleID,
		).Scan(&r.ID)
		if err != nil {
			return RewardRule{}, err
		}
	}
	return s.GetRewardRule(ctx, r.ID)
}

// DeleteRewardRule drops a pack. Existing grants keep their expiry.
func (s *Store) DeleteRewardRule(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM reward_rules WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ApplyRewardRules grants every enabled pack for this trigger. Failures on
// one item never block signup or role assign.
func (s *Store) ApplyRewardRules(ctx context.Context, userID int64, trigger string, roleID int16, nextID func() int64) {
	if userID < 1 || nextID == nil {
		return
	}
	trigger = strings.ToLower(strings.TrimSpace(trigger))
	q := `SELECT id, item_id, days FROM reward_rules
	      WHERE enabled AND trigger = $1`
	args := []any{trigger}
	if trigger == "role" {
		if roleID < 1 {
			return
		}
		q += ` AND role_id = $2`
		args = append(args, roleID)
	} else {
		q += ` AND role_id IS NULL`
	}
	q += ` LIMIT 50`
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		slog.Warn("reward rules load failed", "trigger", trigger, "err", err)
		return
	}
	defer rows.Close()
	type row struct {
		id, item int64
		days     int
	}
	list := make([]row, 0, 8)
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.item, &r.days); err != nil {
			slog.Warn("reward rule scan failed", "err", err)
			return
		}
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		slog.Warn("reward rules read failed", "err", err)
		return
	}
	src := trigger
	if src != "signup" && src != "role" {
		src = "signup"
	}
	for _, r := range list {
		if _, err := s.GrantFrameSourced(ctx, GrantFrameInput{
			ID: nextID(), UserID: userID, ItemID: r.item, Days: r.days,
			Source: src, IdemKey: rewardIdem(r.id, userID),
		}); err != nil {
			slog.Warn("reward grant failed", "trigger", trigger, "err", err)
		}
	}
}

// ListRewardGrants pages who already received a signup/role pack.
func (s *Store) ListRewardGrants(ctx context.Context, trigger string, itemID, beforeID int64, limit int) ([]UserFrame, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	args := make([]any, 0, 4)
	where := []string{`f.source IN ('signup','role')`}
	if t := strings.ToLower(strings.TrimSpace(trigger)); t == "signup" || t == "role" {
		args = append(args, t)
		where = append(where, "f.source = $"+strconv.Itoa(len(args)))
	}
	if itemID > 0 {
		args = append(args, itemID)
		where = append(where, "f.item_id = $"+strconv.Itoa(len(args)))
	}
	if beforeID > 0 {
		args = append(args, beforeID)
		where = append(where, "f.id < $"+strconv.Itoa(len(args)))
	}
	sql := `SELECT ` + userFrameCols + `, u.username, coalesce(p.full_name,'')
	        FROM user_frames f
	        JOIN store_items i ON i.id = f.item_id
	        JOIN users u ON u.id = f.user_id
	        LEFT JOIN profiles p ON p.user_id = u.id
	        WHERE ` + strings.Join(where, " AND ") + `
	        ORDER BY f.id DESC`
	args = append(args, limit)
	sql += " LIMIT $" + strconv.Itoa(len(args))
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]UserFrame, 0, limit)
	for rows.Next() {
		var f UserFrame
		if err := rows.Scan(&f.ID, &f.UserID, &f.ItemID, &f.Kind, &f.Source, &f.PricePaid, &f.Days, &f.Active, &f.ExpiresAt, &f.CreatedAt,
			&f.ItemTitle, &f.PreviewKey, &f.AssetKey, &f.AssetMime, &f.Username, &f.FullName); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// ListRewardPeople pages role holders (or signup recipients) for one rule.
func (s *Store) ListRewardPeople(ctx context.Context, rule RewardRule, beforeUserID int64, limit int) ([]RewardPerson, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	now := time.Now()
	if rule.Trigger == "signup" {
		return s.listSignupPeople(ctx, rule.ID, beforeUserID, limit, now)
	}
	if rule.RoleID == nil {
		return nil, nil
	}
	return s.listRolePeople(ctx, rule, beforeUserID, limit, now)
}

func (s *Store) listSignupPeople(ctx context.Context, ruleID, beforeUserID int64, limit int, now time.Time) ([]RewardPerson, error) {
	lo := "reward:" + strconv.FormatInt(ruleID, 10) + ":"
	hi := "reward:" + strconv.FormatInt(ruleID, 10) + ";"
	args := []any{lo, hi}
	where := `f.idem_key >= $1 AND f.idem_key < $2`
	if beforeUserID > 0 {
		args = append(args, beforeUserID)
		where += ` AND f.user_id < $` + strconv.Itoa(len(args))
	}
	args = append(args, limit)
	rows, err := s.pool.Query(ctx,
		`SELECT u.id, u.username, coalesce(p.full_name,''), f.expires_at, f.created_at
		 FROM user_frames f
		 JOIN users u ON u.id = f.user_id
		 LEFT JOIN profiles p ON p.user_id = u.id
		 WHERE `+where+`
		 ORDER BY f.user_id DESC
		 LIMIT $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RewardPerson, 0, limit)
	for rows.Next() {
		var p RewardPerson
		if err := rows.Scan(&p.UserID, &p.Username, &p.FullName, &p.ExpiresAt, &p.GrantedAt); err != nil {
			return nil, err
		}
		p.Assigned = true
		p.Expired = p.ExpiresAt != nil && p.ExpiresAt.Before(now)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) listRolePeople(ctx context.Context, rule RewardRule, beforeUserID int64, limit int, now time.Time) ([]RewardPerson, error) {
	prefix := "reward:" + strconv.FormatInt(rule.ID, 10) + ":"
	args := []any{*rule.RoleID, ScopeGlobal, prefix}
	where := `ur.role_id = $1 AND ur.scope_type = $2 AND ur.scope_id = 0
	          AND (ur.expires_at IS NULL OR ur.expires_at > now())`
	if beforeUserID > 0 {
		args = append(args, beforeUserID)
		where += ` AND ur.user_id < $` + strconv.Itoa(len(args))
	}
	args = append(args, limit)
	rows, err := s.pool.Query(ctx,
		`SELECT u.id, u.username, coalesce(p.full_name,''), uf.expires_at, uf.created_at
		 FROM user_roles ur
		 JOIN users u ON u.id = ur.user_id
		 LEFT JOIN profiles p ON p.user_id = u.id
		 LEFT JOIN user_frames uf ON uf.user_id = u.id AND uf.idem_key = $3 || u.id::text
		 WHERE `+where+`
		 ORDER BY ur.user_id DESC
		 LIMIT $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RewardPerson, 0, limit)
	for rows.Next() {
		var p RewardPerson
		if err := rows.Scan(&p.UserID, &p.Username, &p.FullName, &p.ExpiresAt, &p.GrantedAt); err != nil {
			return nil, err
		}
		p.Assigned = p.GrantedAt != nil
		p.Expired = p.ExpiresAt != nil && p.ExpiresAt.Before(now)
		out = append(out, p)
	}
	return out, rows.Err()
}

// GrantRewardRuleBatch grants a role pack to the next page of holders who
// do not have it yet. Bounded so the HTTP thread never walks the whole role.
func (s *Store) GrantRewardRuleBatch(ctx context.Context, rule RewardRule, nextID func() int64, limit int) (int, error) {
	if rule.Trigger != "role" || rule.RoleID == nil || nextID == nil {
		return 0, nil
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	prefix := "reward:" + strconv.FormatInt(rule.ID, 10) + ":"
	rows, err := s.pool.Query(ctx,
		`SELECT ur.user_id FROM user_roles ur
		 WHERE ur.role_id = $1 AND ur.scope_type = $2 AND ur.scope_id = 0
		   AND (ur.expires_at IS NULL OR ur.expires_at > now())
		   AND NOT EXISTS (
		       SELECT 1 FROM user_frames uf
		       WHERE uf.idem_key = $3 || ur.user_id::text
		   )
		 ORDER BY ur.user_id
		 LIMIT $4`,
		*rule.RoleID, ScopeGlobal, prefix, limit)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	ids := make([]int64, 0, limit)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return 0, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	n := 0
	for _, uid := range ids {
		if _, err := s.GrantFrameSourced(ctx, GrantFrameInput{
			ID: nextID(), UserID: uid, ItemID: rule.ItemID, Days: rule.Days,
			Source: "role", IdemKey: rewardIdem(rule.ID, uid),
		}); err != nil {
			slog.Warn("reward batch grant failed", "err", err)
			continue
		}
		n++
	}
	return n, nil
}

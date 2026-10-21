package legacyroles

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Summary is the dashboard header: counts by state and by old role, the
// current mapping, the live roles to map onto, and the balances picture.
type Summary struct {
	Enabled  bool             `json:"enabled"`
	Total    int              `json:"total"`
	Matched  int              `json:"matched"`
	ByState  map[string]int   `json:"by_state"`
	ByRole   []RoleSummary    `json:"by_role"`
	Map      []MapRow         `json:"map"`
	Roles    []RoleOption     `json:"roles"`
	States   []map[string]any `json:"states"`
	Balances BalanceSummary   `json:"balances"`
}

// RoleSummary is the per-old-role breakdown.
type RoleSummary struct {
	LegacyRole string         `json:"legacy_role"`
	Total      int            `json:"total"`
	ByState    map[string]int `json:"by_state"`
}

// RoleOption is a live role an old role can be mapped onto.
type RoleOption struct {
	ID    int16  `json:"id"`
	Slug  string `json:"slug"`
	Title string `json:"title"`
}

// Summary reads the counts. A handful of small GROUP BY reads over a table
// of a few thousand rows — a dashboard page load, never a hot path.
func (s *Service) Summary(ctx context.Context) (Summary, error) {
	out := Summary{Enabled: s.Enabled(), ByState: map[string]int{}}
	for st := StateWaitingUser; st <= StateReverted; st++ {
		out.ByState[StateSlug(st)] = 0
		out.States = append(out.States, map[string]any{"id": st, "slug": StateSlug(st)})
	}
	pool := s.st.Pool()
	rows, err := pool.Query(ctx, `SELECT legacy_role, state, count(*) FROM legacy_role_claims GROUP BY 1, 2 ORDER BY 1`)
	if err != nil {
		return out, fmt.Errorf("summary: %w", err)
	}
	defer rows.Close()
	perRole := map[string]*RoleSummary{}
	order := []string{}
	for rows.Next() {
		var role string
		var state int16
		var n int
		if err := rows.Scan(&role, &state, &n); err != nil {
			return out, err
		}
		slug := StateSlug(state)
		out.Total += n
		out.ByState[slug] += n
		if state >= StateWaitingMap {
			out.Matched += n
		}
		r := perRole[role]
		if r == nil {
			r = &RoleSummary{LegacyRole: role, ByState: map[string]int{}}
			perRole[role] = r
			order = append(order, role)
		}
		r.Total += n
		r.ByState[slug] += n
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	for _, role := range order {
		out.ByRole = append(out.ByRole, *perRole[role])
	}
	mapping, err := s.loadMap(ctx)
	if err != nil {
		return out, err
	}
	for _, role := range order {
		m, ok := mapping[role]
		if !ok {
			m = MapRow{LegacyRole: role}
		}
		m.Claims = perRole[role].Total
		if m.RoleID != 0 {
			m.RoleTitle = s.roleTitle(m.RoleID)
		}
		out.Map = append(out.Map, m)
	}
	for _, r := range s.ref.Roles() {
		if r.Status == store.RoleActive {
			out.Roles = append(out.Roles, RoleOption{ID: r.ID, Slug: r.Slug, Title: r.Title})
		}
	}
	if out.ByRole == nil {
		out.ByRole = []RoleSummary{}
	}
	if out.Map == nil {
		out.Map = []MapRow{}
	}
	if out.Roles == nil {
		out.Roles = []RoleOption{}
	}
	bs, err := s.balanceSummary(ctx)
	if err != nil {
		return out, err
	}
	out.Balances = bs
	return out, nil
}

// SetMap points an old role at a live role, switches placing on or off and
// picks the mode. roleID 0 clears the mapping (and disables it). actorID is
// remembered when "approve now" is chosen: they become the approver of
// record on every membership placed that way.
func (s *Service) SetMap(ctx context.Context, legacyRole string, roleID int16, enabled, autoApprove bool, actorID int64) error {
	legacyRole = strings.TrimSpace(legacyRole)
	if legacyRole == "" {
		return httpx.E(http.StatusBadRequest, "legacy_role_required", "Which old role?")
	}
	if roleID != 0 {
		r, ok := s.ref.RoleByID(roleID)
		if !ok || r.Status != store.RoleActive {
			return httpx.E(http.StatusUnprocessableEntity, "role_inactive", "Pick an active role.")
		}
	} else {
		enabled = false
	}
	var rid *int16
	if roleID != 0 {
		rid = &roleID
	}
	var by *int64
	if autoApprove {
		by = &actorID
	}
	_, err := s.st.Pool().Exec(ctx, `
		INSERT INTO legacy_role_map (legacy_role, role_id, enabled, auto_approve, auto_approve_by, updated_at)
		VALUES ($1, $2, $3, $4, $5, now())
		ON CONFLICT (legacy_role) DO UPDATE
		   SET role_id = EXCLUDED.role_id, enabled = EXCLUDED.enabled,
		       auto_approve = EXCLUDED.auto_approve, auto_approve_by = EXCLUDED.auto_approve_by, updated_at = now()`,
		legacyRole, rid, enabled, autoApprove, by)
	if err != nil {
		return fmt.Errorf("set map: %w", err)
	}
	// Claims parked on "not mapped" get another look on the next pass.
	_, _ = s.st.Pool().Exec(ctx,
		`UPDATE legacy_role_claims SET updated_at = now() - interval '1 hour' WHERE legacy_role = $1 AND state = $2`,
		legacyRole, StateWaitingMap)
	return nil
}

// SetEnabled flips the roles master switch (persisted + cache).
func (s *Service) SetEnabled(ctx context.Context, on bool) error {
	return s.putBool(ctx, KeyEnabled, on)
}

func (s *Service) putBool(ctx context.Context, key string, on bool) error {
	b, _ := json.Marshal(on)
	if err := s.st.UpsertSetting(ctx, key, b); err != nil {
		return fmt.Errorf("setting: %w", err)
	}
	s.settings.Put(key, b)
	return nil
}

// ClaimView is one row on the claims table: the old side (who they were,
// who they reported to, how many reported to them, what they had in the
// wallet) and the new side (which account matched, where they would be or
// were placed, and why not yet).
type ClaimView struct {
	ID                 int64  `json:"id,string"`
	LegacyUserID       int64  `json:"legacy_user_id"`
	LegacyRole         string `json:"legacy_role"`
	LegacyStatus       string `json:"legacy_status"`
	Email              string `json:"email"`
	FullName           string `json:"full_name"`
	AgencyName         string `json:"agency_name,omitempty"`
	LegacyParentUserID int64  `json:"legacy_parent_user_id,omitempty"`
	ParentEmail        string `json:"parent_email,omitempty"`
	ParentName         string `json:"parent_name,omitempty"`
	ParentRole         string `json:"parent_role,omitempty"`
	ParentUserID       int64  `json:"parent_user_id,string,omitempty"` // the old upline's account here, if registered
	LegacyDownline     int    `json:"legacy_downline"`                 // old direct downline count (role holders)
	LegacyCoins        int64  `json:"legacy_coins"`
	LegacyBeans        int64  `json:"legacy_beans"`
	BalanceState       string `json:"balance_state,omitempty"`

	UserID             int64        `json:"user_id,string,omitempty"`
	Username           string       `json:"username,omitempty"`
	UserEmail          string       `json:"user_email,omitempty"`
	RequestID          int64        `json:"request_id,string,omitempty"`
	MembershipID       int64        `json:"membership_id,string,omitempty"`
	ParentMembershipID int64        `json:"parent_membership_id,string,omitempty"`
	PlacedUnder        *UplineBrief `json:"placed_under,omitempty"` // actual upline once requested/active
	Plan               *Plan        `json:"plan,omitempty"`         // what the next run would do
	State              int16        `json:"state"`
	StateSlug          string       `json:"state_slug"`
	Excluded           bool         `json:"excluded"`
	Note               string       `json:"note"`
	Attempts           int          `json:"attempts"`
	UpdatedAt          time.Time    `json:"updated_at"`
}

// ListFilter narrows the claims table.
type ListFilter struct {
	State      int16
	LegacyRole string
	Query      string // email / name / agency prefix, or exact legacy user id
	Before     int64  // keyset: ids below this
	Limit      int
	Plan       bool // compute the dry-run plan for matched rows
}

// List pages claims newest-id first. With Plan, each matched row carries
// what the next pass would do with it (a few indexed reads per row; the
// page is 50 rows, so this is a dashboard load, not a hot path).
func (s *Service) List(ctx context.Context, f ListFilter) ([]ClaimView, string, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	q := strings.ToLower(strings.TrimSpace(f.Query))
	items, err := s.listClaims(ctx, `($1 = 0 OR c.state = $1)
		   AND ($2 = '' OR c.legacy_role = $2)
		   AND ($3 = '' OR lower(c.email) LIKE $3 || '%' OR lower(c.full_name) LIKE $3 || '%'
		        OR lower(c.agency_name) LIKE $3 || '%' OR c.legacy_user_id::text = $3)
		   AND ($4 = 0 OR c.id < $4)`,
		[]any{f.State, strings.TrimSpace(f.LegacyRole), q, f.Before}, f.Limit+1)
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(items) > f.Limit {
		items = items[:f.Limit]
		next = fmt.Sprint(items[len(items)-1].ID)
	}
	if items == nil {
		items = []ClaimView{}
	}
	if f.Plan {
		mapping, err := s.loadMap(ctx)
		if err != nil {
			return nil, "", err
		}
		for i := range items {
			s.decorate(ctx, &items[i], mapping)
		}
	}
	return items, next, nil
}

// listClaims is the one SELECT behind every claims table: old side, matched
// account, placement ids and the old wallet, newest id first.
func (s *Service) listClaims(ctx context.Context, where string, args []any, limit int) ([]ClaimView, error) {
	args = append(args, limit)
	rows, err := s.st.Pool().Query(ctx, `
		SELECT c.id, c.legacy_user_id, c.legacy_role, c.legacy_status, c.email, c.full_name, c.agency_name,
		       COALESCE(c.legacy_parent_user_id, 0),
		       COALESCE(p.email, ''), COALESCE(p.full_name, ''), COALESCE(p.legacy_role, ''), COALESCE(p.user_id, 0),
		       (SELECT count(*) FROM legacy_role_claims d WHERE d.legacy_parent_user_id = c.legacy_user_id),
		       COALESCE(b.coins, 0), COALESCE(b.beans, 0), COALESCE(b.state, 0),
		       COALESCE(c.user_id, 0), COALESCE(u.username, ''), COALESCE(u.email::text, ''),
		       COALESCE(c.request_id, 0), COALESCE(c.membership_id, 0), COALESCE(c.parent_membership_id, 0),
		       c.state, c.excluded, c.note, c.attempts, c.updated_at
		  FROM legacy_role_claims c
		  LEFT JOIN users u ON u.id = c.user_id
		  LEFT JOIN LATERAL (SELECT p.email, p.full_name, p.legacy_role, p.user_id
		                       FROM legacy_role_claims p WHERE p.legacy_user_id = c.legacy_parent_user_id
		                      ORDER BY (p.user_id IS NOT NULL) DESC, p.id LIMIT 1) p ON true
		  LEFT JOIN legacy_balances b ON b.legacy_user_id = c.legacy_user_id
		 WHERE `+where+`
		 ORDER BY c.id DESC
		 LIMIT $`+fmt.Sprint(len(args)), args...)
	if err != nil {
		return nil, fmt.Errorf("list: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ClaimView, error) {
		var v ClaimView
		var bstate int16
		err := r.Scan(&v.ID, &v.LegacyUserID, &v.LegacyRole, &v.LegacyStatus, &v.Email, &v.FullName, &v.AgencyName,
			&v.LegacyParentUserID, &v.ParentEmail, &v.ParentName, &v.ParentRole, &v.ParentUserID,
			&v.LegacyDownline, &v.LegacyCoins, &v.LegacyBeans, &bstate,
			&v.UserID, &v.Username, &v.UserEmail, &v.RequestID, &v.MembershipID, &v.ParentMembershipID,
			&v.State, &v.Excluded, &v.Note, &v.Attempts, &v.UpdatedAt)
		v.StateSlug = StateSlug(v.State)
		if bstate != 0 {
			v.BalanceState = BalanceStateSlug(bstate)
		}
		return v, err
	})
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []ClaimView{}
	}
	return items, nil
}

// decorate adds the live picture to one row: the actual upline for placed
// claims, and the dry-run plan for everything still to do.
func (s *Service) decorate(ctx context.Context, v *ClaimView, mapping map[string]MapRow) {
	if v.ParentMembershipID != 0 {
		v.PlacedUnder = s.uplineBrief(ctx, v.ParentMembershipID)
	} else if v.MembershipID != 0 {
		if m, err := s.st.GetMembership(ctx, v.MembershipID); err == nil && m.ParentID != 0 {
			v.PlacedUnder = s.uplineBrief(ctx, m.ParentID)
		}
	}
	if v.UserID == 0 || v.State == StateActive || v.State == StateRequested {
		return
	}
	c := claim{
		ID: v.ID, LegacyUserID: v.LegacyUserID, LegacyRole: v.LegacyRole, Email: v.Email, FullName: v.FullName,
		LegacyParentUserID: v.LegacyParentUserID, UserID: v.UserID, AgencyName: v.AgencyName, Excluded: v.Excluded,
	}
	p, err := s.plan(ctx, c, mapping)
	if err != nil {
		p = Plan{Action: "wait", Reason: "Could not evaluate: " + err.Error()}
	}
	v.Plan = &p
}

func (s *Service) uplineBrief(ctx context.Context, membershipID int64) *UplineBrief {
	var b UplineBrief
	var roleID int16
	err := s.st.Pool().QueryRow(ctx, `
		SELECT m.id, m.user_id, COALESCE(u.username, ''), COALESCE(u.email::text, ''), m.role_id
		  FROM memberships m JOIN users u ON u.id = m.user_id WHERE m.id = $1`, membershipID).
		Scan(&b.MembershipID, &b.UserID, &b.Username, &b.Email, &roleID)
	if err != nil {
		return nil
	}
	b.RoleTitle = s.roleTitle(roleID)
	return &b
}

// Retry puts a skipped, waiting or reverted claim back in the queue for the
// next pass and clears an operator skip.
func (s *Service) Retry(ctx context.Context, id int64) error {
	tag, err := s.st.Pool().Exec(ctx, `
		UPDATE legacy_role_claims
		   SET state = CASE WHEN user_id IS NULL THEN $2 ELSE $3 END, excluded = FALSE,
		       note = '', attempts = 0, request_id = NULL, membership_id = NULL, parent_membership_id = NULL,
		       updated_at = now() - interval '1 hour'
		 WHERE id = $1 AND state NOT IN ($4, $5)`, id, StateWaitingUser, StateWaitingMap, StateActive, StateRequested)
	if err != nil {
		return fmt.Errorf("retry: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return httpx.E(http.StatusConflict, "claim_not_retryable", "No such claim, or it is placed already — revert it first.")
	}
	return nil
}

// Skip excludes a claim from every run until Retry. Placed claims cannot be
// skipped; they are reverted.
func (s *Service) Skip(ctx context.Context, id int64) error {
	tag, err := s.st.Pool().Exec(ctx, `
		UPDATE legacy_role_claims
		   SET state = $2, excluded = TRUE, note = 'Skipped by an operator.', updated_at = now()
		 WHERE id = $1 AND state NOT IN ($3, $4)`, id, StateSkipped, StateActive, StateRequested)
	if err != nil {
		return fmt.Errorf("skip: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return httpx.E(http.StatusConflict, "claim_not_skippable", "No such claim, or it is placed already — revert it instead.")
	}
	return nil
}

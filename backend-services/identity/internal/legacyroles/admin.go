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

// Summary is the dashboard header: totals by state and per old role.
type Summary struct {
	Enabled bool             `json:"enabled"`
	Total   int              `json:"total"`
	Matched int              `json:"matched"`
	ByState map[string]int   `json:"by_state"`
	ByRole  []RoleSummary    `json:"by_role"`
	Map     []MapRow         `json:"map"`
	Roles   []RoleOption     `json:"roles"`
	States  []map[string]any `json:"states"`
}

// RoleSummary is one old role's progress.
type RoleSummary struct {
	LegacyRole string         `json:"legacy_role"`
	Total      int            `json:"total"`
	ByState    map[string]int `json:"by_state"`
}

// RoleOption is a live role an old role can be mapped to.
type RoleOption struct {
	ID    int16  `json:"id"`
	Slug  string `json:"slug"`
	Title string `json:"title"`
}

// Summary reads the counts. A handful of small GROUP BY reads over a table
// of a few thousand rows — a dashboard page load, never a hot path.
func (s *Service) Summary(ctx context.Context) (Summary, error) {
	out := Summary{Enabled: s.Enabled(), ByState: map[string]int{}}
	for st := StateWaitingUser; st <= StateSkipped; st++ {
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
	return out, nil
}

// SetMap points an old role at a live role and switches it on or off.
// roleID 0 clears the mapping (and disables it).
func (s *Service) SetMap(ctx context.Context, legacyRole string, roleID int16, enabled bool) error {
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
	_, err := s.st.Pool().Exec(ctx, `
		INSERT INTO legacy_role_map (legacy_role, role_id, enabled, updated_at) VALUES ($1, $2, $3, now())
		ON CONFLICT (legacy_role) DO UPDATE SET role_id = EXCLUDED.role_id, enabled = EXCLUDED.enabled, updated_at = now()`,
		legacyRole, rid, enabled)
	if err != nil {
		return fmt.Errorf("set map: %w", err)
	}
	// Claims parked on "not mapped" get another look on the next pass.
	_, _ = s.st.Pool().Exec(ctx,
		`UPDATE legacy_role_claims SET updated_at = now() - interval '1 hour' WHERE legacy_role = $1 AND state = $2`,
		legacyRole, StateWaitingMap)
	return nil
}

// SetEnabled flips the master switch (persisted + cache).
func (s *Service) SetEnabled(ctx context.Context, on bool) error {
	b, _ := json.Marshal(on)
	if err := s.st.UpsertSetting(ctx, KeyEnabled, b); err != nil {
		return fmt.Errorf("setting: %w", err)
	}
	s.settings.Put(KeyEnabled, b)
	return nil
}

// ClaimView is one row on the claims table.
type ClaimView struct {
	ID                 int64     `json:"id,string"`
	LegacyUserID       int64     `json:"legacy_user_id"`
	LegacyRole         string    `json:"legacy_role"`
	LegacyStatus       string    `json:"legacy_status"`
	Email              string    `json:"email"`
	FullName           string    `json:"full_name"`
	AgencyName         string    `json:"agency_name,omitempty"`
	LegacyParentUserID int64     `json:"legacy_parent_user_id,omitempty"`
	ParentEmail        string    `json:"parent_email,omitempty"`
	UserID             int64     `json:"user_id,string,omitempty"`
	Username           string    `json:"username,omitempty"`
	RequestID          int64     `json:"request_id,string,omitempty"`
	MembershipID       int64     `json:"membership_id,string,omitempty"`
	State              int16     `json:"state"`
	StateSlug          string    `json:"state_slug"`
	Note               string    `json:"note"`
	Attempts           int       `json:"attempts"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// ListFilter narrows the claims table.
type ListFilter struct {
	State      int16
	LegacyRole string
	Query      string // email prefix or exact legacy user id
	Before     int64  // keyset: ids below this
	Limit      int
}

// List pages claims newest-id first.
func (s *Service) List(ctx context.Context, f ListFilter) ([]ClaimView, string, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	q := strings.ToLower(strings.TrimSpace(f.Query))
	rows, err := s.st.Pool().Query(ctx, `
		SELECT c.id, c.legacy_user_id, c.legacy_role, c.legacy_status, c.email, c.full_name, c.agency_name,
		       COALESCE(c.legacy_parent_user_id, 0),
		       COALESCE((SELECT p.email FROM legacy_role_claims p WHERE p.legacy_user_id = c.legacy_parent_user_id LIMIT 1), ''),
		       COALESCE(c.user_id, 0), COALESCE(u.username, ''), COALESCE(c.request_id, 0), COALESCE(c.membership_id, 0),
		       c.state, c.note, c.attempts, c.updated_at
		  FROM legacy_role_claims c
		  LEFT JOIN users u ON u.id = c.user_id
		 WHERE ($1 = 0 OR c.state = $1)
		   AND ($2 = '' OR c.legacy_role = $2)
		   AND ($3 = '' OR lower(c.email) LIKE $3 || '%' OR c.legacy_user_id::text = $3)
		   AND ($4 = 0 OR c.id < $4)
		 ORDER BY c.id DESC
		 LIMIT $5`, f.State, strings.TrimSpace(f.LegacyRole), q, f.Before, f.Limit+1)
	if err != nil {
		return nil, "", fmt.Errorf("list: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ClaimView, error) {
		var v ClaimView
		err := r.Scan(&v.ID, &v.LegacyUserID, &v.LegacyRole, &v.LegacyStatus, &v.Email, &v.FullName, &v.AgencyName,
			&v.LegacyParentUserID, &v.ParentEmail, &v.UserID, &v.Username, &v.RequestID, &v.MembershipID,
			&v.State, &v.Note, &v.Attempts, &v.UpdatedAt)
		v.StateSlug = StateSlug(v.State)
		return v, err
	})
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
	return items, next, nil
}

// Retry puts a skipped (or stuck) claim back in the queue for the next pass.
func (s *Service) Retry(ctx context.Context, id int64) error {
	tag, err := s.st.Pool().Exec(ctx, `
		UPDATE legacy_role_claims
		   SET state = CASE WHEN user_id IS NULL THEN $2 ELSE $3 END,
		       note = '', attempts = 0, request_id = NULL, updated_at = now() - interval '1 hour'
		 WHERE id = $1 AND state <> $4`, id, StateWaitingUser, StateWaitingMap, StateActive)
	if err != nil {
		return fmt.Errorf("retry: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return httpx.E(http.StatusNotFound, "claim_not_found", "No such claim, or it is already active.")
	}
	return nil
}

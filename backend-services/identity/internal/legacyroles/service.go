// Package legacyroles carries role holders of the previous app (Laravel /
// MySQL) into this one. The old dump is loaded into legacy_role_claims by
// tools/legacy_roles/load_dump.py; this service matches each claim to an
// account here by email — whether the person had already registered or
// signs up later — and opens an ordinary pending role request under the
// same upline, so the upline approves it in the normal Approvals flow.
//
// Self-contained on purpose: it owns two tables and reads the role engine
// through two exported calls. It never writes memberships, permissions or
// users, and the whole thing is behind the legacy_roles.enabled switch
// (default off) so it can be stopped once the backup is consumed and
// removed later without touching anything else.
package legacyroles

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"xani.dev/identity/internal/refdata"
	"xani.dev/identity/internal/roles"
	"xani.dev/identity/internal/settings"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// KeyEnabled is the master switch. Off: no matching, no new requests.
const KeyEnabled = "legacy_roles.enabled"

// Claim states.
const (
	StateWaitingUser   int16 = 1 // email not registered here yet
	StateWaitingMap    int16 = 2 // old role not mapped / not enabled
	StateWaitingUpline int16 = 3 // no ancestor holds an allowed upline role yet
	StateRequested     int16 = 4 // pending role request opened
	StateActive        int16 = 5 // membership live
	StateSkipped       int16 = 6 // closed without a membership; Retry re-evaluates
)

var stateSlugs = map[int16]string{
	StateWaitingUser: "waiting_user", StateWaitingMap: "waiting_map", StateWaitingUpline: "waiting_upline",
	StateRequested: "requested", StateActive: "active", StateSkipped: "skipped",
}

// StateSlug names a state for the API.
func StateSlug(s int16) string { return stateSlugs[s] }

// Deps wires the service.
type Deps struct {
	Store    *store.Store
	Ref      *refdata.Cache
	Roles    *roles.Service
	Settings *settings.Cache
}

// Service is the importer.
type Service struct {
	st       *store.Store
	ref      *refdata.Cache
	roles    *roles.Service
	settings *settings.Cache
	mu       sync.Mutex // one sweep at a time (ticker vs "Run now")
}

// New builds the service.
func New(d Deps) *Service {
	return &Service{st: d.Store, ref: d.Ref, roles: d.Roles, settings: d.Settings}
}

// Enabled reports the master switch.
func (s *Service) Enabled() bool { return s.settings.Bool(KeyEnabled, false) }

// Run sweeps every 30 seconds while the switch is on.
func (s *Service) Run(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if !s.Enabled() {
				continue
			}
			cctx, cancel := context.WithTimeout(ctx, 25*time.Second)
			if _, err := s.Sweep(cctx, false); err != nil {
				slog.Warn("legacyroles: sweep", "err", err)
			}
			cancel()
		}
	}
}

// SweepResult is what one pass did.
type SweepResult struct {
	Matched   int `json:"matched"`
	Requested int `json:"requested"`
	Activated int `json:"activated"`
	Skipped   int `json:"skipped"`
	Waiting   int `json:"waiting"`
	Errors    int `json:"errors"`
}

// Sweep runs one bounded pass: match accounts by email, reconcile open
// requests, then evaluate waiting claims. force re-evaluates every waiting
// claim; the ticker only revisits those not touched in the last minute.
func (s *Service) Sweep(ctx context.Context, force bool) (SweepResult, error) {
	var res SweepResult
	if !s.mu.TryLock() {
		return res, httpx.E(409, "sweep_running", "A pass is already running; try again in a moment.")
	}
	defer s.mu.Unlock()
	if !s.Enabled() {
		return res, nil
	}
	pool := s.st.Pool()

	// 1. Email match. users.email is CITEXT, so the comparison is
	// case-insensitive; deleted / banned accounts are not matched.
	tag, err := pool.Exec(ctx, `
		UPDATE legacy_role_claims c
		   SET user_id = u.id, state = $1, note = '', updated_at = now()
		  FROM users u
		 WHERE c.state = $2 AND c.user_id IS NULL
		   AND u.email = c.email AND u.state = $3`,
		StateWaitingMap, StateWaitingUser, store.UserActive)
	if err != nil {
		return res, fmt.Errorf("match: %w", err)
	}
	res.Matched = int(tag.RowsAffected())

	// 2. Reconcile opened requests against the engine's decision.
	if err := s.reconcile(ctx, &res); err != nil {
		return res, err
	}

	// 3. Evaluate waiting claims, oldest first, bounded per pass.
	freshness := "AND c.updated_at < now() - interval '45 seconds'"
	if force {
		freshness = ""
	}
	rows, err := pool.Query(ctx, `
		SELECT c.id, c.legacy_user_id, c.legacy_role, c.email, c.full_name, c.legacy_parent_user_id, c.user_id, c.agency_name
		  FROM legacy_role_claims c
		 WHERE c.state IN ($1, $2) AND c.user_id IS NOT NULL `+freshness+`
		 ORDER BY c.updated_at ASC, c.id ASC
		 LIMIT 500`, StateWaitingMap, StateWaitingUpline)
	if err != nil {
		return res, fmt.Errorf("select: %w", err)
	}
	claims, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (claim, error) {
		var c claim
		var parent, user *int64
		err := r.Scan(&c.ID, &c.LegacyUserID, &c.LegacyRole, &c.Email, &c.FullName, &parent, &user, &c.AgencyName)
		if parent != nil {
			c.LegacyParentUserID = *parent
		}
		if user != nil {
			c.UserID = *user
		}
		return c, err
	})
	if err != nil {
		return res, fmt.Errorf("collect: %w", err)
	}
	mapping, err := s.loadMap(ctx)
	if err != nil {
		return res, err
	}
	for _, c := range claims {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		s.evaluate(ctx, c, mapping, &res)
	}
	return res, nil
}

type claim struct {
	ID                 int64
	LegacyUserID       int64
	LegacyRole         string
	Email              string
	FullName           string
	AgencyName         string
	LegacyParentUserID int64
	UserID             int64
}

// MapRow is one dashboard mapping: old role name -> live role.
type MapRow struct {
	LegacyRole string `json:"legacy_role"`
	RoleID     int16  `json:"role_id,omitempty"`
	Enabled    bool   `json:"enabled"`
	RoleTitle  string `json:"role_title,omitempty"`
	Claims     int    `json:"claims"`
}

func (s *Service) loadMap(ctx context.Context) (map[string]MapRow, error) {
	rows, err := s.st.Pool().Query(ctx, `SELECT legacy_role, COALESCE(role_id, 0), enabled FROM legacy_role_map`)
	if err != nil {
		return nil, fmt.Errorf("map: %w", err)
	}
	defer rows.Close()
	out := map[string]MapRow{}
	for rows.Next() {
		var m MapRow
		if err := rows.Scan(&m.LegacyRole, &m.RoleID, &m.Enabled); err != nil {
			return nil, err
		}
		out[m.LegacyRole] = m
	}
	return out, rows.Err()
}

// evaluate moves one matched claim forward as far as the world allows.
func (s *Service) evaluate(ctx context.Context, c claim, mapping map[string]MapRow, res *SweepResult) {
	m, ok := mapping[c.LegacyRole]
	if !ok || !m.Enabled || m.RoleID == 0 {
		s.set(ctx, c.ID, StateWaitingMap, "Old role “"+c.LegacyRole+"” is not mapped to a live role yet.", nil)
		res.Waiting++
		return
	}
	role, ok := s.ref.RoleByID(m.RoleID)
	if !ok || role.Status != store.RoleActive {
		s.set(ctx, c.ID, StateWaitingMap, "The mapped role is not active.", nil)
		res.Waiting++
		return
	}

	// Already placed here? Same role: done. A different active role: the old
	// app was single-role, so this is a decision for a person, not the sweeper.
	held, err := s.st.ListUserMemberships(ctx, c.UserID, true)
	if err != nil {
		s.fail(ctx, c.ID, "membership lookup: "+err.Error(), res)
		return
	}
	for _, h := range held {
		if h.Status != store.MembershipActive {
			continue
		}
		if h.RoleID == role.ID {
			s.set(ctx, c.ID, StateActive, "", map[string]any{"membership_id": h.ID})
			res.Activated++
			return
		}
		other := s.roleTitle(h.RoleID)
		s.set(ctx, c.ID, StateSkipped, fmt.Sprintf("Already holds %s here; old role was %s. Retry to open a %s request anyway.", other, c.LegacyRole, role.Title), nil)
		res.Skipped++
		return
	}

	// A request already open for this person + role (ours or a manual one)?
	if id, err := s.openRequestID(ctx, c.UserID, role.ID); err == nil && id != 0 {
		s.set(ctx, c.ID, StateRequested, "", map[string]any{"request_id": id})
		res.Requested++
		return
	}

	parentID, waitNote, err := s.resolveUpline(ctx, c, role)
	if err != nil {
		s.fail(ctx, c.ID, "upline: "+err.Error(), res)
		return
	}
	if waitNote != "" {
		s.set(ctx, c.ID, StateWaitingUpline, waitNote, nil)
		res.Waiting++
		return
	}

	note := "Imported from the previous app (" + c.LegacyRole + ")."
	if c.AgencyName != "" {
		note += " Agency: " + c.AgencyName + "."
	}
	view, err := s.roles.OpenLegacyPlacement(ctx, c.UserID, role.ID, parentID, fmt.Sprintf("%s%d", roles.LegacyIdemPrefix, c.ID), note)
	if err != nil {
		var he *httpx.Error
		if errors.As(err, &he) {
			switch he.Code {
			case "already_member":
				s.set(ctx, c.ID, StateActive, "", nil)
				res.Activated++
			case "request_open":
				if id, err := s.openRequestID(ctx, c.UserID, role.ID); err == nil && id != 0 {
					s.set(ctx, c.ID, StateRequested, "", map[string]any{"request_id": id})
				} else {
					s.set(ctx, c.ID, StateRequested, he.Message, nil)
				}
				res.Requested++
			case "upline_inactive", "unknown_upline", "placement_forbidden", "upline_required", "same_role_child_forbidden":
				s.set(ctx, c.ID, StateWaitingUpline, he.Message, nil)
				res.Waiting++
			default: // blocked, user_inactive, role_inactive, self_upline …
				s.set(ctx, c.ID, StateSkipped, he.Message, nil)
				res.Skipped++
			}
			return
		}
		s.fail(ctx, c.ID, err.Error(), res)
		return
	}
	s.set(ctx, c.ID, StateRequested, "", map[string]any{"request_id": view.ID, "parent_membership_id": parentID})
	res.Requested++
}

// resolveUpline walks the old parent chain (up to 12 hops) and returns the
// first ancestor's live membership this role may sit under. An empty chain
// places top-level roles at the top; otherwise the wait note names who is
// missing so an operator can see what the claim is waiting for.
func (s *Service) resolveUpline(ctx context.Context, c claim, role store.Role) (int64, string, error) {
	pool := s.st.Pool()
	legacyID := c.LegacyParentUserID
	seen := map[int64]bool{c.LegacyUserID: true}
	var firstMissing string
	for hop := 0; hop < 12 && legacyID != 0 && !seen[legacyID]; hop++ {
		seen[legacyID] = true
		var (
			name, email, legacyRole string
			userID, nextParent      *int64
		)
		err := pool.QueryRow(ctx, `
			SELECT COALESCE(full_name, ''), email, legacy_role, user_id, legacy_parent_user_id
			  FROM legacy_role_claims WHERE legacy_user_id = $1
			 ORDER BY (user_id IS NOT NULL) DESC, state DESC, id ASC LIMIT 1`, legacyID).
			Scan(&name, &email, &legacyRole, &userID, &nextParent)
		if errors.Is(err, pgx.ErrNoRows) {
			break // ancestor was not in the dump (not a role holder); chain ends
		}
		if err != nil {
			return 0, "", err
		}
		if userID != nil {
			held, err := s.st.ListUserMemberships(ctx, *userID, true)
			if err != nil {
				return 0, "", err
			}
			for _, h := range held {
				if h.Status != store.MembershipActive {
					continue
				}
				parentRole, ok := s.ref.RoleByID(h.RoleID)
				if ok && s.roles.PlacementAllowed(role, &parentRole) == nil {
					return h.ID, "", nil
				}
			}
		}
		if firstMissing == "" {
			who := strings.TrimSpace(name)
			if who == "" {
				who = email
			}
			if userID == nil {
				firstMissing = fmt.Sprintf("Upline %s (%s, old role %s) has not registered here yet.", who, email, legacyRole)
			} else {
				firstMissing = fmt.Sprintf("Upline %s (%s) does not hold a role a %s can report to yet.", who, email, role.Title)
			}
		}
		if nextParent == nil {
			break
		}
		legacyID = *nextParent
	}
	if s.roles.PlacementAllowed(role, nil) == nil {
		return 0, "", nil // top-level role: place at the top of the tree
	}
	if firstMissing == "" {
		firstMissing = fmt.Sprintf("A %s needs an upline and none was recorded in the old app.", role.Title)
	}
	return 0, firstMissing, nil
}

func (s *Service) openRequestID(ctx context.Context, userID int64, roleID int16) (int64, error) {
	var id int64
	err := s.st.Pool().QueryRow(ctx, `
		SELECT id FROM role_requests
		 WHERE subject_user_id = $1 AND role_id = $2 AND status = $3 AND kind IN ($4, $5)
		 ORDER BY id DESC LIMIT 1`,
		userID, roleID, store.RequestPending, store.RequestAssign, store.RequestApply).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// reconcile closes the loop on requested claims using the engine's own
// request status: approved -> active, any other terminal state -> skipped.
func (s *Service) reconcile(ctx context.Context, res *SweepResult) error {
	pool := s.st.Pool()
	tag, err := pool.Exec(ctx, `
		UPDATE legacy_role_claims c
		   SET state = $1, note = '', updated_at = now(),
		       membership_id = (SELECT m.id FROM memberships m
		                         WHERE m.user_id = c.user_id AND m.role_id = q.role_id AND m.status IN ($4, $5)
		                         ORDER BY m.id DESC LIMIT 1)
		  FROM role_requests q
		 WHERE q.id = c.request_id AND c.state = $2 AND q.status = $3`,
		StateActive, StateRequested, store.RequestApproved, store.MembershipActive, store.MembershipSuspended)
	if err != nil {
		return fmt.Errorf("reconcile approved: %w", err)
	}
	res.Activated += int(tag.RowsAffected())
	tag, err = pool.Exec(ctx, `
		UPDATE legacy_role_claims c
		   SET state = $1, updated_at = now(),
		       note = CASE q.status WHEN $4 THEN 'Request was rejected' || CASE WHEN q.reason <> '' THEN ': ' || q.reason ELSE '.' END
		                            WHEN $5 THEN 'Request was cancelled.'
		                            ELSE 'Request expired before the upline decided.' END
		  FROM role_requests q
		 WHERE q.id = c.request_id AND c.state = $2 AND q.status IN ($4, $5, $6) AND q.status <> $3`,
		StateSkipped, StateRequested, store.RequestApproved, store.RequestRejected, store.RequestCancelled, store.RequestExpired)
	if err != nil {
		return fmt.Errorf("reconcile closed: %w", err)
	}
	res.Skipped += int(tag.RowsAffected())
	return nil
}

func (s *Service) set(ctx context.Context, id int64, state int16, note string, extra map[string]any) {
	var reqID, memID, parentID *int64
	if extra != nil {
		if v, ok := extra["request_id"].(int64); ok && v != 0 {
			reqID = &v
		}
		if v, ok := extra["membership_id"].(int64); ok && v != 0 {
			memID = &v
		}
		if v, ok := extra["parent_membership_id"].(int64); ok && v != 0 {
			parentID = &v
		}
	}
	_, err := s.st.Pool().Exec(ctx, `
		UPDATE legacy_role_claims
		   SET state = $2, note = $3, updated_at = now(),
		       request_id = COALESCE($4, request_id),
		       membership_id = COALESCE($5, membership_id),
		       parent_membership_id = COALESCE($6, parent_membership_id)
		 WHERE id = $1`, id, state, clip(note, 300), reqID, memID, parentID)
	if err != nil {
		slog.Warn("legacyroles: update claim", "id", id, "err", err)
	}
}

func (s *Service) fail(ctx context.Context, id int64, note string, res *SweepResult) {
	res.Errors++
	_, err := s.st.Pool().Exec(ctx,
		`UPDATE legacy_role_claims SET attempts = attempts + 1, note = $2, updated_at = now() WHERE id = $1`,
		id, clip(note, 300))
	if err != nil {
		slog.Warn("legacyroles: record failure", "id", id, "err", err)
	}
}

func (s *Service) roleTitle(id int16) string {
	if r, ok := s.ref.RoleByID(id); ok {
		return r.Title
	}
	return fmt.Sprintf("role #%d", id)
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

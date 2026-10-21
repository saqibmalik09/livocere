// Package legacyroles carries role holders of the previous app (Laravel /
// MySQL) into this one. The old dump is loaded into legacy_role_claims by
// tools/legacy_roles/load_dump.py; this service matches each claim to an
// account here by email — whether the person had already registered or
// signs up later — and places them under the same upline (also found by
// email) through the role engine: a pending request the upline approves, or
// an immediate placement when the operator chose "approve now" for that role.
//
// Every claim can be previewed before anything is written (Plan), runs can
// be scoped to one old role or a handful of claims, a claim can be skipped,
// and what the import did can be reverted. Old wallets travel separately
// (balances.go).
//
// Self-contained on purpose: it owns three tables and reaches the role
// engine and the ledger through a few exported calls. It is behind switches
// that default off, so it can be stopped once the backup is consumed and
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
	"xani.dev/identity/internal/profile"
	"xani.dev/identity/internal/refdata"
	"xani.dev/identity/internal/roles"
	"xani.dev/identity/internal/settings"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// KeyEnabled is the roles master switch. Off: no matching, no placements.
const KeyEnabled = "legacy_roles.enabled"

// Claim states.
const (
	StateWaitingUser   int16 = 1 // email not registered here yet
	StateWaitingMap    int16 = 2 // old role not mapped / placing off
	StateWaitingUpline int16 = 3 // the old upline cannot be the upline here yet
	StateRequested     int16 = 4 // pending role request opened
	StateActive        int16 = 5 // membership live
	StateSkipped       int16 = 6 // closed without a membership; Retry re-evaluates
	StateReverted      int16 = 7 // placement undone by an operator
)

var stateSlugs = map[int16]string{
	StateWaitingUser: "waiting_user", StateWaitingMap: "waiting_map", StateWaitingUpline: "waiting_upline",
	StateRequested: "requested", StateActive: "active", StateSkipped: "skipped", StateReverted: "reverted",
}

// StateSlug names a state for the API.
func StateSlug(s int16) string { return stateSlugs[s] }

// Deps wires the service.
type Deps struct {
	Store    *store.Store
	Ref      *refdata.Cache
	Roles    *roles.Service
	Profile  *profile.Service
	Settings *settings.Cache
}

// Service is the importer.
type Service struct {
	st       *store.Store
	ref      *refdata.Cache
	roles    *roles.Service
	profile  *profile.Service
	settings *settings.Cache
	mu       sync.Mutex // one roles pass at a time (ticker vs "Run now")
	bmu      sync.Mutex // one balances pass at a time
}

// New builds the service.
func New(d Deps) *Service {
	return &Service{st: d.Store, ref: d.Ref, roles: d.Roles, profile: d.Profile, settings: d.Settings}
}

// Enabled reports the roles master switch.
func (s *Service) Enabled() bool { return s.settings.Bool(KeyEnabled, false) }

// Run keeps the preview current: every minute it matches newly registered
// accounts to their old rows by email and reads back decisions the uplines
// made in Approvals. It never places anyone and never credits anything —
// that happens only when an operator presses Run on the dashboard.
func (s *Service) Run(ctx context.Context) {
	t := time.NewTicker(60 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			if err := s.Refresh(cctx); err != nil {
				slog.Warn("legacyroles: refresh", "err", err)
			}
			cancel()
		}
	}
}

// Refresh matches accounts by email (roles and wallets) and reconciles open
// requests. Read-mostly: it only fills in user_id and mirrors request
// outcomes; nothing is placed or credited.
func (s *Service) Refresh(ctx context.Context) error {
	if !s.mu.TryLock() {
		return nil
	}
	defer s.mu.Unlock()
	var res SweepResult
	if err := s.matchClaims(ctx, &res); err != nil {
		return err
	}
	if err := s.reconcile(ctx, &res); err != nil {
		return err
	}
	return s.matchBalances(ctx)
}

func (s *Service) matchClaims(ctx context.Context, res *SweepResult) error {
	// users.email is CITEXT, so the comparison is case-insensitive;
	// deleted / banned accounts are not matched.
	tag, err := s.st.Pool().Exec(ctx, `
		UPDATE legacy_role_claims c
		   SET user_id = u.id, state = $1, note = '', updated_at = now()
		  FROM users u
		 WHERE c.state = $2 AND c.user_id IS NULL
		   AND u.email = c.email AND u.state = $3`,
		StateWaitingMap, StateWaitingUser, store.UserActive)
	if err != nil {
		return fmt.Errorf("match: %w", err)
	}
	res.Matched = int(tag.RowsAffected())
	return nil
}

// RunOptions scopes a pass: one old role, a handful of rows, or (both
// empty) everything with placing on.
type RunOptions struct {
	LegacyRole string
	IDs        []int64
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

// Sweep is one operator-triggered pass: match accounts by email, reconcile
// open requests, then place the waiting claims in scope. Only ever called
// from the dashboard's Run buttons.
func (s *Service) Sweep(ctx context.Context, opt RunOptions) (SweepResult, error) {
	var res SweepResult
	if !s.mu.TryLock() {
		return res, httpx.E(409, "sweep_running", "A pass is already running; try again in a moment.")
	}
	defer s.mu.Unlock()
	if !s.Enabled() {
		return res, nil
	}
	pool := s.st.Pool()

	if err := s.matchClaims(ctx, &res); err != nil {
		return res, err
	}
	if err := s.reconcile(ctx, &res); err != nil {
		return res, err
	}

	where := []string{"c.state IN ($1, $2)", "c.user_id IS NOT NULL", "NOT c.excluded"}
	args := []any{StateWaitingMap, StateWaitingUpline}
	if opt.LegacyRole != "" {
		args = append(args, opt.LegacyRole)
		where = append(where, fmt.Sprintf("c.legacy_role = $%d", len(args)))
	}
	if len(opt.IDs) > 0 {
		args = append(args, opt.IDs)
		where = append(where, fmt.Sprintf("c.id = ANY($%d)", len(args)))
	}
	rows, err := pool.Query(ctx, `
		SELECT `+claimCols+`
		  FROM legacy_role_claims c
		 WHERE `+strings.Join(where, " AND ")+`
		 ORDER BY c.updated_at ASC, c.id ASC
		 LIMIT 500`, args...)
	if err != nil {
		return res, fmt.Errorf("select: %w", err)
	}
	claims, err := pgx.CollectRows(rows, scanClaim)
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
		p, err := s.plan(ctx, c, mapping)
		if err != nil {
			s.fail(ctx, c.ID, err.Error(), &res)
			continue
		}
		s.apply(ctx, c, p, &res)
	}
	return res, nil
}

const claimCols = `c.id, c.legacy_user_id, c.legacy_role, c.email, COALESCE(c.full_name, ''),
	COALESCE(c.legacy_parent_user_id, 0), COALESCE(c.user_id, 0), COALESCE(c.agency_name, ''), c.excluded, c.generation`

type claim struct {
	ID                 int64
	LegacyUserID       int64
	LegacyRole         string
	Email              string
	FullName           string
	LegacyParentUserID int64
	UserID             int64
	AgencyName         string
	Excluded           bool
	Generation         int
}

func scanClaim(r pgx.CollectableRow) (claim, error) {
	var c claim
	err := r.Scan(&c.ID, &c.LegacyUserID, &c.LegacyRole, &c.Email, &c.FullName,
		&c.LegacyParentUserID, &c.UserID, &c.AgencyName, &c.Excluded, &c.Generation)
	return c, err
}

// idem is the request idempotency key for a claim. The first run uses the
// bare claim id (matching requests already opened); every revert bumps the
// generation so the next run opens a new request instead of replaying the
// cancelled one.
func (c claim) idem() string {
	if c.Generation == 0 {
		return fmt.Sprintf("%s%d", roles.LegacyIdemPrefix, c.ID)
	}
	return fmt.Sprintf("%s%d:%d", roles.LegacyIdemPrefix, c.ID, c.Generation)
}

// MapRow is one dashboard mapping: old role name -> live role, and how to
// place: a pending request for the upline (default) or approved on the spot.
type MapRow struct {
	LegacyRole    string `json:"legacy_role"`
	RoleID        int16  `json:"role_id,omitempty"`
	Enabled       bool   `json:"enabled"`
	AutoApprove   bool   `json:"auto_approve"`
	AutoApproveBy int64  `json:"-"`
	RoleTitle     string `json:"role_title,omitempty"`
	Claims        int    `json:"claims"`
}

func (s *Service) loadMap(ctx context.Context) (map[string]MapRow, error) {
	rows, err := s.st.Pool().Query(ctx,
		`SELECT legacy_role, COALESCE(role_id, 0), enabled, auto_approve, COALESCE(auto_approve_by, 0) FROM legacy_role_map`)
	if err != nil {
		return nil, fmt.Errorf("map: %w", err)
	}
	defer rows.Close()
	out := map[string]MapRow{}
	for rows.Next() {
		var m MapRow
		if err := rows.Scan(&m.LegacyRole, &m.RoleID, &m.Enabled, &m.AutoApprove, &m.AutoApproveBy); err != nil {
			return nil, err
		}
		out[m.LegacyRole] = m
	}
	return out, rows.Err()
}

// ─── planning (read-only) ─────────────────────────────────────────────────────

// Plan is what a pass would do with one matched claim, computed without
// writing anything, so the dashboard can show "X will go under Y" first.
type Plan struct {
	// Action: place (approve now) · request (pending for the upline) ·
	// active (already holds the role) · wait · skip.
	Action     string       `json:"action"`
	Reason     string       `json:"reason,omitempty"`
	ApproveNow bool         `json:"approve_now"`
	RoleID     int16        `json:"role_id,omitempty"`
	RoleTitle  string       `json:"role_title,omitempty"`
	Upline     *UplineBrief `json:"upline,omitempty"` // where it would be placed (nil = top)
	Top        bool         `json:"top,omitempty"`    // placed at the top of the tree

	waitState    int16
	requestID    int64
	membershipID int64
	role         store.Role
	parentID     int64
	mapRow       MapRow
}

// UplineBrief is the live membership a claim would be placed under.
type UplineBrief struct {
	MembershipID int64  `json:"membership_id,string"`
	UserID       int64  `json:"user_id,string"`
	Username     string `json:"username,omitempty"`
	Email        string `json:"email,omitempty"`
	RoleTitle    string `json:"role_title"`
}

func wait(state int16, reason string) Plan {
	return Plan{Action: "wait", Reason: reason, waitState: state}
}

func (s *Service) plan(ctx context.Context, c claim, mapping map[string]MapRow) (Plan, error) {
	if c.Excluded {
		return Plan{Action: "skip", Reason: "Skipped by an operator."}, nil
	}
	m, ok := mapping[c.LegacyRole]
	if !ok || m.RoleID == 0 {
		return wait(StateWaitingMap, "Old role “"+c.LegacyRole+"” is not mapped to a live role yet."), nil
	}
	role, ok := s.ref.RoleByID(m.RoleID)
	if !ok || role.Status != store.RoleActive {
		return wait(StateWaitingMap, "The mapped role is not active."), nil
	}
	base := Plan{RoleID: role.ID, RoleTitle: role.Title, ApproveNow: m.AutoApprove, role: role, mapRow: m}

	// Already placed here? Same role: done. A different active role: the old
	// app was single-role, so this is a decision for a person, not the sweeper.
	held, err := s.st.ListUserMemberships(ctx, c.UserID, true)
	if err != nil {
		return Plan{}, fmt.Errorf("membership lookup: %w", err)
	}
	for _, h := range held {
		if h.Status != store.MembershipActive {
			continue
		}
		if h.RoleID == role.ID {
			p := base
			p.Action, p.membershipID = "active", h.ID
			return p, nil
		}
		p := base
		p.Action = "skip"
		p.Reason = fmt.Sprintf("Already holds %s here; old role was %s. Retry to open a %s request anyway.", s.roleTitle(h.RoleID), c.LegacyRole, role.Title)
		return p, nil
	}

	// A request already open for this person + role (ours or a manual one)?
	if id, err := s.openRequestID(ctx, c.UserID, role.ID); err == nil && id != 0 {
		p := base
		p.Action, p.requestID = "request", id
		p.Reason = "A request is already pending."
		return p, nil
	}

	up, reason, err := s.resolveUpline(ctx, c, role)
	if err != nil {
		return Plan{}, err
	}
	if reason != "" {
		p := base
		p.Action, p.Reason, p.waitState = "wait", reason, StateWaitingUpline
		return p, nil
	}
	p := base
	p.Upline = up
	p.Top = up == nil
	if up != nil {
		p.parentID = up.MembershipID
	}
	if !m.Enabled {
		p.Action, p.Reason, p.waitState = "wait", "Placing is off for “"+c.LegacyRole+"”; turn it on to run.", StateWaitingMap
		return p, nil
	}
	if m.AutoApprove {
		p.Action = "place"
	} else {
		p.Action = "request"
	}
	return p, nil
}

// resolveUpline finds the live membership this claim goes under: the old
// direct upline, matched by email, holding a role here that this role may
// report to. No climbing to grandparents — if the direct upline cannot be
// the upline here yet, the claim waits and the reason says exactly why, so
// nobody ends up under someone they never reported to.
func (s *Service) resolveUpline(ctx context.Context, c claim, role store.Role) (*UplineBrief, string, error) {
	topOK := s.roles.PlacementAllowed(role, nil) == nil
	if c.LegacyParentUserID == 0 {
		if topOK {
			return nil, "", nil
		}
		return nil, fmt.Sprintf("A %s needs an upline and the old app recorded none.", role.Title), nil
	}
	var (
		pName, pEmail, pRole string
		pUserID              int64
	)
	err := s.st.Pool().QueryRow(ctx, `
		SELECT COALESCE(full_name, ''), email, legacy_role, COALESCE(user_id, 0)
		  FROM legacy_role_claims WHERE legacy_user_id = $1
		 ORDER BY (user_id IS NOT NULL) DESC, id ASC LIMIT 1`, c.LegacyParentUserID).
		Scan(&pName, &pEmail, &pRole, &pUserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Sprintf("Old upline #%d was not a role holder in the backup, so there is nobody to place under.", c.LegacyParentUserID), nil
	}
	if err != nil {
		return nil, "", err
	}
	who := strings.TrimSpace(pName)
	if who == "" {
		who = pEmail
	}
	if pUserID == 0 {
		// The upline's own claim may not have been matched yet this pass.
		err := s.st.Pool().QueryRow(ctx, `SELECT id FROM users WHERE email = $1 AND state = $2 ORDER BY id LIMIT 1`, pEmail, store.UserActive).Scan(&pUserID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, "", err
		}
	}
	if pUserID == 0 {
		return nil, fmt.Sprintf("Upline %s (%s, old role %s) has not registered here yet.", who, pEmail, pRole), nil
	}
	held, err := s.st.ListUserMemberships(ctx, pUserID, true)
	if err != nil {
		return nil, "", err
	}
	var holds []string
	for _, h := range held {
		if h.Status != store.MembershipActive {
			continue
		}
		pr, ok := s.ref.RoleByID(h.RoleID)
		if !ok {
			continue
		}
		if s.roles.PlacementAllowed(role, &pr) == nil {
			return &UplineBrief{MembershipID: h.ID, UserID: pUserID, Username: h.Username, Email: pEmail, RoleTitle: pr.Title}, "", nil
		}
		holds = append(holds, pr.Title)
	}
	if len(holds) == 0 {
		return nil, fmt.Sprintf("Upline %s (%s) has no role here yet (old role %s).", who, pEmail, pRole), nil
	}
	return nil, fmt.Sprintf("Upline %s (%s) is %s here; a %s cannot report to that role. Change the role's rules or place manually.",
		who, pEmail, strings.Join(holds, " / "), role.Title), nil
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

// ─── applying ─────────────────────────────────────────────────────────────────

// apply carries a plan out. Only "place" and "request" (new) touch the
// engine; everything else records state on the claim.
func (s *Service) apply(ctx context.Context, c claim, p Plan, res *SweepResult) {
	switch p.Action {
	case "active":
		s.set(ctx, c.ID, StateActive, "", map[string]any{"membership_id": p.membershipID})
		res.Activated++
		return
	case "skip":
		s.set(ctx, c.ID, StateSkipped, p.Reason, nil)
		res.Skipped++
		return
	case "wait":
		s.set(ctx, c.ID, p.waitState, p.Reason, nil)
		res.Waiting++
		return
	case "request":
		if p.requestID != 0 {
			s.set(ctx, c.ID, StateRequested, "", map[string]any{"request_id": p.requestID})
			res.Requested++
			return
		}
	}

	note := "Imported from the previous app (" + c.LegacyRole + ")."
	if c.AgencyName != "" {
		note += " Agency: " + c.AgencyName + "."
	}
	view, err := s.roles.OpenLegacyPlacement(ctx, roles.LegacyPlacement{
		SubjectID: c.UserID, RoleID: p.role.ID, ParentID: p.parentID,
		Idem: c.idem(), Note: note,
		ApproveNow: p.mapRow.AutoApprove, ApprovedBy: p.mapRow.AutoApproveBy,
	})
	if err != nil {
		var he *httpx.Error
		if errors.As(err, &he) {
			switch he.Code {
			case "already_member":
				s.set(ctx, c.ID, StateActive, "", nil)
				res.Activated++
			case "request_open":
				if id, err := s.openRequestID(ctx, c.UserID, p.role.ID); err == nil && id != 0 {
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
	extra := map[string]any{"request_id": view.ID, "parent_membership_id": p.parentID}
	if view.Status == store.RequestApproved {
		if m, err := s.st.LiveMembership(ctx, c.UserID, p.role.ID, store.ScopeGlobal, 0); err == nil {
			extra["membership_id"] = m.ID
		}
		s.set(ctx, c.ID, StateActive, "", extra)
		res.Activated++
		return
	}
	s.set(ctx, c.ID, StateRequested, "", extra)
	res.Requested++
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

// ─── revert ───────────────────────────────────────────────────────────────────

// RevertResult is what a revert pass undid.
type RevertResult struct {
	Cancelled int `json:"cancelled"`
	Revoked   int `json:"revoked"`
	Left      int `json:"left"` // claims whose membership the import did not create
	Errors    int `json:"errors"`
}

// RevertPreview lists everything the import did for one old role (or all):
// requests still pending and memberships it created — exactly the rows a
// Revert with the same scope would undo. Bounded like Revert itself.
func (s *Service) RevertPreview(ctx context.Context, opt RunOptions) ([]ClaimView, error) {
	where := []string{"c.state IN ($1, $2)", "c.request_id IS NOT NULL"}
	args := []any{StateRequested, StateActive}
	if opt.LegacyRole != "" {
		args = append(args, opt.LegacyRole)
		where = append(where, fmt.Sprintf("c.legacy_role = $%d", len(args)))
	}
	if len(opt.IDs) > 0 {
		args = append(args, opt.IDs)
		where = append(where, fmt.Sprintf("c.id = ANY($%d)", len(args)))
	}
	items, err := s.listClaims(ctx, strings.Join(where, " AND "), args, 2000)
	if err != nil {
		return nil, err
	}
	for i := range items {
		v := &items[i]
		if v.ParentMembershipID != 0 {
			v.PlacedUnder = s.uplineBrief(ctx, v.ParentMembershipID)
		} else if v.MembershipID != 0 {
			if m, err := s.st.GetMembership(ctx, v.MembershipID); err == nil && m.ParentID != 0 {
				v.PlacedUnder = s.uplineBrief(ctx, m.ParentID)
			}
		}
	}
	return items, nil
}

// Revert undoes placements the import made, scoped like a run: pending
// requests are cancelled, imported memberships revoked (their children move
// up to the upline). Memberships that existed before the import are left
// alone and said so.
func (s *Service) Revert(ctx context.Context, opt RunOptions, actorID int64) (RevertResult, error) {
	var res RevertResult
	if !s.mu.TryLock() {
		return res, httpx.E(409, "sweep_running", "A pass is already running; try again in a moment.")
	}
	defer s.mu.Unlock()

	where := []string{"c.state IN ($1, $2)"}
	args := []any{StateRequested, StateActive}
	if opt.LegacyRole != "" {
		args = append(args, opt.LegacyRole)
		where = append(where, fmt.Sprintf("c.legacy_role = $%d", len(args)))
	}
	if len(opt.IDs) > 0 {
		args = append(args, opt.IDs)
		where = append(where, fmt.Sprintf("c.id = ANY($%d)", len(args)))
	}
	rows, err := s.st.Pool().Query(ctx, `
		SELECT c.id, COALESCE(c.request_id, 0), c.state FROM legacy_role_claims c
		 WHERE `+strings.Join(where, " AND ")+` ORDER BY c.id DESC LIMIT 2000`, args...)
	if err != nil {
		return res, fmt.Errorf("select: %w", err)
	}
	type row struct {
		id, reqID int64
		state     int16
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		err := r.Scan(&x.id, &x.reqID, &x.state)
		return x, err
	})
	if err != nil {
		return res, fmt.Errorf("collect: %w", err)
	}
	for _, it := range items {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		if it.reqID == 0 {
			// Detected as already holding the role; nothing of ours to undo.
			s.set(ctx, it.id, StateSkipped, "Held this role before the import; left as is.", nil)
			res.Left++
			continue
		}
		err := s.roles.RevertLegacyPlacement(ctx, it.reqID, actorID)
		var he *httpx.Error
		if errors.As(err, &he) && (he.Code == "not_imported" || he.Code == "not_legacy") {
			s.set(ctx, it.id, StateSkipped, he.Message+" Left as is.", nil)
			res.Left++
			continue
		}
		if err != nil {
			res.Errors++
			_, _ = s.st.Pool().Exec(ctx, `UPDATE legacy_role_claims SET note = $2, updated_at = now() WHERE id = $1`, it.id, clip("revert: "+err.Error(), 300))
			continue
		}
		_, _ = s.st.Pool().Exec(ctx, `
			UPDATE legacy_role_claims
			   SET state = $2, note = $3, reverted_at = now(), generation = generation + 1, updated_at = now()
			 WHERE id = $1`,
			it.id, StateReverted, "Reverted by an operator. Retry to place again.")
		if it.state == StateActive {
			res.Revoked++
		} else {
			res.Cancelled++
		}
	}
	return res, nil
}

// ─── small writes ─────────────────────────────────────────────────────────────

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

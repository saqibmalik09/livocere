// Package roles is the organisation engine: role definitions, memberships in
// a tree (parent = another membership), pending-by-default requests with
// approval, transfers, revocations, blocks, referral codes, delegations and
// the audit trail behind all of it.
//
// Everything here is backend-authoritative. A handler only translates JSON;
// the service decides who may do what against the closure table, so a hidden
// button in a client is never the thing that protects an operation.
package roles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"xani.dev/identity/internal/authz"
	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/push"
	"xani.dev/identity/internal/refdata"
	"xani.dev/identity/internal/settings"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Deps are the engine's collaborators.
type Deps struct {
	Store    *store.Store
	Ref      *refdata.Cache
	Grants   *authz.Engine
	Settings *settings.Cache
	Hub      *live.Hub        // nil: no realtime fan-out
	Push     *push.Dispatcher // nil: no device push
	IDs      func() int64
}

// Service is the engine.
type Service struct {
	st       *store.Store
	ref      *refdata.Cache
	grants   *authz.Engine
	settings *settings.Cache
	hub      *live.Hub
	push     *push.Dispatcher
	ids      func() int64
}

// New wires the engine.
func New(d Deps) *Service {
	return &Service{
		st: d.Store, ref: d.Ref, grants: d.Grants, settings: d.Settings,
		hub: d.Hub, push: d.Push, ids: d.IDs,
	}
}

// Actor is the verified caller with resolved authority.
type Actor struct {
	UserID int64
	Grants *authz.Grants
}

// ─── errors ──────────────────────────────────────────────────────────────────

var (
	errForbidden = httpx.E(http.StatusForbidden, "forbidden", "You do not have permission to do that.")
	errNoRole    = httpx.E(http.StatusNotFound, "unknown_role", "That role does not exist.")
	errNoMember  = httpx.E(http.StatusNotFound, "unknown_membership", "That membership does not exist.")
	errNoRequest = httpx.E(http.StatusNotFound, "unknown_request", "That request does not exist.")
	errNoUser    = httpx.E(http.StatusNotFound, "user_not_found", "No such account.")
)

func wrap(op string, err error) error {
	var he *httpx.Error
	if errors.As(err, &he) {
		return err
	}
	if store.SchemaMissing(err) {
		return httpx.E(http.StatusServiceUnavailable, "schema_outdated",
			"Role engine tables are missing. Apply identity migrations (00046+) and retry.")
	}
	if store.ForeignKey(err) {
		return httpx.E(http.StatusUnprocessableEntity, "invalid_reference",
			"A referenced account, role or membership no longer exists.")
	}
	if c, ok := store.UniqueViolation(err); ok {
		switch c {
		case "memberships_live_key":
			return httpx.E(http.StatusConflict, "already_member", "This account already holds that role.")
		case "role_requests_open_key":
			return httpx.E(http.StatusConflict, "request_open", "There is already a pending request for this person and role.")
		case "memberships_code_key", "role_requests_code_key":
			return httpx.E(http.StatusConflict, "code_collision", "Could not allocate a unique code. Retry.")
		}
	}
	return fmt.Errorf("%s: %w", op, err)
}

// ─── coverage: may the actor exercise perm on this node? ─────────────────────

const wholeTree int16 = 64

// covers reports whether the actor holds slug with a reach that includes
// targetID. targetID 0 means "the top of the tree" — only platform reach.
// Order: explicit deny → platform → self → direct (1 hop) → descendants.
func (s *Service) covers(ctx context.Context, a Actor, slug string, targetID int64) (bool, error) {
	if a.Grants == nil {
		return false, nil
	}
	rs := a.Grants.ReachFor(slug)
	if rs.Platform {
		return true, nil
	}
	if targetID == 0 || rs.Empty() {
		return false, nil
	}
	for _, id := range rs.Self {
		if id == targetID {
			return true, nil
		}
	}
	// Self-reach also covers the node itself for direct/descendant holders.
	for _, id := range rs.Direct {
		if id == targetID {
			return true, nil
		}
	}
	for _, id := range rs.Descendants {
		if id == targetID {
			return true, nil
		}
	}
	if len(rs.Direct) > 0 {
		ok, err := s.st.IsAncestor(ctx, rs.Direct, targetID, 1)
		if err != nil || ok {
			return ok, err
		}
	}
	if len(rs.Descendants) > 0 {
		return s.st.IsAncestor(ctx, rs.Descendants, targetID, wholeTree)
	}
	return false, nil
}

// require is covers() that answers 403.
func (s *Service) require(ctx context.Context, a Actor, slug string, targetID int64) error {
	ok, err := s.covers(ctx, a, slug, targetID)
	if err != nil {
		return wrap("authorize", err)
	}
	if !ok {
		return errForbidden
	}
	return nil
}

// requestScope merges the actor's reach for the given permission slugs into
// one bucketed scope for request queries. Buckets mirror covers() exactly
// (self = the node, direct = one hop, descendants = whole subtree), so an
// inbox never lists a request the detail or decision call would then refuse.
func (s *Service) requestScope(a Actor, slugs ...string) store.RequestScope {
	var sc store.RequestScope
	if a.Grants == nil {
		return sc
	}
	for _, slug := range slugs {
		rs := a.Grants.ReachFor(slug)
		sc.Platform = sc.Platform || rs.Platform
		sc.SelfIDs = append(sc.SelfIDs, rs.Self...)
		sc.DirectIDs = append(sc.DirectIDs, rs.Direct...)
		sc.DescendantIDs = append(sc.DescendantIDs, rs.Descendants...)
	}
	return sc
}

// visibleRoots returns the membership ids that bound what the actor may list
// for slug, and whether the actor sees the whole platform. Used to build
// scoped queries server-side.
func (s *Service) visibleRoots(a Actor, slug string) (roots []int64, platform bool) {
	if a.Grants == nil {
		return nil, false
	}
	rs := a.Grants.ReachFor(slug)
	if rs.Platform {
		return nil, true
	}
	return rs.TreeRoots(), false
}

// ─── views ───────────────────────────────────────────────────────────────────

// RoleBrief is the compact role reference embedded in other views.
type RoleBrief struct {
	ID     int16  `json:"id"`
	UID    string `json:"uid"`
	Code   string `json:"code"`
	Slug   string `json:"slug"`
	Title  string `json:"title"`
	Status int16  `json:"status"`
}

func (s *Service) roleBrief(id int16) RoleBrief {
	r, ok := s.ref.RoleByID(id)
	if !ok {
		return RoleBrief{ID: id, Title: "Unknown role"}
	}
	return RoleBrief{ID: r.ID, UID: r.UID, Code: r.Code, Slug: r.Slug, Title: r.Title, Status: r.Status}
}

// MembershipView is a membership row with its role attached.
type MembershipView struct {
	store.MembershipRow
	Role RoleBrief `json:"role"`
}

func (s *Service) membershipView(r store.MembershipRow) MembershipView {
	return MembershipView{MembershipRow: r, Role: s.roleBrief(r.RoleID)}
}

func (s *Service) membershipViews(rows []store.MembershipRow) []MembershipView {
	out := make([]MembershipView, 0, len(rows))
	for _, r := range rows {
		out = append(out, s.membershipView(r))
	}
	return out
}

// MembershipBrief is the compact node reference embedded in requests.
type MembershipBrief struct {
	ID       int64     `json:"id,string"`
	Code     string    `json:"code"`
	UserID   int64     `json:"user_id,string"`
	Username string    `json:"username"`
	FullName string    `json:"full_name"`
	Role     RoleBrief `json:"role"`
	Status   int16     `json:"status"`
	// ReferralCode is this member's own code (what others join with).
	ReferralCode string `json:"referral_code,omitempty"`
}

func (s *Service) briefOf(row store.MembershipRow) MembershipBrief {
	return MembershipBrief{
		ID: row.ID, Code: row.Code, UserID: row.UserID, Username: row.Username, FullName: row.FullName,
		Role: s.roleBrief(row.RoleID), Status: row.Status, ReferralCode: row.ReferralCode,
	}
}

func (s *Service) membershipBrief(ctx context.Context, id int64) *MembershipBrief {
	if id == 0 {
		return nil
	}
	row, err := s.st.GetMembershipRow(ctx, id)
	if err != nil {
		return &MembershipBrief{ID: id}
	}
	b := s.briefOf(row)
	return &b
}

// ─── shared helpers ──────────────────────────────────────────────────────────

func (s *Service) activeUser(ctx context.Context, userID int64) (store.User, error) {
	u, err := s.st.GetUserByID(ctx, userID)
	if errors.Is(err, store.ErrNotFound) {
		return store.User{}, errNoUser
	}
	if err != nil {
		return store.User{}, wrap("user lookup", err)
	}
	if u.State != store.UserActive {
		return store.User{}, httpx.E(http.StatusUnprocessableEntity, "user_inactive", "That account is not active.")
	}
	return u, nil
}

func (s *Service) roleByRef(ref string) (store.Role, error) {
	r, ok := s.ref.RoleByRef(ref)
	if !ok {
		return store.Role{}, errNoRole
	}
	return r, nil
}

func (s *Service) requestTTL(role store.Role) *time.Time {
	hours := role.Policy.Approval.TTLHours
	if hours <= 0 {
		hours = s.settings.Int("roles.request_ttl_hours", 336)
	}
	if hours <= 0 {
		return nil
	}
	t := time.Now().Add(time.Duration(hours) * time.Hour)
	return &t
}

// placementAllowed is the parent–child policy: may a `role` membership sit
// directly under a `parentRole` membership (nil = top of the tree)? A role
// may report to any of its upline roles (declared parent + every role that
// lists it as a child), so one role can live in several lines of the tree.
// titleOf names roles for the message; nil falls back to ids.
func placementAllowed(role store.Role, parentRole *store.Role, titleOf func(int16) string) error {
	name := func(id int16) string {
		if titleOf != nil {
			if t := titleOf(id); t != "" {
				return t
			}
		}
		return fmt.Sprintf("role #%d", id)
	}
	uplines := func() string {
		names := make([]string, 0, len(role.UplineRoleIDs))
		for _, id := range role.UplineRoleIDs {
			names = append(names, name(id))
		}
		if role.ParentRoleID != nil && len(names) == 0 {
			names = append(names, name(*role.ParentRoleID))
		}
		return strings.Join(names, ", ")
	}
	if parentRole == nil {
		if role.ParentRoleID != nil {
			return httpx.E(http.StatusUnprocessableEntity, "upline_required",
				fmt.Sprintf("A %s must be placed under an upline (%s).", role.Title, uplines()))
		}
		return nil
	}
	if role.ID == parentRole.ID {
		if role.AllowSameRoleChild {
			return nil
		}
		return httpx.E(http.StatusUnprocessableEntity, "same_role_child_forbidden",
			fmt.Sprintf("A %s cannot report to another %s. Turn on “members may recruit the same role” on the %s role to allow it.",
				role.Title, role.Title, role.Title))
	}
	if role.ParentRoleID != nil && *role.ParentRoleID == parentRole.ID {
		return nil
	}
	for _, id := range role.UplineRoleIDs {
		if id == parentRole.ID {
			return nil
		}
	}
	for _, id := range parentRole.ReferralTargets {
		if id == role.ID {
			return nil
		}
	}
	msg := fmt.Sprintf("A %s cannot be placed under a %s.", role.Title, parentRole.Title)
	if allowed := uplines(); allowed != "" {
		msg += fmt.Sprintf(" A %s can report to: %s.", role.Title, allowed)
	}
	msg += fmt.Sprintf(" To allow this, add %s under “Reports to” on the %s role.", parentRole.Title, role.Title)
	return httpx.E(http.StatusUnprocessableEntity, "placement_forbidden", msg)
}

// roleTitle names a role for messages ("" when unknown).
func (s *Service) roleTitle(id int16) string {
	if r, ok := s.ref.RoleByID(id); ok {
		return r.Title
	}
	return ""
}

func (s *Service) parentRoleOf(ctx context.Context, parentID int64) (*store.Role, store.Membership, error) {
	if parentID == 0 {
		return nil, store.Membership{}, nil
	}
	parent, err := s.st.GetMembership(ctx, parentID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, store.Membership{}, httpx.E(http.StatusUnprocessableEntity, "unknown_upline", "That upline does not exist.")
	}
	if err != nil {
		return nil, store.Membership{}, wrap("parent lookup", err)
	}
	if parent.Status != store.MembershipActive {
		return nil, store.Membership{}, httpx.E(http.StatusUnprocessableEntity, "upline_inactive", "That upline is not active.")
	}
	role, ok := s.ref.RoleByID(parent.RoleID)
	if !ok {
		return nil, store.Membership{}, errNoRole
	}
	return &role, parent, nil
}

// nextCursor mirrors the store's page normalisation (default 50, max 100) so
// an omitted limit still yields a cursor when the page is full.
func nextCursor[T any](items []T, limit int, id func(T) int64) string {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if len(items) < limit {
		return ""
	}
	return fmt.Sprintf("%d", id(items[len(items)-1]))
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}

func containsID(xs []int64, x int64) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

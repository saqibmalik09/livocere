package roles

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// ─── reads ───────────────────────────────────────────────────────────────────

// GetMembership returns one node if the actor may see it: own membership, or
// memberships.view covering it.
func (s *Service) GetMembership(ctx context.Context, a Actor, id int64) (MembershipView, error) {
	row, err := s.st.GetMembershipRow(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return MembershipView{}, errNoMember
	}
	if err != nil {
		return MembershipView{}, wrap("membership", err)
	}
	if row.UserID != a.UserID {
		if err := s.require(ctx, a, "memberships.view", id); err != nil {
			return MembershipView{}, err
		}
	}
	return s.membershipView(row), nil
}

// GiftTotalsView sums what a member sent and received, for the upline's
// read-only view of a downline seat.
type GiftTotalsView struct {
	ReceivedCoins    int64 `json:"received_coins"`
	ReceivedDiamonds int64 `json:"received_diamonds"`
	ReceivedCount    int64 `json:"received_count"`
	SentCoins        int64 `json:"sent_coins"`
	SentCount        int64 `json:"sent_count"`
}

// WithdrawBrief is one withdrawal request as an upline may see it: amount,
// method and status — the payout account masked to its last digits.
type WithdrawBrief struct {
	ID        int64  `json:"id,string"`
	Diamonds  int64  `json:"diamonds"`
	Method    string `json:"method"`
	Account   string `json:"account"`
	Status    int16  `json:"status"`
	Note      string `json:"note,omitempty"`
	CreatedAt string `json:"created_at"`
	DecidedAt string `json:"decided_at,omitempty"`
}

// RechargeBrief is one coin recharge as an upline may see it: package,
// price, coins, method and status (no proof image, no account numbers).
type RechargeBrief struct {
	ID        int64  `json:"id,string"`
	Package   string `json:"package"`
	Currency  string `json:"currency"`
	Price     string `json:"price"`
	Coins     int64  `json:"coins"`
	Method    string `json:"method"`
	Status    int16  `json:"status"`
	Note      string `json:"note,omitempty"`
	CreatedAt string `json:"created_at"`
	DecidedAt string `json:"decided_at,omitempty"`
}

// MemberFinance is the money picture an upline may read for a downline
// member. Strictly read-only: nothing here can move a coin.
type MemberFinance struct {
	Membership    MembershipView       `json:"membership"`
	Gifts         GiftTotalsView       `json:"gifts"`
	Recharge      store.RechargeTotals `json:"recharge"`
	Recharges     []RechargeBrief      `json:"recharges"`
	Withdrawals   []WithdrawBrief      `json:"withdrawals"`
	Next          string               `json:"next_cursor"`
	RechargesNext string               `json:"recharges_next_cursor"`
}

// Finance returns gift totals and withdrawal history for one membership's
// holder. Same visibility as the membership itself (own seat, or
// memberships.view covering it), so an upline sees their chain and nothing
// beyond it.
func (s *Service) Finance(ctx context.Context, a Actor, id, beforeID, rechargeBeforeID int64) (MemberFinance, error) {
	row, err := s.st.GetMembershipRow(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return MemberFinance{}, errNoMember
	}
	if err != nil {
		return MemberFinance{}, wrap("membership", err)
	}
	if row.UserID != a.UserID {
		if err := s.require(ctx, a, "memberships.view", id); err != nil {
			return MemberFinance{}, err
		}
	}
	out := MemberFinance{Membership: s.membershipView(row), Withdrawals: []WithdrawBrief{}, Recharges: []RechargeBrief{}}
	totals, err := s.st.UserGiftTotals(ctx, row.UserID)
	if err != nil {
		return MemberFinance{}, wrap("gift totals", err)
	}
	out.Gifts = GiftTotalsView{
		ReceivedCoins: totals.ReceivedCoins, ReceivedDiamonds: totals.ReceivedDiamonds, ReceivedCount: totals.ReceivedCount,
		SentCoins: totals.SentCoins, SentCount: totals.SentCount,
	}
	const page = 20
	if out.Recharge, err = s.st.UserRechargeTotals(ctx, row.UserID); err != nil {
		return MemberFinance{}, wrap("recharge totals", err)
	}
	recharges, err := s.st.UserRecharges(ctx, row.UserID, rechargeBeforeID, page)
	if err != nil {
		return MemberFinance{}, wrap("recharges", err)
	}
	for _, r := range recharges {
		coins := r.Coins
		if r.Status == store.RechargeApproved {
			coins = r.CreditedCoins
		}
		b := RechargeBrief{
			ID: r.ID, Package: r.PackageTitle, Currency: r.Currency, Price: minorString(r.PriceMinor), Coins: coins,
			Method: r.MethodName, Status: r.Status, Note: r.Note, CreatedAt: r.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		}
		if r.DecidedAt != nil {
			b.DecidedAt = r.DecidedAt.UTC().Format("2006-01-02T15:04:05Z")
		}
		out.Recharges = append(out.Recharges, b)
	}
	if len(recharges) == page {
		out.RechargesNext = strconv.FormatInt(recharges[len(recharges)-1].ID, 10)
	}
	withdraws, err := s.st.UserWithdraws(ctx, row.UserID, beforeID, page)
	if err != nil {
		return MemberFinance{}, wrap("withdrawals", err)
	}
	for _, w := range withdraws {
		b := WithdrawBrief{
			ID: w.ID, Diamonds: w.Diamonds, Method: w.MethodName, Account: maskAccount(w.AccountNo),
			Status: w.Status, Note: w.Note, CreatedAt: w.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		}
		if w.DecidedAt != nil {
			b.DecidedAt = w.DecidedAt.UTC().Format("2006-01-02T15:04:05Z")
		}
		out.Withdrawals = append(out.Withdrawals, b)
	}
	if len(withdraws) == page {
		out.Next = strconv.FormatInt(withdraws[len(withdraws)-1].ID, 10)
	}
	return out, nil
}

// minorString renders minor units as a plain decimal ("1000.00").
func minorString(minor int64) string {
	frac := minor % 100
	s := strconv.FormatInt(minor/100, 10) + "."
	if frac < 10 {
		s += "0"
	}
	return s + strconv.FormatInt(frac, 10)
}

// maskAccount keeps only the tail of a payout account: the upline can match
// a request the member mentions without holding the full number.
func maskAccount(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= 4 {
		return "••••"
	}
	return "•••• " + s[len(s)-4:]
}

// MembershipListInput is the dashboard/app list filter.
type MembershipListInput struct {
	RoleRef string
	Status  int16
	Q       string
	Cursor  string
	Limit   int
}

// ListMemberships pages members inside whatever the actor may see.
func (s *Service) ListMemberships(ctx context.Context, a Actor, in MembershipListInput) ([]MembershipView, string, error) {
	roots, platform := s.visibleRoots(a, "memberships.view")
	if !platform && len(roots) == 0 {
		return nil, "", errForbidden
	}
	q := store.MembershipQuery{Status: in.Status, Q: in.Q, Limit: in.Limit, BeforeID: parseCursor(in.Cursor)}
	if !platform {
		q.AncestorIDs = roots
	}
	if refs := strings.TrimSpace(in.RoleRef); refs != "" {
		ids := make([]int16, 0, 4)
		for _, part := range strings.Split(refs, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			r, err := s.roleByRef(part)
			if err != nil {
				return nil, "", err
			}
			ids = append(ids, r.ID)
		}
		if len(ids) == 1 {
			q.RoleID = ids[0]
		} else if len(ids) > 1 {
			q.RoleIDs = ids
		}
	}
	rows, err := s.st.ListMemberships(ctx, q)
	if err != nil {
		return nil, "", wrap("list memberships", err)
	}
	views := s.membershipViews(rows)
	return views, nextCursor(views, q.Limit, func(v MembershipView) int64 { return v.ID }), nil
}

// DownlineInput pages a subtree.
type DownlineInput struct {
	Depth   int16 // 1 = direct children; 0 = whole tree
	RoleRef string
	Status  int16
	Q       string
	Cursor  string
	Limit   int
}

// Downline pages the tree under a membership. Direct children need
// hierarchy.view_direct covering the node — except the actor's own seat,
// which always may list its direct reports (Hosts and custom family roles
// often lack the hierarchy.* grant). Deeper levels need
// hierarchy.view_descendants; without it we fall back to direct-only.
func (s *Service) Downline(ctx context.Context, a Actor, id int64, in DownlineInput) ([]MembershipView, string, error) {
	m, err := s.st.GetMembership(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, "", errNoMember
	}
	if err != nil {
		return nil, "", wrap("membership", err)
	}
	depth := in.Depth
	if depth <= 0 {
		depth = wholeTree
	}
	own := m.UserID == a.UserID
	if depth > 1 {
		ok, err := s.covers(ctx, a, "hierarchy.view_descendants", id)
		if err != nil {
			return nil, "", wrap("authorize", err)
		}
		if !ok && own && a.Grants != nil && a.Grants.HasAny("hierarchy.view_descendants") {
			ok = true
		}
		if !ok {
			// Fall back to direct-only. Own seat always may see direct children;
			// anyone else still needs view_direct (or descendants) on the node.
			if !own {
				okDirect, err := s.covers(ctx, a, "hierarchy.view_direct", id)
				if err != nil {
					return nil, "", wrap("authorize", err)
				}
				if !okDirect {
					okDesc, err := s.covers(ctx, a, "hierarchy.view_descendants", id)
					if err != nil {
						return nil, "", wrap("authorize", err)
					}
					if !okDesc {
						return nil, "", errForbidden
					}
				}
			}
			depth = 1
		}
	} else if !own {
		ok, err := s.covers(ctx, a, "hierarchy.view_direct", id)
		if err != nil {
			return nil, "", wrap("authorize", err)
		}
		if !ok {
			ok, err = s.covers(ctx, a, "hierarchy.view_descendants", id)
			if err != nil {
				return nil, "", wrap("authorize", err)
			}
		}
		if !ok {
			return nil, "", errForbidden
		}
	}
	q := store.DownlineQuery{AncestorID: id, MaxDepth: depth, Status: in.Status, Q: in.Q, Limit: in.Limit, BeforeID: parseCursor(in.Cursor)}
	if strings.TrimSpace(in.RoleRef) != "" {
		r, err := s.roleByRef(in.RoleRef)
		if err != nil {
			return nil, "", err
		}
		q.RoleID = r.ID
	}
	rows, err := s.st.ListDownline(ctx, q)
	if err != nil {
		return nil, "", wrap("downline", err)
	}
	views := s.membershipViews(rows)
	return views, nextCursor(views, q.Limit, func(v MembershipView) int64 { return v.ID }), nil
}

// Upline returns the ancestor chain of a membership (nearest first). Own
// membership: needs hierarchy.view_upline anywhere; others: memberships.view
// covering the node.
func (s *Service) Upline(ctx context.Context, a Actor, id int64) ([]MembershipView, error) {
	m, err := s.st.GetMembership(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, errNoMember
	}
	if err != nil {
		return nil, wrap("membership", err)
	}
	if m.UserID == a.UserID {
		if !a.Grants.HasAny("hierarchy.view_upline") && !a.Grants.HasAny("memberships.view") {
			return nil, errForbidden
		}
	} else if err := s.require(ctx, a, "memberships.view", id); err != nil {
		return nil, err
	}
	rows, err := s.st.ListUpline(ctx, id)
	if err != nil {
		return nil, wrap("upline", err)
	}
	return s.membershipViews(rows), nil
}

// SummaryRow is one line of a downline summary.
type SummaryRow struct {
	Role   RoleBrief `json:"role"`
	Status int16     `json:"status"`
	Count  int64     `json:"count"`
}

// Summary counts the subtree by role and status in one query.
// Own seats always get at least a direct-depth summary (same rule as Downline).
func (s *Service) Summary(ctx context.Context, a Actor, id int64) ([]SummaryRow, error) {
	m, err := s.st.GetMembership(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, errNoMember
	}
	if err != nil {
		return nil, wrap("membership", err)
	}
	depth := wholeTree
	own := m.UserID == a.UserID
	ok, err := s.covers(ctx, a, "hierarchy.view_descendants", id)
	if err != nil {
		return nil, wrap("authorize", err)
	}
	if !ok && own && a.Grants != nil && a.Grants.HasAny("hierarchy.view_descendants") {
		ok = true
	}
	if !ok {
		if !own {
			okDirect, err := s.covers(ctx, a, "hierarchy.view_direct", id)
			if err != nil {
				return nil, wrap("authorize", err)
			}
			if !okDirect {
				return nil, errForbidden
			}
		}
		depth = 1
	}
	counts, err := s.st.DownlineSummary(ctx, id, depth)
	if err != nil {
		return nil, wrap("summary", err)
	}
	out := make([]SummaryRow, 0, len(counts))
	for _, c := range counts {
		out = append(out, SummaryRow{Role: s.roleBrief(c.RoleID), Status: c.Status, Count: c.Count})
	}
	return out, nil
}

// RevenueRow is one role's gifting + live-reward earnings in the window.
type RevenueRow struct {
	Role           RoleBrief `json:"role"`
	GiftDiamonds   int64     `json:"gift_diamonds"`
	RewardDiamonds int64     `json:"reward_diamonds"`
}

// RevenueView is the downline-revenue panel: the window it covers, one row per
// role below the seat, and the grand totals. Commission is NOT here — that is
// the account's /v1/me/commission overview, already role-gated.
type RevenueView struct {
	From           string       `json:"from"`
	To             string       `json:"to"`
	Rows           []RevenueRow `json:"items"`
	TotalGift      int64        `json:"total_gift_diamonds"`
	TotalReward    int64        `json:"total_reward_diamonds"`
}

// Revenue sums the subtree's gifting received and live-reward earned for the
// current calendar month (UTC), per role. Same visibility rule as Summary: own
// seat or a hierarchy.view_* grant covering it; without descendants reach it
// falls back to direct-only, so a number is always a number the caller may see.
func (s *Service) Revenue(ctx context.Context, a Actor, id int64) (RevenueView, error) {
	m, err := s.st.GetMembership(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return RevenueView{}, errNoMember
	}
	if err != nil {
		return RevenueView{}, wrap("membership", err)
	}
	depth := wholeTree
	own := m.UserID == a.UserID
	ok, err := s.covers(ctx, a, "hierarchy.view_descendants", id)
	if err != nil {
		return RevenueView{}, wrap("authorize", err)
	}
	if !ok && own && a.Grants != nil && a.Grants.HasAny("hierarchy.view_descendants") {
		ok = true
	}
	if !ok {
		if !own {
			okDirect, err := s.covers(ctx, a, "hierarchy.view_direct", id)
			if err != nil {
				return RevenueView{}, wrap("authorize", err)
			}
			if !okDirect {
				return RevenueView{}, errForbidden
			}
		}
		depth = 1
	}
	now := time.Now().UTC()
	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	to := now.Format("2006-01-02")
	rows, err := s.st.DownlineRevenue(ctx, id, depth, from, to)
	if err != nil {
		return RevenueView{}, wrap("revenue", err)
	}
	out := RevenueView{From: from, To: to, Rows: make([]RevenueRow, 0, len(rows))}
	for _, r := range rows {
		out.Rows = append(out.Rows, RevenueRow{Role: s.roleBrief(r.RoleID), GiftDiamonds: r.GiftDiamonds, RewardDiamonds: r.RewardDiamonds})
		out.TotalGift += r.GiftDiamonds
		out.TotalReward += r.RewardDiamonds
	}
	return out, nil
}

// UserOrganisation is the admin "check this person's upline" view: every
// membership the person holds and, for each, its chain up to the root.
type UserOrganisation struct {
	User        store.UserBrief             `json:"user"`
	Memberships []MembershipView            `json:"memberships"`
	Uplines     map[string][]MembershipView `json:"uplines"` // membership id → chain
}

// UserOrganisation resolves everything about one person's placement. The
// actor needs memberships.view covering at least one of the memberships (or
// platform), and only the covered ones are returned.
func (s *Service) UserOrganisation(ctx context.Context, a Actor, userID int64) (UserOrganisation, error) {
	brief, err := s.st.GetUserBrief(ctx, userID)
	if errors.Is(err, store.ErrNotFound) {
		return UserOrganisation{}, errNoUser
	}
	if err != nil {
		return UserOrganisation{}, wrap("user", err)
	}
	rows, err := s.st.ListUserMemberships(ctx, userID, false)
	if err != nil {
		return UserOrganisation{}, wrap("memberships", err)
	}
	out := UserOrganisation{User: brief, Memberships: make([]MembershipView, 0, len(rows)), Uplines: map[string][]MembershipView{}}
	own := userID == a.UserID
	for _, r := range rows {
		visible := own
		if !visible {
			visible, err = s.covers(ctx, a, "memberships.view", r.ID)
			if err != nil {
				return UserOrganisation{}, wrap("authorize", err)
			}
		}
		if !visible {
			continue
		}
		out.Memberships = append(out.Memberships, s.membershipView(r))
		if r.ParentID != 0 {
			chain, err := s.st.ListUpline(ctx, r.ID)
			if err != nil {
				return UserOrganisation{}, wrap("upline", err)
			}
			out.Uplines[strconv.FormatInt(r.ID, 10)] = s.membershipViews(chain)
		}
	}
	if len(out.Memberships) == 0 && !own && len(rows) > 0 {
		return UserOrganisation{}, errForbidden
	}
	return out, nil
}

// MyMemberships lists the caller's own memberships (live + ended).
func (s *Service) MyMemberships(ctx context.Context, userID int64) ([]MembershipView, error) {
	rows, err := s.st.ListUserMemberships(ctx, userID, false)
	if err != nil {
		return nil, wrap("memberships", err)
	}
	return s.membershipViews(rows), nil
}

// RoleMembers lists live holders of a role inside what the actor may see.
func (s *Service) RoleMembers(ctx context.Context, a Actor, ref, q, cursor string, limit int) ([]MembershipView, string, error) {
	r, err := s.roleByRef(ref)
	if err != nil {
		return nil, "", err
	}
	return s.ListMemberships(ctx, a, MembershipListInput{RoleRef: strconv.Itoa(int(r.ID)), Q: q, Cursor: cursor, Limit: limit})
}

// ─── direct state changes (no request; audited) ──────────────────────────────

// Suspend pauses a membership: it stops granting anything, keeps its place in
// the tree, and can be reactivated. Needs memberships.suspend covering it.
func (s *Service) Suspend(ctx context.Context, a Actor, id int64, reason string) (MembershipView, error) {
	return s.transition(ctx, a, id, "memberships.suspend", []int16{store.MembershipActive}, store.MembershipSuspended,
		"membership.suspend", reason, "Your role was suspended", "Your %s membership is paused. Contact your upline for details.")
}

// Reactivate restores a suspended membership.
func (s *Service) Reactivate(ctx context.Context, a Actor, id int64, reason string) (MembershipView, error) {
	return s.transition(ctx, a, id, "memberships.suspend", []int16{store.MembershipSuspended}, store.MembershipActive,
		"membership.reactivate", reason, "Your role is active again", "Your %s membership has been reactivated.")
}

// Block ends a membership and bars the person from re-applying to that role
// until unblocked. Needs memberships.block covering it.
func (s *Service) Block(ctx context.Context, a Actor, id int64, reason string) (MembershipView, error) {
	return s.transition(ctx, a, id, "memberships.block", []int16{store.MembershipActive, store.MembershipSuspended, store.MembershipRevoked}, store.MembershipBlocked,
		"membership.block", reason, "Your role was removed", "Your %s membership has been blocked.")
}

// Unblock lifts a block (the membership stays ended; the person may apply again).
func (s *Service) Unblock(ctx context.Context, a Actor, id int64, reason string) (MembershipView, error) {
	return s.transition(ctx, a, id, "memberships.block", []int16{store.MembershipBlocked}, store.MembershipRevoked,
		"membership.unblock", reason, "You may apply again", "The block on your %s membership was lifted.")
}

func (s *Service) transition(ctx context.Context, a Actor, id int64, perm string, from []int16, to int16, action, reason, title, bodyFmt string) (MembershipView, error) {
	m, err := s.st.GetMembership(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return MembershipView{}, errNoMember
	}
	if err != nil {
		return MembershipView{}, wrap("membership", err)
	}
	if m.UserID == a.UserID && !a.Grants.Platform(perm) {
		return MembershipView{}, httpx.E(http.StatusForbidden, "self_action", "You cannot do that to your own membership.")
	}
	// You act on your downline: the node must sit inside a subtree where the
	// actor holds perm (or the actor holds it platform-wide).
	if err := s.require(ctx, a, perm, m.ID); err != nil {
		return MembershipView{}, err
	}
	reason = strings.TrimSpace(reason)
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return MembershipView{}, wrap("begin", err)
	}
	defer tx.Rollback(ctx)
	after, err := s.st.SetMembershipStatusTx(ctx, tx, id, from, to, reason)
	if errors.Is(err, store.ErrNotFound) {
		return MembershipView{}, httpx.E(http.StatusConflict, "invalid_transition", "That membership is not in a state that allows this.")
	}
	if err != nil {
		return MembershipView{}, wrap(action, err)
	}
	if err := s.audit(ctx, tx, a.UserID, m.UserID, action, store.AuditMembership, id, 0, m, after); err != nil {
		return MembershipView{}, wrap("audit", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return MembershipView{}, wrap("commit", err)
	}
	s.grants.Invalidate(m.UserID)
	role := s.roleBrief(m.RoleID)
	body := fmt.Sprintf(bodyFmt, role.Title)
	if reason != "" {
		body += " Reason: " + reason
	}
	s.notify(ctx, m.UserID, NoticeRoleChange, title, body, 0)
	row, err := s.st.GetMembershipRow(ctx, id)
	if err != nil {
		return MembershipView{}, wrap("reload", err)
	}
	return s.membershipView(row), nil
}

// ─── referral codes ──────────────────────────────────────────────────────────

// randomCode mints a numeric code (digits only, never a leading zero) of the
// configured length, from crypto/rand with rejection sampling so every digit
// is uniform.
func (s *Service) randomCode(length int) (string, error) {
	if length < 1 {
		length = 1
	}
	buf := make([]byte, 0, length)
	one := make([]byte, 1)
	for len(buf) < length {
		if _, err := rand.Read(one); err != nil {
			return "", err
		}
		if one[0] >= 250 { // 250..255 would bias 0..5
			continue
		}
		d := one[0] % 10
		if len(buf) == 0 && d == 0 {
			continue
		}
		buf = append(buf, '0'+d)
	}
	return string(buf), nil
}

// canRecruit reports whether a role's holders may issue referral codes.
func canRecruit(r store.Role) bool { return len(r.ReferralTargets) > 0 || r.AllowSameRoleChild }

// EnsureReferralCode creates (once) the code bound to an active membership.
func (s *Service) EnsureReferralCode(ctx context.Context, m store.Membership) (store.ReferralCode, error) {
	if existing, err := s.st.ReferralCodeByMembership(ctx, m.ID); err == nil {
		return existing, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return store.ReferralCode{}, err
	}
	// A code for (user, role) issued before memberships existed is re-bound.
	if legacy, err := s.st.GetReferralCode(ctx, m.UserID, m.RoleID); err == nil && legacy.MembershipID == 0 {
		tx, err := s.st.Begin(ctx)
		if err != nil {
			return store.ReferralCode{}, err
		}
		defer tx.Rollback(ctx)
		c, err := s.st.AttachReferralCodeTx(ctx, tx, legacy.ID, m.UserID, m.RoleID, m.ID, legacy.Code)
		if err != nil {
			return store.ReferralCode{}, err
		}
		return c, tx.Commit(ctx)
	}
	length := s.settings.ReferralCodeLength()
	for attempt := 0; attempt < 12; attempt++ {
		code, err := s.randomCode(length)
		if err != nil {
			return store.ReferralCode{}, err
		}
		exists, err := s.st.ReferralCodeExists(ctx, code)
		if err != nil {
			return store.ReferralCode{}, err
		}
		if exists {
			continue
		}
		tx, err := s.st.Begin(ctx)
		if err != nil {
			return store.ReferralCode{}, err
		}
		c, err := s.st.AttachReferralCodeTx(ctx, tx, s.ids(), m.UserID, m.RoleID, m.ID, code)
		if err != nil {
			tx.Rollback(ctx)
			if _, dup := store.UniqueViolation(err); dup {
				continue
			}
			return store.ReferralCode{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return store.ReferralCode{}, err
		}
		return c, nil
	}
	return store.ReferralCode{}, errors.New("could not allocate a unique referral code")
}

// JoinLink is a role-specific application URL for a referral code
// ({webBase}/join/{code}/{roleSlug}). URL is empty when the product has no
// public website configured (APP_WEB_URL / branding).
type JoinLink struct {
	Role RoleBrief `json:"role"`
	URL  string    `json:"url"`
}

// ReferralCodeView is a code with the roles it can onboard and ready-to-share links.
type ReferralCodeView struct {
	Code         string      `json:"code"`
	MembershipID int64       `json:"membership_id,string"`
	Role         RoleBrief   `json:"role"`
	TargetRoles  []RoleBrief `json:"target_roles"`
	JoinLinks    []JoinLink  `json:"join_links"`
}

// MyReferralCodes ensures one code per active recruiting membership.
// webBase is the public site (branding / APP_WEB_URL); empty yields codes without URLs.
func (s *Service) MyReferralCodes(ctx context.Context, userID int64, webBase string) ([]ReferralCodeView, error) {
	rows, err := s.st.ListUserMemberships(ctx, userID, true)
	if err != nil {
		return nil, wrap("memberships", err)
	}
	base := strings.TrimRight(strings.TrimSpace(webBase), "/")
	out := make([]ReferralCodeView, 0, len(rows))
	for _, r := range rows {
		if r.Status != store.MembershipActive {
			continue
		}
		role, ok := s.ref.RoleByID(r.RoleID)
		if !ok || role.Status != store.RoleActive || !canRecruit(role) {
			continue
		}
		c, err := s.EnsureReferralCode(ctx, r.Membership)
		if err != nil {
			return nil, wrap("referral code", err)
		}
		targets := s.targetRoles(role)
		links := make([]JoinLink, 0, len(targets))
		for _, t := range targets {
			url := ""
			if base != "" && t.Slug != "" {
				url = base + "/join/" + c.Code + "/" + t.Slug
			}
			links = append(links, JoinLink{Role: t, URL: url})
		}
		out = append(out, ReferralCodeView{
			Code: c.Code, MembershipID: r.ID, Role: s.roleBrief(role.ID),
			TargetRoles: targets, JoinLinks: links,
		})
	}
	return out, nil
}

func (s *Service) targetRoles(owner store.Role) []RoleBrief {
	out := make([]RoleBrief, 0, len(owner.ReferralTargets)+1)
	for _, id := range owner.ReferralTargets {
		if r, ok := s.ref.RoleByID(id); ok && r.Status == store.RoleActive && r.Policy.Recruitment.ReferralApply {
			out = append(out, s.roleBrief(id))
		}
	}
	if owner.AllowSameRoleChild && owner.Policy.Recruitment.ReferralApply {
		out = append(out, s.roleBrief(owner.ID))
	}
	return out
}

// CodeInfo is what the app shows before someone applies with a code.
type CodeInfo struct {
	Code        string          `json:"code"`
	Owner       store.UserBrief `json:"owner"`
	Membership  MembershipBrief `json:"membership"`
	TargetRoles []RoleBrief     `json:"target_roles"`
}

// LookupCode resolves a referral code to its owner and the roles it opens.
func (s *Service) LookupCode(ctx context.Context, code string) (CodeInfo, error) {
	rc, err := s.st.FindReferralCode(ctx, code)
	if errors.Is(err, store.ErrNotFound) || (err == nil && rc.MembershipID == 0) {
		return CodeInfo{}, httpx.E(http.StatusNotFound, "unknown_code", "That referral code is not valid.")
	}
	if err != nil {
		return CodeInfo{}, wrap("code", err)
	}
	m, err := s.st.GetMembershipRow(ctx, rc.MembershipID)
	if err != nil {
		return CodeInfo{}, httpx.E(http.StatusNotFound, "unknown_code", "That referral code is not valid.")
	}
	if m.Status != store.MembershipActive {
		return CodeInfo{}, httpx.E(http.StatusConflict, "code_inactive", "That referral code belongs to an inactive membership.")
	}
	owner, err := s.st.GetUserBrief(ctx, m.UserID)
	if err != nil {
		return CodeInfo{}, wrap("owner", err)
	}
	role, ok := s.ref.RoleByID(m.RoleID)
	if !ok {
		return CodeInfo{}, errNoRole
	}
	return CodeInfo{
		Code: rc.Code, Owner: owner, Membership: s.briefOf(m), TargetRoles: s.targetRoles(role),
	}, nil
}

// PublicJoinInfo is the unauthenticated landing payload for a shared
// application link: enough to render the role's form, nothing sensitive.
type PublicJoinInfo struct {
	Code   string           `json:"code"`
	Role   RoleBrief        `json:"role"`
	Owner  PublicJoinOwner  `json:"owner"`
	Fields store.FormFields `json:"fields"`
}

// PublicJoinOwner is the upline as a candidate may see them on a join link.
type PublicJoinOwner struct {
	FullName string `json:"full_name"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

// PublicJoin resolves /join/{code}/{role} for the web and the app deep link.
// The role must be one the code actually opens; draft/inactive roles refuse.
func (s *Service) PublicJoin(ctx context.Context, code, roleRef string) (PublicJoinInfo, error) {
	info, err := s.LookupCode(ctx, code)
	if err != nil {
		return PublicJoinInfo{}, err
	}
	ref := strings.TrimSpace(roleRef)
	if ref == "" && len(info.TargetRoles) == 1 {
		ref = info.TargetRoles[0].Slug
	}
	if ref == "" {
		return PublicJoinInfo{}, httpx.E(http.StatusBadRequest, "role_required", "This link needs a role. Ask for a role-specific invite.")
	}
	role, err := s.roleByRef(ref)
	if err != nil {
		return PublicJoinInfo{}, err
	}
	allowed := false
	for _, t := range info.TargetRoles {
		if t.ID == role.ID {
			allowed = true
			break
		}
	}
	if !allowed {
		return PublicJoinInfo{}, httpx.E(http.StatusUnprocessableEntity, "code_role_mismatch",
			"That invite does not open this role.")
	}
	if role.Status != store.RoleActive || !role.Policy.Recruitment.ReferralApply {
		return PublicJoinInfo{}, httpx.E(http.StatusConflict, "role_inactive", "That role is not accepting applications right now.")
	}
	fields := role.Form
	if fields == nil {
		fields = store.FormFields{}
	}
	return PublicJoinInfo{
		Code:   info.Code,
		Role:   s.roleBrief(role.ID),
		Owner:  PublicJoinOwner{FullName: info.Owner.FullName, Username: info.Owner.Username, Role: info.Membership.Role.Title},
		Fields: fields,
	}, nil
}

func parseCursor(c string) int64 {
	c = strings.TrimSpace(c)
	if c == "" {
		return 0
	}
	n, err := strconv.ParseInt(c, 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

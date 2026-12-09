package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/gifting"
	gstore "xani.dev/identity/internal/gifting/store"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Gifting engine routes. User-facing reads are projections (bounded sums +
// keyset pages); admin routes are the policy builder, catalog tree, records
// and health. Every list is paged; every range is clipped server-side.

const (
	permGiftView    = "gift.view"
	permGiftManage  = "gift.manage"
	permGiftReverse = "gift.reverse"
	permGiftRepair  = "gift.repair"
)

func (h *handlers) giftingOr503(w http.ResponseWriter) bool {
	if h.gifting == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "gifting_unavailable", "Gifting is not available right now."))
		return false
	}
	return true
}

func giftingErr(w http.ResponseWriter, err error) {
	var denied *gifting.Denied
	switch {
	case errors.As(err, &denied):
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "gift_"+denied.Code, denied.Text))
	case errors.Is(err, gstore.ErrNotFound):
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Not found."))
	case errors.Is(err, gstore.ErrConflict):
		httpx.WriteError(w, httpx.E(http.StatusConflict, "conflict", "That change conflicts with the current state."))
	case errors.Is(err, gifting.ErrGiftUnavailable):
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "gift_unavailable", "That gift is not available right now."))
	default:
		httpx.WriteError(w, err)
	}
}

// ─── user: catalog ───────────────────────────────────────────────────────────

// giftingCatalog: GET /v1/gifting/catalog?room_id=&receiver_id=
// The category tree with every gift's lock state for this sender → receiver.
func (h *handlers) giftingCatalog(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.giftingOr503(w) {
		return
	}
	tree, err := h.live.GiftCatalogFor(r.Context(), p.UserID, queryID(r, "room_id"), queryID(r, "receiver_id"))
	if err != nil {
		giftingErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", tree)
}

// giftingVocab: GET /v1/gifting/vocab — every code with its English text.
func (h *handlers) giftingVocab(w http.ResponseWriter, _ *http.Request, _ principal) {
	httpx.WriteJSON(w, http.StatusOK, "OK", gifting.Vocab())
}

// ─── user: statements ────────────────────────────────────────────────────────

// canSeeReceiving enforces gift.receiving_visibility: everyone · followers ·
// self. Admins with gift.view always may. Fails closed on a read error.
func (h *handlers) canSeeReceiving(r *http.Request, p principal, target int64) bool {
	if target == p.UserID || p.Grants.CanSlug(permGiftView, store.ScopeGlobal, 0) {
		return true
	}
	switch h.settings.String(gifting.KeyReceivingVisibility, "everyone") {
	case "self":
		return false
	case "followers":
		flags, err := h.store.FollowingFlags(r.Context(), p.UserID, []int64{target})
		return err == nil && flags[target]
	}
	return true
}

func (h *handlers) periodOf(r *http.Request) gifting.Period {
	q := r.URL.Query()
	return h.gifting.ResolvePeriod(q.Get("period"), q.Get("from"), q.Get("to"))
}

func (h *handlers) giftingStatement(w http.ResponseWriter, r *http.Request, p principal, target int64, dir int16) {
	if !h.giftingOr503(w) {
		return
	}
	if dir == gifting.DirReceived && !h.canSeeReceiving(r, p, target) {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "gifting_private", "This person's gifting is private."))
		return
	}
	if dir == gifting.DirSent && target != p.UserID && !p.Grants.CanSlug(permGiftView, store.ScopeGlobal, 0) {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "gifting_private", "Only you can see what you sent."))
		return
	}
	q := r.URL.Query()
	var st gifting.Statement
	var err error
	if dir == gifting.DirReceived {
		st, err = h.gifting.Received(r.Context(), target, h.periodOf(r), queryID(r, "room_id"), q.Get("sort"), q.Get("cursor"), atoi(q.Get("limit")))
	} else {
		st, err = h.gifting.Sent(r.Context(), target, h.periodOf(r), queryID(r, "room_id"), q.Get("sort"), q.Get("cursor"), atoi(q.Get("limit")))
	}
	if err != nil {
		giftingErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", st)
}

// userGiftingReceived: GET /v1/users/{id}/gifting/received?period=live|today|week|month|range&from&to&room_id&sort=top|latest&cursor&limit
func (h *handlers) userGiftingReceived(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.giftingStatement(w, r, p, id, gifting.DirReceived)
}

// userGiftingSent: GET /v1/users/{id}/gifting/sent
func (h *handlers) userGiftingSent(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.giftingStatement(w, r, p, id, gifting.DirSent)
}

// myGiftingReceived / myGiftingSent: aliases on the signed-in account.
func (h *handlers) myGiftingReceived(w http.ResponseWriter, r *http.Request, p principal) {
	h.giftingStatement(w, r, p, p.UserID, gifting.DirReceived)
}

func (h *handlers) myGiftingSent(w http.ResponseWriter, r *http.Request, p principal) {
	h.giftingStatement(w, r, p, p.UserID, gifting.DirSent)
}

func (h *handlers) giftingSummary(w http.ResponseWriter, r *http.Request, p principal, target int64) {
	if !h.giftingOr503(w) {
		return
	}
	if !h.canSeeReceiving(r, p, target) {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "gifting_private", "This person's gifting is private."))
		return
	}
	s, err := h.gifting.UserSummary(r.Context(), target)
	if err != nil {
		giftingErr(w, err)
		return
	}
	if target != p.UserID && !p.Grants.CanSlug(permGiftView, store.ScopeGlobal, 0) {
		// Others see what the person received, not what they spent.
		s.SentToday, s.SentWeek, s.SentMonth = gstore.Totals{}, gstore.Totals{}, gstore.Totals{}
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", s)
}

// userGiftingSummary: GET /v1/users/{id}/gifting/summary
func (h *handlers) userGiftingSummary(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.giftingSummary(w, r, p, id)
}

// myGiftingSummary: GET /v1/me/gifting/summary
func (h *handlers) myGiftingSummary(w http.ResponseWriter, r *http.Request, p principal) {
	h.giftingSummary(w, r, p, p.UserID)
}

// userGiftingSeries: GET /v1/users/{id}/gifting/series?dir=received|sent&period…
func (h *handlers) userGiftingSeries(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.giftingOr503(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	dir := gifting.DirReceived
	if r.URL.Query().Get("dir") == "sent" {
		dir = gifting.DirSent
		if id != p.UserID && !p.Grants.CanSlug(permGiftView, store.ScopeGlobal, 0) {
			httpx.WriteError(w, httpx.E(http.StatusForbidden, "gifting_private", "Only you can see what you sent."))
			return
		}
	} else if !h.canSeeReceiving(r, p, id) {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "gifting_private", "This person's gifting is private."))
		return
	}
	rows, err := h.gifting.Series(r.Context(), id, dir, h.periodOf(r))
	if err != nil {
		giftingErr(w, err)
		return
	}
	httpx.WriteList(w, "OK", rows, "")
}

// userGiftingPeer: GET /v1/users/{id}/gifting/peers/{peer}?dir=&period… —
// what one counterpart sent (or received), gift by gift.
func (h *handlers) userGiftingPeer(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.giftingOr503(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	peer, err := strconv.ParseInt(r.PathValue("peer"), 10, 64)
	if err != nil || peer <= 0 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_id", "Invalid id."))
		return
	}
	dir := gifting.DirReceived
	if r.URL.Query().Get("dir") == "sent" {
		dir = gifting.DirSent
	}
	if dir == gifting.DirReceived && !h.canSeeReceiving(r, p, id) || dir == gifting.DirSent && id != p.UserID && !p.Grants.CanSlug(permGiftView, store.ScopeGlobal, 0) {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "gifting_private", "This person's gifting is private."))
		return
	}
	rows, err := h.gifting.PeerBreakdown(r.Context(), id, dir, peer, h.periodOf(r))
	if err != nil {
		giftingErr(w, err)
		return
	}
	httpx.WriteList(w, "OK", rows, "")
}

// myGiftingShares: GET /v1/me/gifting/shares — what I earned from others'
// gifts as an upline (settled and pending), newest first.
func (h *handlers) myGiftingShares(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.giftingOr503(w) {
		return
	}
	q := r.URL.Query()
	rows, next, err := h.gifting.Shares(r.Context(), p.UserID, h.periodOf(r), q.Get("cursor"), atoi(q.Get("limit")))
	if err != nil {
		giftingErr(w, err)
		return
	}
	httpx.WriteList(w, "OK", rows, next)
}

// giftingDetail: GET /v1/gifting/gifts/{id} — one gift with its money
// trail. The sender, the receiver, anyone paid from it, or gift.view.
func (h *handlers) giftingDetail(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.giftingOr503(w) {
		return
	}
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	d, err := h.gifting.GiftDetail(r.Context(), id)
	if err != nil {
		giftingErr(w, err)
		return
	}
	if !p.Grants.CanSlug(permGiftView, store.ScopeGlobal, 0) {
		party := d.Fact.SenderID == p.UserID || d.Fact.ReceiverID == p.UserID
		for _, a := range d.Allocations {
			if a.BeneficiaryID == p.UserID {
				party = true
			}
		}
		if !party {
			httpx.WriteError(w, httpx.E(http.StatusForbidden, "forbidden", "You are not part of this gift."))
			return
		}
		// Non-admins see their own rows only; the rest of the trail is private.
		own := d.Allocations[:0]
		for _, a := range d.Allocations {
			if a.BeneficiaryID == p.UserID || a.Target == gifting.TargetReceiver && d.Fact.SenderID == p.UserID {
				own = append(own, a)
			}
		}
		d.Allocations = own
		d.Participants = nil
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", d)
}

// ─── admin: policies ─────────────────────────────────────────────────────────

// adminGiftPolicies: GET /v1/admin/gifting/policies?kind=&scope_kind=&scope_id=&status=&q=
func (h *handlers) adminGiftPolicies(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.giftingOr503(w) {
		return
	}
	q := r.URL.Query()
	rows, err := h.gstore.ListPolicies(r.Context(), gstore.PolicyFilter{
		Kind: q.Get("kind"), ScopeKind: q.Get("scope_kind"), ScopeID: queryID(r, "scope_id"), Status: q.Get("status"), Q: q.Get("q"), Limit: atoi(q.Get("limit")),
	})
	if err != nil {
		giftingErr(w, err)
		return
	}
	httpx.WriteList(w, "OK", rows, "")
}

type policyBodyReq struct {
	Kind        string          `json:"kind"`
	ScopeKind   string          `json:"scope_kind"`
	ScopeID     string          `json:"scope_id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Priority    int             `json:"priority"`
	Body        json.RawMessage `json:"body"`
	Activation  string          `json:"activation"`
}

func (h *handlers) validatePolicyReq(req *policyBodyReq, requireMeta bool) (summary string, err error) {
	req.Kind = strings.TrimSpace(req.Kind)
	if req.Kind != gifting.KindEligibility && req.Kind != gifting.KindDistribution && req.Kind != gifting.KindRandomReward {
		return "", httpx.E(http.StatusBadRequest, "invalid_kind", "kind must be eligibility, distribution or random_reward.")
	}
	if requireMeta {
		req.ScopeKind = strings.TrimSpace(req.ScopeKind)
		if req.ScopeKind == "" {
			req.ScopeKind = gifting.ScopeGlobal
		}
		if req.ScopeKind != gifting.ScopeGlobal && req.ScopeKind != gifting.ScopeCategory && req.ScopeKind != gifting.ScopeGift && req.ScopeKind != gifting.ScopeCategoryExcept {
			return "", httpx.E(http.StatusBadRequest, "invalid_scope", "scope_kind must be global, category, gift or category_except.")
		}
		if req.ScopeKind == gifting.ScopeCategoryExcept && req.Kind != gifting.KindDistribution {
			return "", httpx.E(http.StatusBadRequest, "invalid_scope", `"Everywhere except one category" is only for "where the value goes" policies; who-can-send and random reward use global, category or gift.`)
		}
		if req.ScopeKind != gifting.ScopeGlobal {
			if id, _ := strconv.ParseInt(strings.TrimSpace(req.ScopeID), 10, 64); id <= 0 {
				return "", httpx.E(http.StatusBadRequest, "invalid_scope", "scope_id is required for a category or gift scope.")
			}
		}
		if strings.TrimSpace(req.Name) == "" {
			return "", httpx.E(http.StatusBadRequest, "invalid_name", "Give the policy a name.")
		}
	}
	if req.Activation == "" {
		req.Activation = gifting.ActivateImmediate
	}
	if req.Activation != gifting.ActivateImmediate && req.Activation != gifting.ActivateNewPeriods && req.Activation != gifting.ActivateNewSessions {
		return "", httpx.E(http.StatusBadRequest, "invalid_activation", "activation must be immediate, new_periods or new_sessions.")
	}
	if len(req.Body) == 0 {
		req.Body = json.RawMessage(`{}`)
	}
	summary, err = h.gifting.Summary(req.Kind, req.Body)
	if err != nil {
		return "", httpx.E(http.StatusBadRequest, "invalid_body", err.Error())
	}
	return summary, nil
}

// adminGiftPolicyValidate: POST /v1/admin/gifting/policies/validate {kind, body}
// → {summary}. The builder calls this as the operator edits.
func (h *handlers) adminGiftPolicyValidate(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.giftingOr503(w) {
		return
	}
	var req policyBodyReq
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	summary, err := h.validatePolicyReq(&req, false)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"summary": summary, "valid": true})
}

// adminGiftPolicyCreate: POST /v1/admin/gifting/policies — policy + draft v1.
func (h *handlers) adminGiftPolicyCreate(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.giftingOr503(w) {
		return
	}
	var req policyBodyReq
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	summary, err := h.validatePolicyReq(&req, true)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	scopeID, _ := strconv.ParseInt(strings.TrimSpace(req.ScopeID), 10, 64)
	pol, err := h.gstore.CreatePolicy(r.Context(), gstore.CreatePolicyInput{
		ID: h.ids(), VersionID: h.ids(), Kind: req.Kind, ScopeKind: req.ScopeKind, ScopeID: scopeID, Name: req.Name,
		Description: req.Description, Priority: req.Priority, Body: req.Body, Summary: summary, Activation: req.Activation, Actor: p.UserID,
	})
	if err != nil {
		giftingErr(w, err)
		return
	}
	_ = h.gstore.Audit(r.Context(), h.ids(), p.UserID, "policy.create", "policy", pol.ID, map[string]any{"name": pol.Name, "kind": pol.Kind})
	httpx.WriteJSON(w, http.StatusCreated, "Saved as draft.", pol)
}

// adminGiftPolicy: GET /v1/admin/gifting/policies/{id}
func (h *handlers) adminGiftPolicy(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.giftingOr503(w) {
		return
	}
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	pol, err := h.gstore.GetPolicy(r.Context(), id)
	if err != nil {
		giftingErr(w, err)
		return
	}
	versions, err := h.gstore.ListVersions(r.Context(), id)
	if err != nil {
		giftingErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"policy": pol, "versions": versions})
}

// adminGiftPolicyUpdate: PATCH /v1/admin/gifting/policies/{id} {name, description, priority}
func (h *handlers) adminGiftPolicyUpdate(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.giftingOr503(w) {
		return
	}
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Priority    int    `json:"priority"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_name", "Give the policy a name."))
		return
	}
	pol, err := h.gstore.UpdatePolicyMeta(r.Context(), id, req.Name, req.Description, req.Priority)
	if err != nil {
		giftingErr(w, err)
		return
	}
	h.gifting.Invalidate()
	_ = h.gstore.Audit(r.Context(), h.ids(), p.UserID, "policy.update", "policy", id, req)
	httpx.WriteJSON(w, http.StatusOK, "Saved.", pol)
}

// adminGiftPolicyStatus: POST /v1/admin/gifting/policies/{id}/status {status: active|suspended|retired}
func (h *handlers) adminGiftPolicyStatus(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.giftingOr503(w) {
		return
	}
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if req.Status != gifting.StatusActive && req.Status != gifting.StatusSuspended && req.Status != gifting.StatusRetired {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_status", "status must be active, suspended or retired."))
		return
	}
	if req.Status == gifting.StatusActive {
		// Resuming needs an active version: route through Activate.
		pol, err := h.gstore.GetPolicy(r.Context(), id)
		if err != nil {
			giftingErr(w, err)
			return
		}
		if pol.CurrentVersionID == 0 {
			httpx.WriteError(w, httpx.E(http.StatusConflict, "no_version", "Activate a version first."))
			return
		}
		if _, err := h.gstore.Activate(r.Context(), pol.CurrentVersionID, p.UserID); err != nil {
			giftingErr(w, err)
			return
		}
	}
	pol, err := h.gstore.SetPolicyStatus(r.Context(), id, req.Status)
	if err != nil {
		giftingErr(w, err)
		return
	}
	h.gifting.Invalidate()
	_ = h.gstore.Audit(r.Context(), h.ids(), p.UserID, "policy.status", "policy", id, req)
	httpx.WriteJSON(w, http.StatusOK, "Saved.", pol)
}

// adminGiftVersionCreate: POST /v1/admin/gifting/policies/{id}/versions {body, activation} → draft
func (h *handlers) adminGiftVersionCreate(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.giftingOr503(w) {
		return
	}
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	pol, err := h.gstore.GetPolicy(r.Context(), id)
	if err != nil {
		giftingErr(w, err)
		return
	}
	var req policyBodyReq
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	req.Kind = pol.Kind
	summary, err := h.validatePolicyReq(&req, false)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	v, err := h.gstore.NewVersion(r.Context(), h.ids(), id, req.Body, summary, req.Activation, p.UserID)
	if err != nil {
		giftingErr(w, err)
		return
	}
	_ = h.gstore.Audit(r.Context(), h.ids(), p.UserID, "version.create", "policy", id, map[string]any{"version_id": v.ID, "version_no": v.VersionNo})
	httpx.WriteJSON(w, http.StatusCreated, "Draft saved.", v)
}

// adminGiftVersionUpdate: PUT /v1/admin/gifting/versions/{id} {body, activation}
// rewrites a draft or active version in place (no new policy or version).
func (h *handlers) adminGiftVersionUpdate(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.giftingOr503(w) {
		return
	}
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	cur, err := h.gstore.GetVersion(r.Context(), id)
	if err != nil {
		giftingErr(w, err)
		return
	}
	pol, err := h.gstore.GetPolicy(r.Context(), cur.PolicyID)
	if err != nil {
		giftingErr(w, err)
		return
	}
	var req policyBodyReq
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	req.Kind = pol.Kind
	summary, err := h.validatePolicyReq(&req, false)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	v, err := h.gstore.UpdateDraft(r.Context(), id, req.Body, summary, req.Activation)
	if err != nil {
		if errors.Is(err, gstore.ErrConflict) {
			httpx.WriteError(w, httpx.E(http.StatusConflict, "not_editable", "This version cannot be edited. Copy it as a new version instead."))
			return
		}
		giftingErr(w, err)
		return
	}
	if v.Status == gifting.StatusActive {
		h.gifting.Invalidate()
	}
	_ = h.gstore.Audit(r.Context(), h.ids(), p.UserID, "version.update", "policy", pol.ID, map[string]any{"version_id": v.ID})
	httpx.WriteJSON(w, http.StatusOK, "Saved.", v)
}

// adminGiftVersionActivate: POST /v1/admin/gifting/versions/{id}/activate
func (h *handlers) adminGiftVersionActivate(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.giftingOr503(w) {
		return
	}
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	pol, err := h.gstore.Activate(r.Context(), id, p.UserID)
	if err != nil {
		giftingErr(w, err)
		return
	}
	h.gifting.Invalidate()
	_ = h.gstore.Audit(r.Context(), h.ids(), p.UserID, "version.activate", "policy", pol.ID, map[string]any{"version_id": id})
	httpx.WriteJSON(w, http.StatusOK, "Activated.", pol)
}

// adminGiftSimulate: POST /v1/admin/gifting/simulate
// {sender_id, receiver_id, gift_id, count, live_mode, live_role, in_pk, eligibility?, distribution?}
func (h *handlers) adminGiftSimulate(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.giftingOr503(w) {
		return
	}
	var req struct {
		SenderID     string                    `json:"sender_id"`
		ReceiverID   string                    `json:"receiver_id"`
		GiftID       string                    `json:"gift_id"`
		Count        int                       `json:"count"`
		LiveMode     string                    `json:"live_mode"`
		LiveRole     string                    `json:"live_role"`
		InPk         bool                      `json:"in_pk"`
		Eligibility  *gifting.EligibilityBody  `json:"eligibility"`
		Distribution *gifting.DistributionBody `json:"distribution"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	sender, _ := strconv.ParseInt(req.SenderID, 10, 64)
	receiver, _ := strconv.ParseInt(req.ReceiverID, 10, 64)
	gift, _ := strconv.ParseInt(req.GiftID, 10, 64)
	if sender <= 0 || receiver <= 0 || gift <= 0 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_simulation", "sender_id, receiver_id and gift_id are required."))
		return
	}
	if req.Eligibility != nil {
		if err := gifting.ValidateEligibility(*req.Eligibility); err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_body", err.Error()))
			return
		}
	}
	if req.Distribution != nil {
		if err := gifting.ValidateDistribution(*req.Distribution); err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_body", err.Error()))
			return
		}
	}
	in := gifting.SendRequest{SenderID: sender, ReceiverID: receiver, GiftID: gift, Count: req.Count, InPk: req.InPk, ClientKey: "simulate"}
	switch req.LiveMode {
	case "audio":
		in.LiveMode = gifting.ModeAudio
	case "video":
		in.LiveMode = gifting.ModeVideo
	}
	switch req.LiveRole {
	case "host":
		in.LiveRole = gifting.LiveRoleHost
	case "guest":
		in.LiveRole = gifting.LiveRoleGuest
	case "viewer":
		in.LiveRole = gifting.LiveRoleViewer
	}
	sim, err := h.gifting.Simulate(r.Context(), in, req.Eligibility, req.Distribution)
	if err != nil {
		giftingErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", sim)
}

// adminGiftExplain: GET /v1/admin/gifting/explain/{id} — effective rules for a gift.
func (h *handlers) adminGiftExplain(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.giftingOr503(w) {
		return
	}
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ex, err := h.gifting.ExplainGift(r.Context(), id)
	if err != nil {
		giftingErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", ex)
}

// ─── admin: catalog tree ─────────────────────────────────────────────────────

// adminGiftTree: GET /v1/admin/gifting/catalog — the full tree (every status),
// with policy counts per scope so the tree shows where rules live.
func (h *handlers) adminGiftTree(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.giftingOr503(w) {
		return
	}
	cat, err := h.gstore.LoadCatalog(r.Context())
	if err != nil {
		giftingErr(w, err)
		return
	}
	policies, err := h.gstore.ListPolicies(r.Context(), gstore.PolicyFilter{Limit: 500})
	if err != nil {
		giftingErr(w, err)
		return
	}
	type count struct{ Eligibility, Distribution, RandomReward int }
	counts := map[string]*count{}
	bump := func(key, kind string) {
		c := counts[key]
		if c == nil {
			c = &count{}
			counts[key] = c
		}
		switch kind {
		case gifting.KindEligibility:
			c.Eligibility++
		case gifting.KindDistribution:
			c.Distribution++
		case gifting.KindRandomReward:
			c.RandomReward++
		}
	}
	for _, p := range policies {
		if p.Status == gifting.StatusRetired {
			continue
		}
		bump(p.ScopeKind+":"+strconv.FormatInt(p.ScopeID, 10), p.Kind)
	}
	type giftNode struct {
		gstore.Gift
		Policies count `json:"policies"`
	}
	type catNode struct {
		gstore.Category
		Policies count      `json:"policies"`
		Gifts    []giftNode `json:"gifts"`
		Children []any      `json:"children"`
	}
	byCat := map[int64][]giftNode{}
	for _, g := range cat.Gifts {
		var pc count
		if c := counts["gift:"+strconv.FormatInt(g.ID, 10)]; c != nil {
			pc = *c
		}
		for _, cid := range g.CategoryIDs {
			byCat[cid] = append(byCat[cid], giftNode{g, pc})
		}
	}
	var build func(parent int64) []any
	build = func(parent int64) []any {
		out := []any{}
		for _, c := range cat.Categories {
			if c.ParentID != parent {
				continue
			}
			var pc count
			if x := counts["category:"+strconv.FormatInt(c.ID, 10)]; x != nil {
				pc = *x
			}
			gifts := byCat[c.ID]
			if gifts == nil {
				gifts = []giftNode{}
			}
			out = append(out, catNode{Category: c, Policies: pc, Gifts: gifts, Children: build(c.ID)})
		}
		return out
	}
	var global count
	if c := counts["global:0"]; c != nil {
		global = *c
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"categories": build(0), "global": global, "version": cat.Version, "rev": cat.Rev,
	})
}

// adminGiftCategoryParent: PUT /v1/admin/gifting/categories/{id}/parent {parent_id}
func (h *handlers) adminGiftCategoryParent(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.giftingOr503(w) {
		return
	}
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		ParentID string `json:"parent_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	parent, _ := strconv.ParseInt(strings.TrimSpace(req.ParentID), 10, 64)
	if parent == id || (parent > 0 && h.gifting.IsUnder(r.Context(), parent, id)) {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "cycle", "A category cannot be placed under itself or one of its own sub-categories."))
		return
	}
	if err := h.gstore.SetCategoryParent(r.Context(), id, parent); err != nil {
		giftingErr(w, err)
		return
	}
	h.snapshotCatalog(r, p.UserID)
	_ = h.gstore.Audit(r.Context(), h.ids(), p.UserID, "category.parent", "category", id, req)
	httpx.WriteJSON(w, http.StatusOK, "Saved.", map[string]any{"ok": true})
}

// adminGiftLink: POST /v1/admin/gifting/gifts/{id}/links {category_id, sort_order}
func (h *handlers) adminGiftLink(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.giftingOr503(w) {
		return
	}
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		CategoryID string `json:"category_id"`
		SortOrder  int    `json:"sort_order"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	cid, _ := strconv.ParseInt(strings.TrimSpace(req.CategoryID), 10, 64)
	if cid <= 0 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_category", "category_id is required."))
		return
	}
	if err := h.gstore.LinkGift(r.Context(), id, cid, req.SortOrder); err != nil {
		if store.ForeignKey(err) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Unknown gift or category."))
			return
		}
		giftingErr(w, err)
		return
	}
	h.snapshotCatalog(r, p.UserID)
	_ = h.gstore.Audit(r.Context(), h.ids(), p.UserID, "gift.link", "gift", id, req)
	httpx.WriteJSON(w, http.StatusOK, "Linked.", map[string]any{"ok": true})
}

// adminGiftUnlink: DELETE /v1/admin/gifting/gifts/{id}/links/{cat}
func (h *handlers) adminGiftUnlink(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.giftingOr503(w) {
		return
	}
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	cid, err := strconv.ParseInt(r.PathValue("cat"), 10, 64)
	if err != nil || cid <= 0 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_category", "Invalid category id."))
		return
	}
	if err := h.gstore.UnlinkGift(r.Context(), id, cid); err != nil {
		giftingErr(w, err)
		return
	}
	h.snapshotCatalog(r, p.UserID)
	_ = h.gstore.Audit(r.Context(), h.ids(), p.UserID, "gift.unlink", "gift", id, map[string]any{"category_id": cid})
	httpx.WriteJSON(w, http.StatusOK, "Unlinked.", map[string]any{"ok": true})
}

// snapshotCatalog records a catalog version after a tree mutation and drops
// every catalog cache in this process.
func (h *handlers) snapshotCatalog(r *http.Request, actor int64) {
	cat, err := h.gstore.LoadCatalog(r.Context())
	if err == nil {
		_, err = h.gstore.SnapshotCatalog(r.Context(), actor, cat)
	}
	if err != nil {
		slog.Error("gifting: catalog snapshot", "err", err)
	}
	if h.live != nil {
		h.live.InvalidateGiftCatalog()
	} else {
		h.gifting.Invalidate()
	}
}

// ─── admin: conversion ───────────────────────────────────────────────────────

// adminGiftConversion: GET /v1/admin/gifting/conversion
func (h *handlers) adminGiftConversion(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.giftingOr503(w) {
		return
	}
	c, err := h.gstore.CurrentConversion(r.Context())
	if err != nil {
		giftingErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", c)
}

// adminGiftConversionPut: POST /v1/admin/gifting/conversion {coin_value_num, coin_value_den, value_diamond_num, value_diamond_den, note}
func (h *handlers) adminGiftConversionPut(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.giftingOr503(w) {
		return
	}
	var req gstore.Conversion
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	c, err := h.gstore.AddConversion(r.Context(), p.UserID, req)
	if err != nil {
		if errors.Is(err, gstore.ErrConflict) {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_rate", "Every rate part must be a positive number."))
			return
		}
		giftingErr(w, err)
		return
	}
	h.gifting.Invalidate()
	_ = h.gstore.Audit(r.Context(), h.ids(), p.UserID, "conversion.add", "conversion", int64(c.Version), c)
	httpx.WriteJSON(w, http.StatusCreated, "New rate active for new gifts.", c)
}

// ─── admin: records / users / health ─────────────────────────────────────────

// adminGiftRecords: GET /v1/admin/gifting/records?receiver_id&sender_id&room_id&gift_id&status&from&to&cursor&limit
func (h *handlers) adminGiftRecords(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.giftingOr503(w) {
		return
	}
	q := r.URL.Query()
	f := gstore.FactFilter{
		ReceiverID: queryID(r, "receiver_id"), SenderID: queryID(r, "sender_id"), RoomID: queryID(r, "room_id"), GiftID: queryID(r, "gift_id"),
		Status: int16(atoi(q.Get("status"))), Cursor: gstore.ParseCursor(q.Get("cursor")), Limit: atoi(q.Get("limit")),
		Lucky: q.Get("lucky") == "1" || q.Get("lucky") == "true",
		Wins:  q.Get("wins") == "1" || q.Get("wins") == "true",
	}
	if t, err := time.Parse("2006-01-02", q.Get("from")); err == nil {
		f.From = t
	}
	if t, err := time.Parse("2006-01-02", q.Get("to")); err == nil {
		f.To = t.Add(24 * time.Hour)
	}
	if f.From.IsZero() && f.To.IsZero() {
		f.To = time.Now().UTC()
		f.From = f.To.Add(-7 * 24 * time.Hour)
	}
	rows, next, err := h.gifting.Records(r.Context(), f)
	if err != nil {
		giftingErr(w, err)
		return
	}
	httpx.WriteList(w, "OK", rows, next)
}

// adminGiftRecord: GET /v1/admin/gifting/records/{id}
func (h *handlers) adminGiftRecord(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.giftingOr503(w) {
		return
	}
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	d, err := h.gifting.GiftDetail(r.Context(), id)
	if err != nil {
		giftingErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", d)
}

// adminGiftRepair: POST /v1/admin/gifting/records/{id}/repair — re-queue
// failed allocations of one gift (amounts unchanged).
func (h *handlers) adminGiftRepair(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.giftingOr503(w) {
		return
	}
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	f, err := h.gstore.FactByID(r.Context(), id, time.Time{})
	if err != nil {
		giftingErr(w, err)
		return
	}
	n, err := h.gstore.RequeueFailed(r.Context(), f.ID, f.CreatedAt)
	if err != nil {
		giftingErr(w, err)
		return
	}
	_ = h.gstore.Audit(r.Context(), h.ids(), p.UserID, "gift.repair", "gift", id, map[string]any{"requeued": n})
	httpx.WriteJSON(w, http.StatusOK, "Re-queued.", map[string]any{"requeued": n})
}

// adminGiftUser: GET /v1/admin/gifting/users/{id} — summary + both statements (today).
func (h *handlers) adminGiftUser(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.giftingOr503(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	q := r.URL.Query()
	period := h.periodOf(r)
	sum, err := h.gifting.UserSummary(r.Context(), id)
	if err != nil {
		giftingErr(w, err)
		return
	}
	received, err := h.gifting.Received(r.Context(), id, period, 0, q.Get("sort"), "", 20)
	if err != nil {
		giftingErr(w, err)
		return
	}
	sent, err := h.gifting.Sent(r.Context(), id, period, 0, q.Get("sort"), "", 20)
	if err != nil {
		giftingErr(w, err)
		return
	}
	shares, _, err := h.gifting.Shares(r.Context(), id, period, "", 20)
	if err != nil {
		giftingErr(w, err)
		return
	}
	briefs, _ := h.store.GetUserBriefs(r.Context(), []int64{id})
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"user": briefs[id], "summary": sum, "received": received, "sent": sent, "shares": shares,
	})
}

// adminGiftStats: GET /v1/admin/gifting/stats?period… — platform totals + series.
func (h *handlers) adminGiftStats(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.giftingOr503(w) {
		return
	}
	period := h.periodOf(r)
	if r.URL.Query().Get("period") == "" {
		period = h.gifting.ResolvePeriod("month", "", "")
	}
	totals, err := h.gstore.PlatformWindow(r.Context(), period.From, period.To)
	if err != nil {
		giftingErr(w, err)
		return
	}
	today := h.gifting.ResolvePeriod("today", "", "")
	todayTotals, err := h.gstore.PlatformWindow(r.Context(), today.From, today.To)
	if err != nil {
		giftingErr(w, err)
		return
	}
	series, err := h.gstore.PlatformSeries(r.Context(), period.From, period.To)
	if err != nil {
		giftingErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"period": period.Kind, "from": period.From.Format("2006-01-02"), "to": period.To.Format("2006-01-02"),
		"totals": totals, "today": todayTotals, "series": series,
	})
}

// adminGiftHealth: GET /v1/admin/gifting/health
func (h *handlers) adminGiftHealth(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.giftingOr503(w) {
		return
	}
	hs, err := h.gstore.Health(r.Context())
	if err != nil {
		giftingErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"health": hs, "enabled": h.gifting.Enabled()})
}

// adminGiftAudit: GET /v1/admin/gifting/audit?entity&entity_id&before_id&limit
func (h *handlers) adminGiftAudit(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.giftingOr503(w) {
		return
	}
	q := r.URL.Query()
	rows, err := h.gstore.ListAudit(r.Context(), q.Get("entity"), queryID(r, "entity_id"), queryID(r, "before_id"), atoi(q.Get("limit")))
	if err != nil {
		giftingErr(w, err)
		return
	}
	next := ""
	if n := len(rows); n > 0 && n >= pageOr(atoi(q.Get("limit")), 50) {
		next = strconv.FormatInt(rows[n-1].ID, 10)
	}
	httpx.WriteList(w, "OK", rows, next)
}

// ─── admin: settings ─────────────────────────────────────────────────────────

var giftSettingInts = []struct {
	Key      string
	Min, Max int
}{
	{gifting.KeyMaxCount, 1, 9999},
	{gifting.KeyChainDepth, 0, 32},
	{gifting.KeyRulesRefreshSec, 5, 3600},
	{gifting.KeySettleBatch, 10, 1000},
	{gifting.KeySettleIntervalMs, 100, 60000},
	{gifting.KeyOutboxIntervalMs, 200, 60000},
	{gifting.KeyIdemRetentionDays, 1, 90},
	{gifting.KeyPartitionDaysAhead, 1, 90},
	{gifting.KeyLegacyReceiverBps, 1, 10000},
}

func (h *handlers) giftSettingsJSON() map[string]any {
	out := map[string]any{
		"enabled":              h.settings.Bool(gifting.KeyEnabled, true),
		"receiving_visibility": h.settings.String(gifting.KeyReceivingVisibility, "everyone"),
		"platform_fallback":    h.settings.String(gifting.KeyPlatformFallback, "administrator"),
		"platform_user_id":     h.settings.String(gifting.KeyPlatformUserID, ""),
	}
	var n gifting.Notify
	if !h.settings.JSON(gifting.KeyDefaultNotify, &n) {
		t := true
		n.Chat = &t
	}
	out["default_notify"] = n
	for _, k := range giftSettingInts {
		out[strings.TrimPrefix(strings.TrimPrefix(k.Key, "gift."), "gifts.")] = h.settings.Int(k.Key, 0)
	}
	return out
}

// adminGiftSettingsGet: GET /v1/admin/settings/gifting
func (h *handlers) adminGiftSettingsGet(w http.ResponseWriter, _ *http.Request, _ principal) {
	httpx.WriteJSON(w, http.StatusOK, "OK", h.giftSettingsJSON())
}

// adminGiftSettingsPut: PUT /v1/admin/settings/gifting {enabled?, receiving_visibility?, default_notify?, platform_fallback?, platform_user_id?, <ints>?}
func (h *handlers) adminGiftSettingsPut(w http.ResponseWriter, r *http.Request, p principal) {
	var req map[string]json.RawMessage
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	save := func(key string, v any) error {
		b, _ := json.Marshal(v)
		if err := h.store.UpsertSetting(r.Context(), key, b); err != nil {
			return err
		}
		h.settings.Put(key, b)
		return nil
	}
	if raw, ok := req["enabled"]; ok {
		var b bool
		if err := json.Unmarshal(raw, &b); err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_enabled", "enabled must be true or false."))
			return
		}
		if err := save(gifting.KeyEnabled, b); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	if raw, ok := req["receiving_visibility"]; ok {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil || (s != "everyone" && s != "followers" && s != "self") {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_visibility", "receiving_visibility must be everyone, followers or self."))
			return
		}
		if err := save(gifting.KeyReceivingVisibility, s); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	if raw, ok := req["platform_fallback"]; ok {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil || strings.TrimSpace(s) == "" {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_fallback", "platform_fallback must be a role slug."))
			return
		}
		if err := save(gifting.KeyPlatformFallback, strings.TrimSpace(s)); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	if raw, ok := req["platform_user_id"]; ok {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_platform_user", "platform_user_id must be an id string (empty to use the fallback role)."))
			return
		}
		s = strings.TrimSpace(s)
		if s != "" {
			if _, err := strconv.ParseInt(s, 10, 64); err != nil {
				httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_platform_user", "platform_user_id must be a numeric id."))
				return
			}
		}
		if err := save(gifting.KeyPlatformUserID, s); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	if raw, ok := req["default_notify"]; ok {
		var n gifting.Notify
		if err := json.Unmarshal(raw, &n); err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_notify", "default_notify must be {chat, system, push_sender, push_receiver}."))
			return
		}
		if err := save(gifting.KeyDefaultNotify, n); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	for _, k := range giftSettingInts {
		short := strings.TrimPrefix(strings.TrimPrefix(k.Key, "gift."), "gifts.")
		raw, ok := req[short]
		if !ok {
			continue
		}
		var n int
		if err := json.Unmarshal(raw, &n); err != nil || n < k.Min || n > k.Max {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_"+short, short+" must be "+strconv.Itoa(k.Min)+"–"+strconv.Itoa(k.Max)+"."))
			return
		}
		if err := save(k.Key, n); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	if h.gifting != nil {
		h.gifting.Invalidate()
		_ = h.gstore.Audit(r.Context(), h.ids(), p.UserID, "settings.update", "settings", 0, req)
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", h.giftSettingsJSON())
}

package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"xani.dev/identity/internal/creator"
	"xani.dev/identity/internal/gifting"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Creator rewards: viewers gift feed posts, creators earn gift credits and
// milestone bonuses. The gifting engine owns the money (one transaction per
// gift, projections written inside it); internal/creator owns the milestone
// evaluation; this file is the HTTP surface. Program knobs live in
// app_settings (creator.*) and are read from the in-process cache — the hot
// path never queries config. Milestone rules are data in creator_reward_rules.

const (
	permCreatorManage = "creator.manage"
	permCreatorView   = "creator.view"
)

// ─── control panel ───────────────────────────────────────────────────────────

var creatorControls = []sellerControl{
	{Key: "creator.enabled", Name: "enabled", Kind: "bool", Def: false,
		Label: "Program enabled", Help: "Master switch. Off hides every creator-rewards surface in the app."},
	{Key: "creator.gift_enabled", Name: "gift_enabled", Kind: "bool", Def: true,
		Label: "Post gifting enabled", Help: "Lets viewers send gifts on feed posts. Live gifting is not affected."},
	{Key: "creator.gift_role_ids", Name: "gift_role_ids", Kind: "string", Def: "",
		Label: "Sender roles", Help: "Roles allowed to gift posts (comma-separated role ids). Empty = everyone."},
	{Key: "creator.earn_role_ids", Name: "earn_role_ids", Kind: "string", Def: "",
		Label: "Creator roles", Help: "Roles whose posts can receive gifts and earn rewards. Empty = everyone."},
	{Key: "creator.receive_currency", Name: "receive_currency", Kind: "enum", Def: "diamonds",
		Enum: []string{"diamonds", "coins", "beans"},
		Label: "Creators receive", Help: "The currency post-gift earnings are credited in. Senders always pay coins."},
	{Key: "creator.receive_rate_bps", Name: "receive_rate_bps", Kind: "int", Def: 10_000, Min: 1, Max: 1_000_000,
		Label: "Receive rate (bps)", Help: "Conversion applied to the credited amount: 10000 = 1:1."},
	{Key: "creator.gift_delivery", Name: "gift_delivery", Kind: "enum", Def: "direct",
		Enum: []string{"direct", "claim"},
		Label: "Gift delivery", Help: "direct credits the creator's wallet instantly; claim parks earnings until the creator claims them."},
	{Key: "creator.claim_min", Name: "claim_min", Kind: "int", Def: 1000, Min: 0, Max: 1_000_000_000,
		Label: "Claim minimum", Help: "Smallest claimable total per currency. Below it, earnings keep accumulating."},
	{Key: "creator.claim_max", Name: "claim_max", Kind: "int", Def: 0, Min: 0, Max: 1_000_000_000,
		Label: "Claim maximum", Help: "Cap per claim per currency. 0 = unlimited."},
	{Key: "creator.claim_from", Name: "claim_from", Kind: "string", Def: "",
		Label: "Claim window opens", Help: "Claims are accepted from this date-time (empty = always open)."},
	{Key: "creator.claim_to", Name: "claim_to", Kind: "string", Def: "",
		Label: "Claim window closes", Help: "Claims are refused after this date-time (empty = never closes)."},
	{Key: "creator.show_senders", Name: "show_senders", Kind: "bool", Def: true,
		Label: "Show gift senders", Help: "Creators see who gifted each post and how much."},
	{Key: "creator.show_policy", Name: "show_policy", Kind: "bool", Def: true,
		Label: "Show policy", Help: "Show creators the program rules in plain language on the rewards screen."},
	{Key: "creator.policy_text", Name: "policy_text", Kind: "string", Def: "",
		Label: "Policy intro", Help: "Optional first line of the policy text, before the generated rule lines."},
}

// creatorCfg is the control panel resolved to typed values.
type creatorCfg struct {
	Enabled         bool
	GiftEnabled     bool
	GiftRoleIDs     string
	EarnRoleIDs     string
	ReceiveCurrency string
	ReceiveRateBps  int
	GiftDelivery    string
	ClaimMin        int
	ClaimMax        int
	ClaimFrom       string
	ClaimTo         string
	ShowSenders     bool
	ShowPolicy      bool
	PolicyText      string
}

func (h *handlers) creatorCfg() creatorCfg {
	return creatorCfg{
		Enabled:         h.settings.Bool("creator.enabled", false),
		GiftEnabled:     h.settings.Bool("creator.gift_enabled", true),
		GiftRoleIDs:     h.settings.String("creator.gift_role_ids", ""),
		EarnRoleIDs:     h.settings.String("creator.earn_role_ids", ""),
		ReceiveCurrency: h.settings.String("creator.receive_currency", "diamonds"),
		ReceiveRateBps:  h.settings.Int("creator.receive_rate_bps", 10_000),
		GiftDelivery:    h.settings.String("creator.gift_delivery", "direct"),
		ClaimMin:        h.settings.Int("creator.claim_min", 1000),
		ClaimMax:        h.settings.Int("creator.claim_max", 0),
		ClaimFrom:       h.settings.String("creator.claim_from", ""),
		ClaimTo:         h.settings.String("creator.claim_to", ""),
		ShowSenders:     h.settings.Bool("creator.show_senders", true),
		ShowPolicy:      h.settings.Bool("creator.show_policy", true),
		PolicyText:      h.settings.String("creator.policy_text", ""),
	}
}

// mapStoreErr turns the store's not-found into the HTTP one; anything else
// passes through untouched.
func mapStoreErr(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return httpx.E(http.StatusNotFound, "not_found", "Not found.")
	}
	return err
}

func (h *handlers) creatorOr503(w http.ResponseWriter) bool {
	if h.creator == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "creator_unavailable", "Creator rewards are not available right now."))
		return false
	}
	return true
}

// roleListAdmits reports whether a CSV role setting admits any of the user's
// roles. Empty = everyone.
func roleListAdmits(csv string, roles []int16) bool {
	ids := parseRoleIDList(csv)
	if len(ids) == 0 {
		return true
	}
	for _, id := range ids {
		for _, r := range roles {
			if r == id {
				return true
			}
		}
	}
	return false
}

// claimWindowTime parses the console's window fields (datetime-local or
// RFC3339). Zero time = unset.
func claimWindowTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// claimWindowOpen: both bounds optional.
func claimWindowOpen(cfg creatorCfg, now time.Time) bool {
	if from := claimWindowTime(cfg.ClaimFrom); !from.IsZero() && now.Before(from) {
		return false
	}
	if to := claimWindowTime(cfg.ClaimTo); !to.IsZero() && now.After(to) {
		return false
	}
	return true
}

// ─── user: gifting a post ─────────────────────────────────────────────────────

// postGift: POST /v1/posts/{id}/gift {gift_id, count, client_id}
// One engine transaction: debit, catalog pricing, distribution, creator
// projections, and (claim mode) the held reward row. Idempotent on client_id.
func (h *handlers) postGift(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.giftingOr503(w) || !h.creatorOr503(w) {
		return
	}
	cfg := h.creatorCfg()
	if !cfg.Enabled || !cfg.GiftEnabled {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "creator_disabled", "Gifting posts is not available right now."))
		return
	}
	postID, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		GiftID   string `json:"gift_id"`
		Count    int    `json:"count"`
		ClientID string `json:"client_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	giftID, _ := strconv.ParseInt(req.GiftID, 10, 64)
	if giftID <= 0 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_gift", "gift_id is required."))
		return
	}
	if req.Count < 1 || req.Count > 999 {
		req.Count = max(1, min(req.Count, 999))
	}
	post, err := h.store.GetPost(r.Context(), postID)
	if err != nil {
		httpx.WriteError(w, mapStoreErr(err))
		return
	}
	if post.State != store.PostLive || post.Visibility == store.VisibilityPrivate {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "That post is not available."))
		return
	}
	if post.AuthorID == p.UserID {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "own_post", "You can't send gifts to your own post."))
		return
	}
	// Role gates, each a single indexed read, and only when configured.
	if cfg.GiftRoleIDs != "" {
		roles, err := h.store.UserActiveRoleIDs(r.Context(), p.UserID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if !roleListAdmits(cfg.GiftRoleIDs, roles) {
			httpx.WriteError(w, httpx.E(http.StatusForbidden, "creator_sender_role", "Your account can't send gifts on posts."))
			return
		}
	}
	if cfg.EarnRoleIDs != "" {
		roles, err := h.store.UserActiveRoleIDs(r.Context(), post.AuthorID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if !roleListAdmits(cfg.EarnRoleIDs, roles) {
			httpx.WriteError(w, httpx.E(http.StatusForbidden, "creator_not_enrolled", "This creator can't receive post gifts."))
			return
		}
	}
	clientKey := strings.TrimSpace(req.ClientID)
	if clientKey == "" {
		// No client key means no retry safety; mint one so at least the
		// engine idempotency machinery stays uniform.
		clientKey = strconv.FormatInt(h.ids(), 10)
	}
	out, err := h.gifting.Send(r.Context(), gifting.SendRequest{
		SenderID: p.UserID, ReceiverID: post.AuthorID, GiftID: giftID, Count: req.Count,
		ClientKey:       "post:" + strconv.FormatInt(postID, 10) + ":" + clientKey,
		PostID:          postID,
		HoldReceiver:    cfg.GiftDelivery == "claim",
		ReceiveCurrency: cfg.ReceiveCurrency,
		ReceiveRateBps:  cfg.ReceiveRateBps,
	})
	if err != nil {
		if errors.Is(err, gifting.ErrInsufficientFunds) {
			httpx.WriteError(w, httpx.E(http.StatusConflict, "insufficient_funds", gifting.Describe(gifting.ReasonInsufficient)))
			return
		}
		giftingErr(w, err)
		return
	}
	f := out.Fact
	if out.Applied {
		// Wallet surfaces move live; receiver only when the credit landed now.
		h.profile.BalanceMoved(p.UserID, out.Sender)
		if cfg.GiftDelivery != "claim" {
			h.profile.BalanceMoved(post.AuthorID, out.Receiver)
		}
		// Milestones that watch gift value may have just been crossed.
		evalCtx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Second)
		go func() {
			defer cancel()
			h.creator.MaybeEvaluate(evalCtx, f.ReceiverID)
		}()
	}
	httpx.WriteJSON(w, http.StatusOK, "Gift sent.", map[string]any{
		"gift": map[string]any{
			"id": strconv.FormatInt(f.ID, 10), "post_id": strconv.FormatInt(postID, 10),
			"title": f.GiftTitle, "count": f.Count, "coins": f.TotalCoins, "applied": out.Applied,
		},
		"balance": map[string]any{"coins": out.Sender.Coins, "diamonds": out.Sender.Diamonds, "beans": out.Sender.Beans},
	})
}

// postShare: POST /v1/posts/{id}/share — counts one share per person per
// post, whichever lane (chat, story, outside app) the client used.
func (h *handlers) postShare(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := h.media.Share(r.Context(), p.UserID, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"share": view})
}

// ─── user: creator dashboard ──────────────────────────────────────────────────

// creatorPolicyLines is what the rewards screen prints under "How it works".
func (h *handlers) creatorPolicyLines(ctx context.Context, cfg creatorCfg) []string {
	if !cfg.ShowPolicy {
		return nil
	}
	lines := make([]string, 0, 8)
	if t := strings.TrimSpace(cfg.PolicyText); t != "" {
		lines = append(lines, t)
	}
	if cfg.GiftDelivery == "claim" {
		lines = append(lines, fmt.Sprintf("Gift earnings are added to your rewards; claim them once you reach %d.", cfg.ClaimMin))
	} else {
		lines = append(lines, "Gift earnings are added to your balance instantly.")
	}
	rules, err := h.creator.Rules(ctx)
	if err == nil {
		for _, rule := range rules {
			lines = append(lines, creator.RuleLine(rule))
		}
	}
	return lines
}

// creatorMe: GET /v1/creator/me — the rewards screen header: program state,
// totals over four windows, claimable money and the plain-language policy.
func (h *handlers) creatorMe(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.creatorOr503(w) {
		return
	}
	cfg := h.creatorCfg()
	if !cfg.Enabled {
		httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"enabled": false})
		return
	}
	// Opening the screen is the natural moment to settle any newly-reached
	// milestones; the per-user throttle keeps re-opens free.
	h.creator.MaybeEvaluate(r.Context(), p.UserID)
	totals, err := h.store.CreatorTotals(r.Context(), p.UserID, time.Now().UTC())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	claimable, err := h.store.CreatorClaimableTotals(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	now := time.Now().UTC()
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"enabled":          true,
		"gift_enabled":     cfg.GiftEnabled,
		"receive_currency": cfg.ReceiveCurrency,
		"show_senders":     cfg.ShowSenders,
		"totals":           totals,
		"claimable":        claimable,
		"claim": map[string]any{
			"delivery": cfg.GiftDelivery, "min": cfg.ClaimMin, "max": cfg.ClaimMax,
			"from": cfg.ClaimFrom, "to": cfg.ClaimTo, "open": claimWindowOpen(cfg, now),
		},
		"policy": h.creatorPolicyLines(r.Context(), cfg),
	})
}

// creatorPosts: GET /v1/creator/posts?cursor=&limit= — the creator's posts
// with per-post earnings, newest first.
func (h *handlers) creatorPosts(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.creatorOr503(w) {
		return
	}
	before, _ := strconv.ParseInt(r.URL.Query().Get("cursor"), 10, 64)
	limit := queryLimit(r, 20, 50)
	items, err := h.store.CreatorPosts(r.Context(), p.UserID, before, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	next := ""
	if len(items) == limit {
		next = strconv.FormatInt(items[len(items)-1].PostID, 10)
	}
	httpx.WriteList(w, "OK", items, next)
}

// creatorPostDetail: GET /v1/creator/posts/{id} — one post's numbers plus,
// when the console allows it, who gifted it.
func (h *handlers) creatorPostDetail(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.creatorOr503(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	row, err := h.store.CreatorPostDetail(r.Context(), p.UserID, id)
	if err != nil {
		httpx.WriteError(w, mapStoreErr(err))
		return
	}
	resp := map[string]any{"post": row}
	if h.creatorCfg().ShowSenders {
		senders, err := h.store.CreatorPostSenders(r.Context(), id, 50)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		resp["senders"] = senders
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", resp)
}

// creatorRewardsList: GET /v1/creator/rewards?status=&cursor=&limit=
func (h *handlers) creatorRewardsList(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.creatorOr503(w) {
		return
	}
	status, _ := strconv.Atoi(r.URL.Query().Get("status"))
	before, _ := strconv.ParseInt(r.URL.Query().Get("cursor"), 10, 64)
	limit := queryLimit(r, 30, 100)
	items, err := h.store.CreatorRewardsPage(r.Context(), p.UserID, int16(status), before, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	next := ""
	if len(items) == limit {
		next = strconv.FormatInt(items[len(items)-1].ID, 10)
	}
	httpx.WriteList(w, "OK", items, next)
}

// creatorClaim: POST /v1/creator/claim {ids?: []string}
// Pays out claimable rewards inside the configured window / minimum /
// maximum. Safe to retry: every reward row moves money exactly once.
func (h *handlers) creatorClaim(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.creatorOr503(w) {
		return
	}
	cfg := h.creatorCfg()
	if !cfg.Enabled {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "creator_disabled", "Creator rewards are not available right now."))
		return
	}
	if !claimWindowOpen(cfg, time.Now().UTC()) {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "claim_closed", "Claiming is closed right now. Check the claim window on your rewards screen."))
		return
	}
	var req struct {
		IDs []string `json:"ids"`
	}
	if r.ContentLength > 0 {
		if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	only := make([]int64, 0, len(req.IDs))
	for _, s := range req.IDs {
		if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
			only = append(only, n)
		}
	}
	res, err := h.store.ClaimCreatorRewards(r.Context(), p.UserID, only, int64(cfg.ClaimMin), int64(cfg.ClaimMax), h.ids)
	switch {
	case errors.Is(err, store.ErrNothingToClaim):
		httpx.WriteError(w, httpx.E(http.StatusConflict, "nothing_to_claim", "You have no rewards to claim yet."))
		return
	case errors.Is(err, store.ErrClaimBelowMin):
		httpx.WriteError(w, httpx.E(http.StatusConflict, "claim_below_min",
			fmt.Sprintf("You need at least %d before you can claim.", cfg.ClaimMin)))
		return
	case err != nil:
		httpx.WriteError(w, err)
		return
	}
	h.profile.BalanceMoved(p.UserID, res.Balance)
	httpx.WriteJSON(w, http.StatusOK, "Rewards claimed.", map[string]any{
		"claimed": res.Claimed, "by_currency": res.ByCurrency,
		"balance": map[string]any{"coins": res.Balance.Coins, "diamonds": res.Balance.Diamonds, "beans": res.Balance.Beans},
	})
}

// ─── admin ───────────────────────────────────────────────────────────────────

// adminCreatorSettingsGet: GET /v1/admin/settings/creator → {values, controls}
func (h *handlers) adminCreatorSettingsGet(w http.ResponseWriter, _ *http.Request, _ principal) {
	values := map[string]any{}
	schema := make([]map[string]any, 0, len(creatorControls))
	for _, c := range creatorControls {
		switch c.Kind {
		case "bool":
			values[c.Name] = h.settings.Bool(c.Key, c.Def.(bool))
		case "int":
			values[c.Name] = h.settings.Int(c.Key, c.Def.(int))
		default:
			values[c.Name] = h.settings.String(c.Key, c.Def.(string))
		}
		m := map[string]any{"name": c.Name, "kind": c.Kind, "label": c.Label, "help": c.Help}
		if c.Kind == "int" {
			m["min"], m["max"] = c.Min, c.Max
		}
		if len(c.Enum) > 0 {
			m["options"] = c.Enum
		}
		schema = append(schema, m)
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"values": values, "controls": schema})
}

// adminCreatorSettingsPut: PUT /v1/admin/settings/creator {<name>: value, ...}
func (h *handlers) adminCreatorSettingsPut(w http.ResponseWriter, r *http.Request, p principal) {
	var req map[string]json.RawMessage
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.saveControls(r.Context(), creatorControls, req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.adminCreatorSettingsGet(w, r, p)
}

func validCreatorRule(rl *store.CreatorRule) error {
	rl.Name = strings.TrimSpace(rl.Name)
	rl.Metric = strings.TrimSpace(rl.Metric)
	bad := func(code, text string) error { return httpx.E(http.StatusBadRequest, code, text) }
	switch {
	case rl.Name == "":
		return bad("invalid_rule", "Every rule needs a name.")
	case rl.Scope != 1 && rl.Scope != 2:
		return bad("invalid_rule", "Scope must be 1 (per post) or 2 (whole account).")
	case rl.PostKind < 0 || rl.PostKind > 2:
		return bad("invalid_rule", "Post kind must be 0 (any), 1 (video) or 2 (photo).")
	case rl.Threshold <= 0:
		return bad("invalid_rule", "Threshold must be above zero.")
	case rl.Amount <= 0:
		return bad("invalid_rule", "Amount must be above zero.")
	case rl.RewardKind != "fixed" && rl.RewardKind != "percent_of_gifts":
		return bad("invalid_rule", "Reward kind must be fixed or percent_of_gifts.")
	case rl.RewardKind == "percent_of_gifts" && rl.Amount > 10_000:
		return bad("invalid_rule", "Percent rewards are capped at 10000 bps (100%).")
	case !validWalletCurrency(rl.Currency):
		return bad("invalid_rule", "Currency must be coins, diamonds or beans.")
	case rl.Delivery != "direct" && rl.Delivery != "claim":
		return bad("invalid_rule", "Delivery must be direct or claim.")
	case rl.MinFollowers < 0 || rl.MinGiftValue < 0:
		return bad("invalid_rule", "Minimums must be zero or positive.")
	}
	switch rl.Metric {
	case "views", "likes", "comments", "shares", "gift_value":
	case "followers":
		if rl.Scope != 2 {
			return bad("invalid_rule", "A followers milestone applies to the whole account (scope 2).")
		}
	default:
		return bad("invalid_rule", "Metric must be views, likes, comments, shares, gift_value or followers.")
	}
	return nil
}

// adminCreatorRules: GET /v1/admin/creator/rules — every rule, admin order.
func (h *handlers) adminCreatorRules(w http.ResponseWriter, r *http.Request, _ principal) {
	rules, err := h.store.CreatorRules(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"rules": rules})
}

// adminCreatorRuleCreate: POST /v1/admin/creator/rules
func (h *handlers) adminCreatorRuleCreate(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.creatorOr503(w) {
		return
	}
	var rl store.CreatorRule
	if err := httpx.ReadJSON(w, r, &rl, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := validCreatorRule(&rl); err != nil {
		httpx.WriteError(w, err)
		return
	}
	rl.ID = h.ids()
	out, err := h.store.CreateCreatorRule(r.Context(), rl)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.creator.InvalidateRules()
	httpx.WriteJSON(w, http.StatusOK, "Rule created.", map[string]any{"rule": out})
}

// adminCreatorRuleUpdate: PUT /v1/admin/creator/rules/{id}
func (h *handlers) adminCreatorRuleUpdate(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.creatorOr503(w) {
		return
	}
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var rl store.CreatorRule
	if err := httpx.ReadJSON(w, r, &rl, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := validCreatorRule(&rl); err != nil {
		httpx.WriteError(w, err)
		return
	}
	rl.ID = id
	out, err := h.store.UpdateCreatorRule(r.Context(), rl)
	if err != nil {
		httpx.WriteError(w, mapStoreErr(err))
		return
	}
	h.creator.InvalidateRules()
	httpx.WriteJSON(w, http.StatusOK, "Rule updated.", map[string]any{"rule": out})
}

// adminCreatorRuleDelete: DELETE /v1/admin/creator/rules/{id}
func (h *handlers) adminCreatorRuleDelete(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.creatorOr503(w) {
		return
	}
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.store.DeleteCreatorRule(r.Context(), id); err != nil {
		httpx.WriteError(w, mapStoreErr(err))
		return
	}
	h.creator.InvalidateRules()
	httpx.WriteJSON(w, http.StatusOK, "Rule deleted.", map[string]any{"deleted": true})
}

// creatorOverviewCache: the console card refreshes at most every 5 minutes,
// so its all-time projection sums cannot become dashboard-driven load.
var creatorOverviewCache struct {
	mu sync.Mutex
	at time.Time
	v  store.CreatorOverview
}

// adminCreatorOverview: GET /v1/admin/creator/overview
func (h *handlers) adminCreatorOverview(w http.ResponseWriter, r *http.Request, _ principal) {
	creatorOverviewCache.mu.Lock()
	if time.Since(creatorOverviewCache.at) < 5*time.Minute {
		v := creatorOverviewCache.v
		creatorOverviewCache.mu.Unlock()
		httpx.WriteJSON(w, http.StatusOK, "OK", v)
		return
	}
	creatorOverviewCache.mu.Unlock()
	v, err := h.store.AdminCreatorOverview(r.Context(), time.Now().UTC())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	creatorOverviewCache.mu.Lock()
	creatorOverviewCache.at, creatorOverviewCache.v = time.Now(), v
	creatorOverviewCache.mu.Unlock()
	httpx.WriteJSON(w, http.StatusOK, "OK", v)
}

// adminCreatorUser: GET /v1/admin/creator/users/{id} — one creator's program
// state: totals, claimable, recent posts, recent rewards.
func (h *handlers) adminCreatorUser(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	now := time.Now().UTC()
	totals, err := h.store.CreatorTotals(r.Context(), id, now)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	claimable, err := h.store.CreatorClaimableTotals(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	posts, err := h.store.CreatorPosts(r.Context(), id, 0, 20)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	rewards, err := h.store.CreatorRewardsPage(r.Context(), id, 0, 0, 30)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"totals": totals, "claimable": claimable, "posts": posts, "rewards": rewards,
	})
}

// adminCreatorRewards: GET /v1/admin/creator/rewards?user_id=&status=&kind=&cursor=&limit=
func (h *handlers) adminCreatorRewards(w http.ResponseWriter, r *http.Request, _ principal) {
	status, _ := strconv.Atoi(r.URL.Query().Get("status"))
	kind, _ := strconv.Atoi(r.URL.Query().Get("kind"))
	before, _ := strconv.ParseInt(r.URL.Query().Get("cursor"), 10, 64)
	limit := queryLimit(r, 50, 100)
	items, err := h.store.AdminCreatorRewards(r.Context(), queryID(r, "user_id"), int16(status), int16(kind), before, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	next := ""
	if len(items) == limit {
		next = strconv.FormatInt(items[len(items)-1].ID, 10)
	}
	httpx.WriteList(w, "OK", items, next)
}

// adminCreatorGifts: GET /v1/admin/creator/gifts?post_id=&cursor=&limit=
// post_id is required: the partial index is the only fact read this feature
// ever makes, so there is no "all post gifts" scan to accidentally run.
func (h *handlers) adminCreatorGifts(w http.ResponseWriter, r *http.Request, _ principal) {
	postID := queryID(r, "post_id")
	if postID <= 0 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "post_id_required", "post_id is required."))
		return
	}
	before, _ := strconv.ParseInt(r.URL.Query().Get("cursor"), 10, 64)
	limit := queryLimit(r, 50, 100)
	items, err := h.store.AdminPostGifts(r.Context(), postID, before, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	next := ""
	if len(items) == limit {
		next = strconv.FormatInt(items[len(items)-1].ID, 10)
	}
	httpx.WriteList(w, "OK", items, next)
}

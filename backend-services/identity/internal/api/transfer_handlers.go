package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// User → user transfers. The console writes per-role rules (who sends which
// currency to whom, at what fee, inside which limits) into the transfer.rules
// setting; this file reads them from the in-process settings cache — the hot
// path never queries config — and drives sends, history, limits and disputes
// against them. Entirely separate from coin sellers and from Exchange
// (exchange_handlers.go): different settings, mechanism and history.

const (
	permTransferManage = "transfer.manage"
	permTransferView   = "transfer.view"
	permTransferSend   = "transfer.send"

	maxTransferNote      = 300
	settingTransferRules = "transfer.rules"
)

// ─── control panel ───────────────────────────────────────────────────────────

// transferRule is one per-role sending rule. The first rule whose RoleID the
// sender holds wins, so array order is priority. Fee is basis points
// (100 = 1%) and lands on the configured fee account. WindowMax caps the
// total sent per rolling WindowDays (0 = none).
type transferRule struct {
	RoleID        int16   `json:"role_id"`
	TargetRoleIDs []int16 `json:"target_role_ids"`
	Debit         string  `json:"debit_currency"`
	Credit        string  `json:"credit_currency"`
	FeeBps        int64   `json:"fee_bps"`
	MinAmount     int64   `json:"min_amount"`
	MaxAmount     int64   `json:"max_amount"` // 0 = unlimited per transfer
	WindowDays    int     `json:"window_days"`
	WindowMax     int64   `json:"window_max"` // 0 = no window cap
}

var transferControls = []sellerControl{
	{Key: "transfer.enabled", Name: "enabled", Kind: "bool", Def: false,
		Label: "Transfers enabled", Help: "Master switch for user-to-user transfers."},
	{Key: "transfer.fee_receiver", Name: "fee_receiver", Kind: "string", Def: "",
		Label: "Fee receiver username", Help: "Account every transfer fee lands on. Empty = the platform (administrator) account."},
	{Key: "transfer.notify", Name: "notify", Kind: "enum", Def: "system", Enum: []string{"system", "off"},
		Label: "Notify receiver", Help: "system = inbox notice plus push on every credit. off = silent."},
	{Key: "transfer.show_policy", Name: "show_policy", Kind: "bool", Def: true,
		Label: "Show policy", Help: "Show senders the fee and limit policy on the transfer screen."},
}

// transferCfg is the control panel resolved to typed values.
type transferCfg struct {
	Enabled     bool
	FeeReceiver string
	Notify      string
	ShowPolicy  bool
	Rules       []transferRule
}

func (h *handlers) transferCfg() transferCfg {
	cfg := transferCfg{
		Enabled:     h.settings.Bool("transfer.enabled", false),
		FeeReceiver: h.settings.String("transfer.fee_receiver", ""),
		Notify:      h.settings.String("transfer.notify", "system"),
		ShowPolicy:  h.settings.Bool("transfer.show_policy", true),
	}
	h.settings.JSON(settingTransferRules, &cfg.Rules)
	return cfg
}

// transferRuleFor finds the first rule covering any of the user's roles.
func transferRuleFor(rules []transferRule, roleIDs []int16) *transferRule {
	for i := range rules {
		for _, rid := range roleIDs {
			if rules[i].RoleID == rid {
				return &rules[i]
			}
		}
	}
	return nil
}

func validWalletCurrency(c string) bool {
	return c == "coins" || c == "diamonds" || c == "beans"
}

// transferPolicyText is the human line senders see on the transfer screen.
func transferPolicyText(cfg transferCfg, rule *transferRule) string {
	if !cfg.ShowPolicy || rule == nil {
		return ""
	}
	parts := make([]string, 0, 4)
	if rule.FeeBps > 0 {
		parts = append(parts, fmt.Sprintf("A %s%% fee is deducted from every transfer.", bpsPercent(rule.FeeBps)))
	}
	parts = append(parts, fmt.Sprintf("You send %s; the receiver gets %s.", rule.Debit, rule.Credit))
	switch {
	case rule.MaxAmount > 0:
		parts = append(parts, fmt.Sprintf("Per transfer: %d – %d.", rule.MinAmount, rule.MaxAmount))
	case rule.MinAmount > 1:
		parts = append(parts, fmt.Sprintf("Minimum per transfer: %d.", rule.MinAmount))
	}
	if rule.WindowMax > 0 {
		parts = append(parts, fmt.Sprintf("Limit: %d per %d day(s).", rule.WindowMax, rule.WindowDays))
	}
	return strings.Join(parts, " ")
}

// saveControls persists a flat control set from a PUT body: validate, write
// to app_settings, refresh the in-process cache. Shared by the transfer and
// exchange settings panels.
func (h *handlers) saveControls(ctx context.Context, controls []sellerControl, req map[string]json.RawMessage) error {
	save := func(key string, v any) error {
		b, _ := json.Marshal(v)
		if err := h.store.UpsertSetting(ctx, key, b); err != nil {
			return err
		}
		h.settings.Put(key, b)
		return nil
	}
	for _, c := range controls {
		raw, ok := req[c.Name]
		if !ok {
			continue
		}
		switch c.Kind {
		case "bool":
			var b bool
			if err := json.Unmarshal(raw, &b); err != nil {
				return httpx.E(http.StatusBadRequest, "invalid_"+c.Name, c.Label+" must be true or false.")
			}
			if err := save(c.Key, b); err != nil {
				return err
			}
		case "int":
			var n int
			if err := json.Unmarshal(raw, &n); err != nil || n < c.Min || n > c.Max {
				return httpx.E(http.StatusBadRequest, "invalid_"+c.Name,
					fmt.Sprintf("%s must be between %d and %d.", c.Label, c.Min, c.Max))
			}
			if err := save(c.Key, n); err != nil {
				return err
			}
		default:
			var v string
			if err := json.Unmarshal(raw, &v); err != nil {
				return httpx.E(http.StatusBadRequest, "invalid_"+c.Name, c.Label+" must be a string.")
			}
			v = strings.TrimSpace(v)
			if c.Kind == "enum" {
				ok := false
				for _, o := range c.Enum {
					if v == o {
						ok = true
					}
				}
				if !ok {
					return httpx.E(http.StatusBadRequest, "invalid_"+c.Name,
						c.Label+" must be one of: "+strings.Join(c.Enum, ", ")+".")
				}
			}
			if err := save(c.Key, v); err != nil {
				return err
			}
		}
	}
	return nil
}

// adminTransferSettingsGet: GET /v1/admin/settings/transfer → {values, controls, rules}
func (h *handlers) adminTransferSettingsGet(w http.ResponseWriter, _ *http.Request, _ principal) {
	values := map[string]any{}
	schema := make([]map[string]any, 0, len(transferControls))
	for _, c := range transferControls {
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
	rules := []transferRule{}
	h.settings.JSON(settingTransferRules, &rules)
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"values": values, "controls": schema, "rules": rules,
	})
}

// adminTransferSettingsPut: PUT /v1/admin/settings/transfer
// {<control name>: value, ..., "rules": [...]} — rules replace the whole set.
func (h *handlers) adminTransferSettingsPut(w http.ResponseWriter, r *http.Request, p principal) {
	var req map[string]json.RawMessage
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if raw, ok := req["rules"]; ok {
		var rules []transferRule
		if err := json.Unmarshal(raw, &rules); err != nil || len(rules) > 100 {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_rules", "rules must be a list of up to 100 role rules."))
			return
		}
		for i := range rules {
			rl := &rules[i]
			if rl.WindowDays < 1 {
				rl.WindowDays = 1
			}
			if rl.MinAmount < 1 {
				rl.MinAmount = 1
			}
			switch {
			case rl.RoleID < 1:
				httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_rules", "Every rule needs a sender role."))
				return
			case !validWalletCurrency(rl.Debit) || !validWalletCurrency(rl.Credit):
				httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_rules",
					"Currencies must be coins, diamonds or beans."))
				return
			case rl.FeeBps < 0 || rl.FeeBps > 5000:
				httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_rules", "Fee must be between 0 and 5000 bps (50%)."))
				return
			case rl.MaxAmount < 0 || rl.WindowMax < 0 || rl.WindowDays > 365:
				httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_rules", "Limits must be zero or positive; windows at most 365 days."))
				return
			}
		}
		b, _ := json.Marshal(rules)
		if err := h.store.UpsertSetting(r.Context(), settingTransferRules, b); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settingTransferRules, b)
	}
	if err := h.saveControls(r.Context(), transferControls, req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.adminTransferSettingsGet(w, r, p)
}

// ─── shared pieces ───────────────────────────────────────────────────────────

func transferStatusName(code int16) string {
	switch code {
	case store.TransferPending:
		return "pending"
	case store.TransferDisputed:
		return "disputed"
	case store.TransferFailed:
		return "failed"
	default:
		return "completed"
	}
}

func transferStatusCode(name string) int16 {
	switch name {
	case "pending":
		return store.TransferPending
	case "completed":
		return store.TransferCompleted
	case "disputed":
		return store.TransferDisputed
	case "failed":
		return store.TransferFailed
	default:
		return 0
	}
}

func transferDisputeStatusName(code int16) string {
	switch code {
	case store.TransferDisputeResolved:
		return "resolved"
	case store.TransferDisputeDismissed:
		return "dismissed"
	default:
		return "open"
	}
}

func transferView(t store.TransferRecord) map[string]any {
	return map[string]any{
		"id": strconv.FormatInt(t.ID, 10), "sender_id": strconv.FormatInt(t.SenderID, 10),
		"receiver_id": strconv.FormatInt(t.ReceiverID, 10),
		"amount":      t.Amount, "received": t.Amount - t.FeeAmount,
		"debit_currency": t.DebitCurrency, "credit_currency": t.CreditCurrency,
		"fee_amount": t.FeeAmount,
		"note":       t.Note, "status": transferStatusName(t.Status), "status_note": t.StatusNote,
		"created_at_ms": t.CreatedAt.UnixMilli(), "updated_at_ms": t.UpdatedAt.UnixMilli(),
		"sender_username": t.SenderUsername, "sender_name": t.SenderName, "sender_avatar": t.SenderAvatar,
		"receiver_username": t.ReceiverUsername, "receiver_name": t.ReceiverName, "receiver_avatar": t.ReceiverAvatar,
	}
}

func transferDisputeView(d store.TransferDispute) map[string]any {
	out := map[string]any{
		"id": strconv.FormatInt(d.ID, 10), "transfer_id": strconv.FormatInt(d.TransferID, 10),
		"opener_id": strconv.FormatInt(d.OpenerID, 10), "against_id": strconv.FormatInt(d.AgainstID, 10),
		"reason": d.Reason, "status": transferDisputeStatusName(d.Status), "resolution": d.Resolution,
		"created_at_ms":    d.CreatedAt.UnixMilli(),
		"opener_username":  d.OpenerUsername, "opener_name": d.OpenerName, "opener_avatar": d.OpenerAvatar,
		"against_username": d.AgainstUsername, "against_name": d.AgainstName,
	}
	if d.ResolvedAt != nil {
		out["resolved_at_ms"] = d.ResolvedAt.UnixMilli()
	}
	return out
}

// resolveTransferFeeAccount finds where a fee lands: the configured username,
// else the platform (first administrator) account.
func (h *handlers) resolveTransferFeeAccount(ctx context.Context, feeReceiver string) (int64, error) {
	if u := strings.TrimSpace(feeReceiver); u != "" {
		if id, err := h.store.UserIDByUsername(ctx, u); err == nil && id > 0 {
			return id, nil
		}
	}
	return h.store.FirstUserWithRole(ctx, "administrator")
}

// requireTransferSender resolves the caller as an allowed sender: feature on,
// a rule covers one of their roles, and transfer.send is held (deny wins).
func (h *handlers) requireTransferSender(ctx context.Context, p principal) (transferCfg, *transferRule, error) {
	cfg := h.transferCfg()
	if !cfg.Enabled {
		return cfg, nil, httpx.E(http.StatusForbidden, "transfers_disabled", "Transfers are not enabled.")
	}
	roleIDs, err := h.store.UserActiveRoleIDs(ctx, p.UserID)
	if err != nil {
		return cfg, nil, err
	}
	rule := transferRuleFor(cfg.Rules, roleIDs)
	if rule == nil {
		return cfg, nil, httpx.E(http.StatusForbidden, "not_allowed", "Your role cannot make transfers.")
	}
	if !p.Grants.HasAny(permTransferSend) {
		return cfg, nil, httpx.E(http.StatusForbidden, "send_not_allowed",
			"Sending is not enabled for your account.")
	}
	return cfg, rule, nil
}

func roleIntersects(a []int16, b []int16) bool {
	for _, x := range a {
		for _, y := range b {
			if x == y {
				return true
			}
		}
	}
	return false
}

// ─── app: user side ──────────────────────────────────────────────────────────

// transferMe: GET /v1/transfer/me — drawer gate, my rule, limits, usage and
// totals in one read.
func (h *handlers) transferMe(w http.ResponseWriter, r *http.Request, p principal) {
	ctx := r.Context()
	cfg := h.transferCfg()
	var rule *transferRule
	if cfg.Enabled {
		roleIDs, err := h.store.UserActiveRoleIDs(ctx, p.UserID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		rule = transferRuleFor(cfg.Rules, roleIDs)
	}
	canSend := rule != nil && p.Grants.HasAny(permTransferSend)
	if !canSend {
		httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
			"enabled": cfg.Enabled, "can_send": false,
		})
		return
	}
	limits, err := h.store.GetTransferLimits(ctx, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	// The stricter of the role window and the per-user override applies;
	// show the user whichever one is in effect.
	windowMax, windowDays := rule.WindowMax, rule.WindowDays
	if limits.SendMax > 0 && (windowMax == 0 || limits.SendMax < windowMax) {
		windowMax, windowDays = limits.SendMax, limits.SendWindowDays
	}
	sent, received, err := h.store.TransferWindowUsage(ctx, p.UserID, windowDays, limits.RecvWindowDays)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	totals, err := h.store.GetTransferTotals(ctx, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	bal, err := h.store.GetBalance(ctx, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := map[string]any{
		"enabled": true, "can_send": true,
		"debit_currency": rule.Debit, "credit_currency": rule.Credit,
		"fee_bps":    rule.FeeBps,
		"min_amount": rule.MinAmount, "max_amount": rule.MaxAmount,
		"window_days": windowDays, "window_max": windowMax, "window_used": sent,
		"policy": transferPolicyText(cfg, rule),
		"totals": totals,
		"balance": map[string]int64{
			"coins": bal.Coins, "diamonds": bal.Diamonds, "beans": bal.Beans,
		},
	}
	if limits.RecvMax > 0 {
		out["recv_window_max"] = limits.RecvMax
		out["recv_window_days"] = limits.RecvWindowDays
		out["recv_window_used"] = received
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

// transferLookup: GET /v1/transfer/lookup?q= — receiver preview by id or
// username, including the receiver's remaining limit so nobody sends blind.
func (h *handlers) transferLookup(w http.ResponseWriter, r *http.Request, p principal) {
	ctx := r.Context()
	_, rule, err := h.requireTransferSender(ctx, p)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	u, err := h.store.SellerLookupUser(ctx, r.URL.Query().Get("q"))
	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "user_not_found", "No account matches that id or username."))
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := map[string]any{
		"user_id": strconv.FormatInt(u.UserID, 10), "username": u.Username,
		"full_name": u.FullName, "avatar_url": u.AvatarURL,
		"credit_currency": rule.Credit,
	}
	if len(rule.TargetRoleIDs) > 0 {
		roleIDs, err := h.store.UserActiveRoleIDs(ctx, u.UserID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		out["can_receive"] = roleIntersects(roleIDs, rule.TargetRoleIDs)
	} else {
		out["can_receive"] = true
	}
	limits, err := h.store.GetTransferLimits(ctx, u.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if limits.RecvMax > 0 {
		_, received, err := h.store.TransferWindowUsage(ctx, u.UserID, 1, limits.RecvWindowDays)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		remaining := limits.RecvMax - received
		if remaining < 0 {
			remaining = 0
		}
		out["recv_limit"] = limits.RecvMax
		out["recv_window_days"] = limits.RecvWindowDays
		out["recv_remaining"] = remaining
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

// transferSend: POST /v1/transfer/send {"to","amount","note","client_id"}
func (h *handlers) transferSend(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		To       string `json:"to"`
		Amount   int64  `json:"amount"`
		Note     string `json:"note"`
		ClientID string `json:"client_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	note := strings.TrimSpace(req.Note)
	idem := strings.TrimSpace(req.ClientID)
	switch {
	case req.Amount < 1:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_amount", "Enter an amount."))
		return
	case len(note) > maxTransferNote:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "note_too_long", "Keep the note under 300 characters."))
		return
	case idem == "" || len(idem) > 64:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_client_id", "client_id is required."))
		return
	}
	ctx := r.Context()
	cfg, rule, err := h.requireTransferSender(ctx, p)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	target, err := h.store.SellerLookupUser(ctx, req.To)
	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "user_not_found", "No account matches that id or username."))
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if target.UserID == p.UserID {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "self_send", "You cannot transfer to yourself."))
		return
	}
	if req.Amount < rule.MinAmount {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "below_minimum",
			fmt.Sprintf("The minimum per transfer is %d.", rule.MinAmount)))
		return
	}
	if rule.MaxAmount > 0 && req.Amount > rule.MaxAmount {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "above_maximum",
			fmt.Sprintf("The maximum per transfer is %d.", rule.MaxAmount)))
		return
	}
	if len(rule.TargetRoleIDs) > 0 {
		roleIDs, err := h.store.UserActiveRoleIDs(ctx, target.UserID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if !roleIntersects(roleIDs, rule.TargetRoleIDs) {
			httpx.WriteError(w, httpx.E(http.StatusForbidden, "receiver_not_allowed",
				"This account cannot receive transfers from your role."))
			return
		}
	}

	fee := req.Amount * rule.FeeBps / 10000
	if fee >= req.Amount {
		fee = 0
	}
	var feeAccount int64
	if fee > 0 {
		if feeAccount, err = h.resolveTransferFeeAccount(ctx, cfg.FeeReceiver); err != nil || feeAccount == 0 {
			fee = 0
		}
	}

	// The stricter of the role window and each party's override applies.
	senderLimits, err := h.store.GetTransferLimits(ctx, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	receiverLimits, err := h.store.GetTransferLimits(ctx, target.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	sendMax, sendDays := rule.WindowMax, rule.WindowDays
	if senderLimits.SendMax > 0 && (sendMax == 0 || senderLimits.SendMax < sendMax) {
		sendMax, sendDays = senderLimits.SendMax, senderLimits.SendWindowDays
	}

	t, bal, applied, err := h.store.TransferSend(ctx, store.TransferSendInput{
		ID:       h.ids(),
		EntryIDs: [3]int64{h.ids(), h.ids(), h.ids()},
		SenderID: p.UserID, ReceiverID: target.UserID, Amount: req.Amount,
		DebitCurrency: rule.Debit, CreditCurrency: rule.Credit,
		FeeAmount: fee, FeeReceiverID: feeAccount,
		Note:    note,
		IdemKey: "t" + strconv.FormatInt(p.UserID, 10) + ":" + idem,
		SendWindowMax: sendMax, SendWindowDays: sendDays,
		RecvWindowMax: receiverLimits.RecvMax, RecvWindowDays: receiverLimits.RecvWindowDays,
	})
	switch {
	case errors.Is(err, store.ErrInsufficientFunds):
		httpx.WriteError(w, httpx.E(http.StatusConflict, "insufficient_funds",
			fmt.Sprintf("Your balance does not cover %d %s.", req.Amount, rule.Debit)))
		return
	case errors.Is(err, store.ErrTransferSendCap):
		httpx.WriteError(w, httpx.E(http.StatusConflict, "send_limit",
			fmt.Sprintf("You can send at most %d per %d day(s).", sendMax, sendDays)))
		return
	case errors.Is(err, store.ErrTransferRecvCap):
		httpx.WriteError(w, httpx.E(http.StatusConflict, "receive_limit",
			"The receiver has reached their receiving limit for now."))
		return
	case err != nil:
		httpx.WriteError(w, err)
		return
	}
	if applied {
		h.profile.BalanceMoved(p.UserID, bal)
		if rb, rerr := h.store.GetBalance(ctx, target.UserID); rerr == nil {
			h.profile.BalanceMoved(target.UserID, rb)
		}
		if cfg.Notify != "off" {
			h.media.NotifyModeration(ctx, target.UserID, "transfer", "Transfer received",
				fmt.Sprintf("@%s sent you %d %s.", t.SenderUsername, t.Amount-t.FeeAmount, rule.Credit))
		}
	}
	httpx.WriteJSON(w, http.StatusOK, "Sent.", map[string]any{
		"transfer": transferView(t),
		"applied":  applied,
		"balance":  map[string]int64{"coins": bal.Coins, "diamonds": bal.Diamonds, "beans": bal.Beans},
	})
}

// transferHistory: GET /v1/transfer/history?direction=&status=&from=&to=&before=&limit=
// The caller's own sends and receipts (direction filters to one side).
func (h *handlers) transferHistory(w http.ResponseWriter, r *http.Request, p principal) {
	q := r.URL.Query()
	f := store.TransferFilter{
		Status: transferStatusCode(q.Get("status")),
		From:   sellerTimeParam(q.Get("from"), false),
		To:     sellerTimeParam(q.Get("to"), true),
		Limit:  pageOr(atoi(q.Get("limit")), 50),
	}
	f.BeforeID, _ = strconv.ParseInt(q.Get("before"), 10, 64)
	switch q.Get("direction") {
	case "sent":
		f.SenderID = p.UserID
	case "received":
		f.ReceiverID = p.UserID
	default:
		f.PartyID = p.UserID
	}
	rows, err := h.store.ListTransfers(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, t := range rows {
		out = append(out, transferView(t))
	}
	next := ""
	if n := len(rows); n > 0 && n >= f.Limit {
		next = strconv.FormatInt(rows[n-1].ID, 10)
	}
	httpx.WriteList(w, "OK", out, next)
}

// ─── disputes ────────────────────────────────────────────────────────────────

// transferDisputeAccess: parties always; managers/viewers for the console.
func (h *handlers) transferDisputeAccess(d store.TransferDispute, p principal) bool {
	if p.UserID == d.OpenerID || p.UserID == d.AgainstID {
		return true
	}
	return p.Grants.HasAny(permTransferManage) || p.Grants.HasAny(permTransferView)
}

// transferDisputeCreate: POST /v1/transfer-disputes {"transfer_id","reason"}
// Either party to a transfer can flag it ("wrong deduction", …); the record
// flips to disputed and the other side is the respondent.
func (h *handlers) transferDisputeCreate(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		TransferID string `json:"transfer_id"`
		Reason     string `json:"reason"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	reason := strings.TrimSpace(req.Reason)
	transferID, _ := strconv.ParseInt(strings.TrimSpace(req.TransferID), 10, 64)
	switch {
	case transferID <= 0:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_transfer", "Give the transaction id you are disputing."))
		return
	case reason == "" || len(reason) > 500:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_reason", "Describe the problem in up to 500 characters."))
		return
	}
	ctx := r.Context()
	t, err := h.store.GetTransfer(ctx, transferID)
	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "transfer_not_found", "No transaction matches that id."))
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if p.UserID != t.SenderID && p.UserID != t.ReceiverID {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "not_your_transfer", "You can only dispute your own transactions."))
		return
	}
	against := t.SenderID
	if p.UserID == t.SenderID {
		against = t.ReceiverID
	}
	d, err := h.store.CreateTransferDispute(ctx, store.TransferDispute{
		ID: h.ids(), TransferID: transferID, OpenerID: p.UserID, AgainstID: against, Reason: reason,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	// Seed the thread with the reason so the conversation reads complete.
	if _, err := h.store.AddTransferDisputeMessage(ctx, store.TransferDisputeMessage{
		ID: h.ids(), DisputeID: d.ID, SenderID: p.UserID, Body: reason,
	}); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.media.NotifyModeration(ctx, against, "transfer", "Dispute opened",
		fmt.Sprintf("@%s opened a dispute over transaction #%d.", d.OpenerUsername, transferID))
	httpx.WriteJSON(w, http.StatusCreated, "Dispute opened.", transferDisputeView(d))
}

// myTransferDisputes: GET /v1/transfer-disputes — every dispute I am part of.
func (h *handlers) myTransferDisputes(w http.ResponseWriter, r *http.Request, p principal) {
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	limit := pageOr(atoi(r.URL.Query().Get("limit")), 50)
	rows, err := h.store.ListTransferDisputes(r.Context(), store.TransferDisputeFilter{
		PartyID: p.UserID, BeforeID: before, Limit: limit,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, d := range rows {
		out = append(out, transferDisputeView(d))
	}
	next := ""
	if n := len(rows); n > 0 && n >= limit {
		next = strconv.FormatInt(rows[n-1].ID, 10)
	}
	httpx.WriteList(w, "OK", out, next)
}

// transferDisputeGet: GET /v1/transfer-disputes/{id} — detail, thread and the
// disputed transaction.
func (h *handlers) transferDisputeGet(w http.ResponseWriter, r *http.Request, p principal) {
	ctx := r.Context()
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	d, err := h.store.GetTransferDispute(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "dispute_not_found", "No dispute matches that id."))
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !h.transferDisputeAccess(d, p) {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "forbidden", "You cannot view that dispute."))
		return
	}
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	msgs, err := h.store.ListTransferDisputeMessages(ctx, d.ID, after, 100)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	mv := make([]map[string]any, 0, len(msgs))
	for _, m := range msgs {
		mv = append(mv, map[string]any{
			"id": strconv.FormatInt(m.ID, 10), "sender_id": strconv.FormatInt(m.SenderID, 10),
			"sender": m.Sender, "system": m.SenderID == 0, "body": m.Body,
			"created_at_ms": m.CreatedAt.UnixMilli(),
		})
	}
	out := map[string]any{"dispute": transferDisputeView(d), "messages": mv}
	if t, terr := h.store.GetTransfer(ctx, d.TransferID); terr == nil {
		out["transfer"] = transferView(t)
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

// transferDisputeMessage: POST /v1/transfer-disputes/{id}/messages
// {"body","as_system"} — as_system only for managers.
func (h *handlers) transferDisputeMessage(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		Body     string `json:"body"`
		AsSystem bool   `json:"as_system"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	body := strings.TrimSpace(req.Body)
	if body == "" || len(body) > 1000 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_body", "Write a message up to 1000 characters."))
		return
	}
	ctx := r.Context()
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	d, err := h.store.GetTransferDispute(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "dispute_not_found", "No dispute matches that id."))
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !h.transferDisputeAccess(d, p) {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "forbidden", "You cannot reply to that dispute."))
		return
	}
	if d.Status != store.TransferDisputeOpen {
		httpx.WriteError(w, httpx.E(http.StatusConflict, "dispute_closed", "This dispute is closed."))
		return
	}
	senderID := p.UserID
	if req.AsSystem && p.Grants.HasAny(permTransferManage) {
		senderID = 0
	}
	m, err := h.store.AddTransferDisputeMessage(ctx, store.TransferDisputeMessage{
		ID: h.ids(), DisputeID: d.ID, SenderID: senderID, Body: body,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	notify := d.OpenerID
	if p.UserID == d.OpenerID {
		notify = d.AgainstID
	}
	h.media.NotifyModeration(ctx, notify, "transfer", "Dispute reply",
		fmt.Sprintf("New message in dispute #%d.", d.ID))
	httpx.WriteJSON(w, http.StatusCreated, "Sent.", map[string]any{
		"id": strconv.FormatInt(m.ID, 10), "sender_id": strconv.FormatInt(m.SenderID, 10),
		"system": m.SenderID == 0, "body": m.Body, "created_at_ms": m.CreatedAt.UnixMilli(),
	})
}

// ─── admin ───────────────────────────────────────────────────────────────────

// adminTransfers: GET /v1/admin/transfers?sender=&receiver=&user=&status=&from=&to=&before=
func (h *handlers) adminTransfers(w http.ResponseWriter, r *http.Request, _ principal) {
	q := r.URL.Query()
	f := store.TransferFilter{
		Status: transferStatusCode(q.Get("status")),
		From:   sellerTimeParam(q.Get("from"), false),
		To:     sellerTimeParam(q.Get("to"), true),
		Limit:  pageOr(atoi(q.Get("limit")), 50),
	}
	f.SenderID, _ = strconv.ParseInt(q.Get("sender"), 10, 64)
	f.ReceiverID, _ = strconv.ParseInt(q.Get("receiver"), 10, 64)
	f.PartyID, _ = strconv.ParseInt(q.Get("user"), 10, 64)
	f.BeforeID, _ = strconv.ParseInt(q.Get("before"), 10, 64)
	rows, err := h.store.ListTransfers(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, t := range rows {
		out = append(out, transferView(t))
	}
	next := ""
	if n := len(rows); n > 0 && n >= f.Limit {
		next = strconv.FormatInt(rows[n-1].ID, 10)
	}
	httpx.WriteList(w, "OK", out, next)
}

// adminTransferStatus: POST /v1/admin/transfers/{id}/status {"status","note"}
func (h *handlers) adminTransferStatus(w http.ResponseWriter, r *http.Request, _ principal) {
	var req struct {
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	code := transferStatusCode(strings.TrimSpace(req.Status))
	if code == 0 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_status",
			"status must be pending, completed, disputed or failed."))
		return
	}
	ctx := r.Context()
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	t, err := h.store.SetTransferStatus(ctx, id, code, strings.TrimSpace(req.Note))
	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "transfer_not_found", "No transaction matches that id."))
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.media.NotifyModeration(ctx, t.SenderID, "transfer", "Transfer "+transferStatusName(code),
		fmt.Sprintf("Your transfer of %d to @%s is now %s.", t.Amount, t.ReceiverUsername, transferStatusName(code)))
	httpx.WriteJSON(w, http.StatusOK, "Saved.", transferView(t))
}

// adminTransferDisputes: GET /v1/admin/transfers/disputes?status=&user=&before=
func (h *handlers) adminTransferDisputes(w http.ResponseWriter, r *http.Request, _ principal) {
	q := r.URL.Query()
	var status int16
	switch q.Get("status") {
	case "open":
		status = store.TransferDisputeOpen
	case "resolved":
		status = store.TransferDisputeResolved
	case "dismissed":
		status = store.TransferDisputeDismissed
	}
	partyID, _ := strconv.ParseInt(q.Get("user"), 10, 64)
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit := pageOr(atoi(q.Get("limit")), 50)
	rows, err := h.store.ListTransferDisputes(r.Context(), store.TransferDisputeFilter{
		PartyID: partyID, Status: status, BeforeID: before, Limit: limit,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, d := range rows {
		out = append(out, transferDisputeView(d))
	}
	next := ""
	if n := len(rows); n > 0 && n >= limit {
		next = strconv.FormatInt(rows[n-1].ID, 10)
	}
	httpx.WriteList(w, "OK", out, next)
}

// adminTransferDisputeResolve: POST /v1/admin/transfers/disputes/{id}/resolve
// {"status":"resolved|dismissed","resolution","transfer_status":"completed|failed"?}
func (h *handlers) adminTransferDisputeResolve(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		Status         string `json:"status"`
		Resolution     string `json:"resolution"`
		TransferStatus string `json:"transfer_status"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	var status int16
	switch strings.TrimSpace(req.Status) {
	case "resolved":
		status = store.TransferDisputeResolved
	case "dismissed":
		status = store.TransferDisputeDismissed
	default:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_status", "status must be resolved or dismissed."))
		return
	}
	resolution := strings.TrimSpace(req.Resolution)
	if resolution == "" || len(resolution) > 1000 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_resolution",
			"Write a resolution note up to 1000 characters — both parties see it."))
		return
	}
	var recordStatus int16
	switch strings.TrimSpace(req.TransferStatus) {
	case "":
		recordStatus = 0
	case "completed":
		recordStatus = store.TransferCompleted
	case "failed":
		recordStatus = store.TransferFailed
	default:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_transfer_status",
			"transfer_status must be completed or failed (or omitted)."))
		return
	}
	ctx := r.Context()
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	d, err := h.store.ResolveTransferDispute(ctx, id, status, resolution, p.UserID, recordStatus)
	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "dispute_not_open", "No open dispute matches that id."))
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if _, err := h.store.AddTransferDisputeMessage(ctx, store.TransferDisputeMessage{
		ID: h.ids(), DisputeID: d.ID, SenderID: 0,
		Body: "Dispute " + transferDisputeStatusName(status) + ": " + resolution,
	}); err == nil {
		h.media.NotifyModeration(ctx, d.OpenerID, "transfer", "Dispute "+transferDisputeStatusName(status), resolution)
		h.media.NotifyModeration(ctx, d.AgainstID, "transfer", "Dispute "+transferDisputeStatusName(status), resolution)
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", transferDisputeView(d))
}

// adminTransferLimitsGet: GET /v1/admin/transfers/limits/{id}
func (h *handlers) adminTransferLimitsGet(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	l, err := h.store.GetTransferLimits(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", l)
}

// adminTransferLimitsPut: PUT /v1/admin/transfers/limits/{id}
// {send_max, send_window_days, recv_max, recv_window_days, note}
func (h *handlers) adminTransferLimitsPut(w http.ResponseWriter, r *http.Request, _ principal) {
	var req store.TransferLimits
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if req.SendWindowDays < 1 {
		req.SendWindowDays = 1
	}
	if req.RecvWindowDays < 1 {
		req.RecvWindowDays = 1
	}
	if req.SendMax < 0 || req.RecvMax < 0 || req.SendWindowDays > 365 || req.RecvWindowDays > 365 || len(req.Note) > 200 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_limits",
			"Caps must be zero or positive, windows 1–365 days, note up to 200 characters."))
		return
	}
	req.UserID = id
	if err := h.store.UpsertTransferLimits(r.Context(), req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	l, err := h.store.GetTransferLimits(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", l)
}

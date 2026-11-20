package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Coin sellers: members of console-flagged roles hold a float the console
// tops up and send it to users in-app. Everything configurable lives in the
// sellers control panel (sellerControls below) — adding a control later is
// one entry here; the dashboard renders the form from the schema it returns.

const (
	permSellersManage = "sellers.manage"
	permSellersView   = "sellers.view"
	permSellersSend   = "sellers.send"

	sellerMediaPrefix = "sp" // request payment screenshots live under sp/
	maxSellerNote     = 300
)

// ─── control panel ───────────────────────────────────────────────────────────

// sellerControl is one dashboard control: its storage key, wire name, type,
// default and bounds. GET /v1/admin/settings/sellers returns both the values
// and this schema, so the dashboard form grows with this table.
type sellerControl struct {
	Key   string
	Name  string
	Kind  string // bool | int | string | enum
	Label string
	Help  string
	Def   any
	Min   int
	Max   int
	Enum  []string
}

var sellerControls = []sellerControl{
	{Key: "sellers.enabled", Name: "enabled", Kind: "bool", Def: true,
		Label: "Sellers enabled", Help: "Master switch for the whole coin-seller feature."},
	{Key: "sellers.role_ids", Name: "role_ids", Kind: "string", Def: "",
		Label: "Seller roles", Help: "Comma-separated role ids whose active members are sellers."},
	{Key: "sellers.target_role_ids", Name: "target_role_ids", Kind: "string", Def: "",
		Label: "Allowed receiver roles", Help: "Comma-separated role ids sellers may send to. Empty = everyone."},
	{Key: "sellers.allow_self", Name: "allow_self", Kind: "bool", Def: true,
		Label: "Allow send to self", Help: "Let a seller top up their own account (seller float → their receiver currency). Off = block with “You cannot send to yourself.”"},
	{Key: "sellers.min_send", Name: "min_send", Kind: "int", Def: 10, Min: 1, Max: 100000000,
		Label: "Minimum per send", Help: "Smallest amount one send may move (per-seller override wins)."},
	{Key: "sellers.max_send", Name: "max_send", Kind: "int", Def: 0, Min: 0, Max: 1000000000,
		Label: "Maximum per send", Help: "Largest amount one send may move. 0 = unlimited (per-seller override wins)."},
	{Key: "sellers.max_per_user_day", Name: "max_per_user_day", Kind: "int", Def: 0, Min: 0, Max: 1000000000,
		Label: "Daily cap per receiver", Help: "Most one seller may send one user per day. 0 = unlimited."},
	{Key: "sellers.fee_bps", Name: "fee_bps", Kind: "int", Def: 0, Min: 0, Max: 5000,
		Label: "Transaction fee (bps)", Help: "Basis points deducted from each send (100 = 1%). The receiver gets amount minus fee."},
	{Key: "sellers.fee_receiver", Name: "fee_receiver", Kind: "string", Def: "",
		Label: "Fee receiver username", Help: "Account the fee lands on. Empty = the platform (administrator) account."},
	{Key: "sellers.debit_currency", Name: "debit_currency", Kind: "enum", Def: "beans", Enum: []string{"coins", "diamonds", "beans"},
		Label: "Seller balance currency", Help: "The currency the console tops up and sends deduct from."},
	{Key: "sellers.credit_currency", Name: "credit_currency", Kind: "enum", Def: "coins", Enum: []string{"coins", "diamonds", "beans"},
		Label: "Receiver currency", Help: "The currency receivers are credited in."},
	{Key: "sellers.notify", Name: "notify", Kind: "enum", Def: "system", Enum: []string{"system", "off"},
		Label: "Notify receiver", Help: "system = inbox notice plus push on every credit. off = silent."},
	{Key: "sellers.bonus_bps", Name: "bonus_bps", Kind: "int", Def: 0, Min: 0, Max: 5000,
		Label: "Upline bonus (bps)", Help: "Bonus minted to the seller's upline on each send (100 = 1%). 0 = no bonus."},
	{Key: "sellers.request_mode", Name: "request_mode", Kind: "enum", Def: "screenshot",
		Enum:  []string{"screenshot", "optional", "contact", "list"},
		Label: "Request mode", Help: "screenshot = in-app requests with required proof · optional = proof optional · contact = show contact details only · list = just list seller names."},
	{Key: "sellers.list_show_whatsapp", Name: "list_show_whatsapp", Kind: "bool", Def: true,
		Label: "List shows WhatsApp", Help: "Show each seller's WhatsApp number in the in-app list."},
	{Key: "sellers.list_show_account", Name: "list_show_account", Kind: "bool", Def: false,
		Label: "List shows account no.", Help: "Show each seller's payment account number in the in-app list."},
	{Key: "sellers.list_show_totals", Name: "list_show_totals", Kind: "bool", Def: false,
		Label: "List shows totals", Help: "Show each seller's completed sends count in the in-app list."},
	{Key: "sellers.show_policy", Name: "show_policy", Kind: "bool", Def: true,
		Label: "Show fee policy", Help: "Show users the fee and limits policy on the sellers screen."},
	{Key: "sellers.upline_disputes", Name: "upline_disputes", Kind: "bool", Def: false,
		Label: "Upline sees disputes", Help: "Let a seller's role upline read and reply to disputes against that seller."},
}

// sellerCfg is the control panel resolved to typed values.
type sellerCfg struct {
	Enabled          bool
	RoleIDs          []int16
	TargetRoleIDs    []int16
	AllowSelf        bool
	MinSend          int64
	MaxSend          int64
	MaxPerUserDay    int64
	FeeBps           int64
	FeeReceiver      string
	DebitCurrency    string
	CreditCurrency   string
	Notify           string
	BonusBps         int64
	RequestMode      string
	ListShowWhatsapp bool
	ListShowAccount  bool
	ListShowTotals   bool
	ShowPolicy       bool
	UplineDisputes   bool
}

func parseRoleIDList(s string) []int16 {
	out := make([]int16, 0, 4)
	for _, part := range strings.Split(s, ",") {
		if n, err := strconv.ParseInt(strings.TrimSpace(part), 10, 16); err == nil && n > 0 {
			out = append(out, int16(n))
		}
	}
	return out
}

func (h *handlers) sellerCfg() sellerCfg {
	return sellerCfg{
		Enabled:          h.settings.Bool("sellers.enabled", true),
		RoleIDs:          parseRoleIDList(h.settings.String("sellers.role_ids", "")),
		TargetRoleIDs:    parseRoleIDList(h.settings.String("sellers.target_role_ids", "")),
		AllowSelf:        h.settings.Bool("sellers.allow_self", true),
		MinSend:          int64(h.settings.Int("sellers.min_send", 10)),
		MaxSend:          int64(h.settings.Int("sellers.max_send", 0)),
		MaxPerUserDay:    int64(h.settings.Int("sellers.max_per_user_day", 0)),
		FeeBps:           int64(h.settings.Int("sellers.fee_bps", 0)),
		FeeReceiver:      h.settings.String("sellers.fee_receiver", ""),
		DebitCurrency:    h.settings.String("sellers.debit_currency", "beans"),
		CreditCurrency:   h.settings.String("sellers.credit_currency", "coins"),
		Notify:           h.settings.String("sellers.notify", "system"),
		BonusBps:         int64(h.settings.Int("sellers.bonus_bps", 0)),
		RequestMode:      h.settings.String("sellers.request_mode", "screenshot"),
		ListShowWhatsapp: h.settings.Bool("sellers.list_show_whatsapp", true),
		ListShowAccount:  h.settings.Bool("sellers.list_show_account", false),
		ListShowTotals:   h.settings.Bool("sellers.list_show_totals", false),
		ShowPolicy:       h.settings.Bool("sellers.show_policy", true),
		UplineDisputes:   h.settings.Bool("sellers.upline_disputes", false),
	}
}

func bpsPercent(bps int64) string {
	return strconv.FormatFloat(float64(bps)/100, 'f', -1, 64)
}

// sellerPolicyText is the one human line users see when the console turned
// the policy display on.
func sellerPolicyText(cfg sellerCfg) string {
	if !cfg.ShowPolicy {
		return ""
	}
	parts := make([]string, 0, 3)
	if cfg.FeeBps > 0 {
		parts = append(parts, fmt.Sprintf("A %s%% service fee is deducted from every recharge.", bpsPercent(cfg.FeeBps)))
	}
	parts = append(parts, fmt.Sprintf("You receive %s.", cfg.CreditCurrency))
	switch {
	case cfg.MaxSend > 0:
		parts = append(parts, fmt.Sprintf("Per recharge: %d – %d.", cfg.MinSend, cfg.MaxSend))
	case cfg.MinSend > 1:
		parts = append(parts, fmt.Sprintf("Minimum per recharge: %d.", cfg.MinSend))
	}
	if cfg.MaxPerUserDay > 0 {
		parts = append(parts, fmt.Sprintf("Daily limit per person: %d.", cfg.MaxPerUserDay))
	}
	return strings.Join(parts, " ")
}

// adminSellerSettingsGet: GET /v1/admin/settings/sellers → {values, controls}
func (h *handlers) adminSellerSettingsGet(w http.ResponseWriter, _ *http.Request, _ principal) {
	values := map[string]any{}
	schema := make([]map[string]any, 0, len(sellerControls))
	for _, c := range sellerControls {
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

// adminSellerSettingsPut: PUT /v1/admin/settings/sellers {<control name>: value, ...}
func (h *handlers) adminSellerSettingsPut(w http.ResponseWriter, r *http.Request, p principal) {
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
	for _, c := range sellerControls {
		raw, ok := req[c.Name]
		if !ok {
			continue
		}
		var err error
		switch c.Kind {
		case "bool":
			var b bool
			if err = json.Unmarshal(raw, &b); err != nil {
				httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_"+c.Name, c.Label+" must be true or false."))
				return
			}
			err = save(c.Key, b)
		case "int":
			var n int
			if err = json.Unmarshal(raw, &n); err != nil || n < c.Min || n > c.Max {
				httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_"+c.Name,
					fmt.Sprintf("%s must be between %d and %d.", c.Label, c.Min, c.Max)))
				return
			}
			err = save(c.Key, n)
		default:
			var s string
			if err = json.Unmarshal(raw, &s); err != nil || len(s) > 200 {
				httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_"+c.Name, c.Label+" must be a short text value."))
				return
			}
			s = strings.TrimSpace(s)
			if len(c.Enum) > 0 {
				okv := false
				for _, e := range c.Enum {
					if s == e {
						okv = true
						break
					}
				}
				if !okv {
					httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_"+c.Name,
						c.Label+" must be one of: "+strings.Join(c.Enum, ", ")+"."))
					return
				}
			}
			err = save(c.Key, s)
		}
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	h.adminSellerSettingsGet(w, r, p)
}

// ─── shared pieces ───────────────────────────────────────────────────────────

func sellerTransferStatusName(s int16) string {
	switch s {
	case store.SellerTransferPending:
		return "pending"
	case store.SellerTransferDisputed:
		return "disputed"
	case store.SellerTransferFailed:
		return "failed"
	default:
		return "completed"
	}
}

func sellerTransferStatusCode(name string) int16 {
	switch name {
	case "pending":
		return store.SellerTransferPending
	case "completed":
		return store.SellerTransferCompleted
	case "disputed":
		return store.SellerTransferDisputed
	case "failed":
		return store.SellerTransferFailed
	default:
		return 0
	}
}

func sellerRequestStatusName(s int16) string {
	switch s {
	case store.SellerReqApproved:
		return "approved"
	case store.SellerReqRejected:
		return "rejected"
	case store.SellerReqCancelled:
		return "cancelled"
	default:
		return "pending"
	}
}

func sellerDisputeStatusName(s int16) string {
	switch s {
	case store.SellerDisputeResolved:
		return "resolved"
	case store.SellerDisputeDismissed:
		return "dismissed"
	default:
		return "open"
	}
}

func (h *handlers) sellerTransferView(t store.SellerTransfer) map[string]any {
	out := map[string]any{
		"id": strconv.FormatInt(t.ID, 10), "seller_id": strconv.FormatInt(t.SellerID, 10),
		"receiver_id": strconv.FormatInt(t.ReceiverID, 10),
		"amount":      t.Amount, "received": t.Amount - t.FeeAmount,
		"debit_currency": t.DebitCurrency, "credit_currency": t.CreditCurrency,
		"fee_amount": t.FeeAmount, "bonus_amount": t.BonusAmount,
		"note": t.Note, "status": sellerTransferStatusName(t.Status), "status_note": t.StatusNote,
		"created_at_ms": t.CreatedAt.UnixMilli(), "updated_at_ms": t.UpdatedAt.UnixMilli(),
		"seller_username": t.SellerUsername, "seller_name": t.SellerName, "seller_avatar": t.SellerAvatar,
		"receiver_username": t.ReceiverUsername, "receiver_name": t.ReceiverName, "receiver_avatar": t.ReceiverAvatar,
	}
	if t.RequestID > 0 {
		out["request_id"] = strconv.FormatInt(t.RequestID, 10)
	}
	return out
}

func (h *handlers) sellerRequestView(q store.SellerRequest) map[string]any {
	out := map[string]any{
		"id": strconv.FormatInt(q.ID, 10), "seller_id": strconv.FormatInt(q.SellerID, 10),
		"user_id": strconv.FormatInt(q.UserID, 10), "amount": q.Amount,
		"note": q.Note, "status": sellerRequestStatusName(q.Status), "decision_note": q.DecisionNote,
		"created_at_ms": q.CreatedAt.UnixMilli(),
		"username":      q.Username, "full_name": q.FullName, "avatar_url": q.AvatarURL,
		"seller_username": q.SellerUsername, "seller_name": q.SellerName,
	}
	if q.ScreenshotKey != "" {
		out["screenshot_url"] = h.mediaURL(q.ScreenshotKey)
	}
	if q.TransferID > 0 {
		out["transfer_id"] = strconv.FormatInt(q.TransferID, 10)
	}
	if q.DecidedAt != nil {
		out["decided_at_ms"] = q.DecidedAt.UnixMilli()
	}
	return out
}

func (h *handlers) sellerDisputeView(d store.SellerDispute) map[string]any {
	out := map[string]any{
		"id": strconv.FormatInt(d.ID, 10), "seller_id": strconv.FormatInt(d.SellerID, 10),
		"user_id": strconv.FormatInt(d.UserID, 10), "reason": d.Reason,
		"status": sellerDisputeStatusName(d.Status), "resolution": d.Resolution,
		"created_at_ms": d.CreatedAt.UnixMilli(),
		"username":      d.Username, "full_name": d.FullName, "avatar_url": d.AvatarURL,
		"seller_username": d.SellerUsername, "seller_name": d.SellerName,
	}
	if d.TransferID > 0 {
		out["transfer_id"] = strconv.FormatInt(d.TransferID, 10)
	}
	if d.ResolvedAt != nil {
		out["resolved_at_ms"] = d.ResolvedAt.UnixMilli()
	}
	return out
}

func sellerDisputeMessageView(m store.SellerDisputeMessage) map[string]any {
	return map[string]any{
		"id": strconv.FormatInt(m.ID, 10), "sender_id": strconv.FormatInt(m.SenderID, 10),
		"sender": m.Sender, "system": m.SenderID == 0, "body": m.Body,
		"created_at_ms": m.CreatedAt.UnixMilli(),
	}
}

// sellerTimeParam accepts "2006-01-02" (end bumps to the day after, so the
// range is inclusive) or RFC3339; empty or unparsable reads as zero.
func sellerTimeParam(s string, end bool) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		if end {
			t = t.Add(24 * time.Hour)
		}
		return t
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	return time.Time{}
}

// resolveSellerFeeAccount finds where the fee lands: the configured username,
// else the platform (first administrator) account.
func (h *handlers) resolveSellerFeeAccount(ctx context.Context, cfg sellerCfg) (int64, error) {
	if u := strings.TrimSpace(cfg.FeeReceiver); u != "" {
		if id, err := h.store.UserIDByUsername(ctx, u); err == nil && id > 0 {
			return id, nil
		}
	}
	return h.store.FirstUserWithRole(ctx, "administrator")
}

// ─── the send itself (app send + request approval share it) ──────────────────

// performSellerSend validates limits and policy, prices the fee and bonus and
// runs the idempotent ledger transaction. The returned error is ready to
// write.
func (h *handlers) performSellerSend(ctx context.Context, cfg sellerCfg, prof store.SellerProfile,
	sellerID, receiverID, amount int64, note, idem string, requestID int64) (store.SellerTransfer, store.Balance, bool, error) {

	if receiverID == sellerID && !cfg.AllowSelf {
		return store.SellerTransfer{}, store.Balance{}, false,
			httpx.E(http.StatusBadRequest, "self_send", "You cannot send to yourself.")
	}
	minSend, maxSend := cfg.MinSend, cfg.MaxSend
	if prof.MinSend > 0 {
		minSend = prof.MinSend
	}
	if prof.MaxSend > 0 {
		maxSend = prof.MaxSend
	}
	if amount < minSend {
		return store.SellerTransfer{}, store.Balance{}, false,
			httpx.E(http.StatusBadRequest, "below_minimum", fmt.Sprintf("The minimum per send is %d.", minSend))
	}
	if maxSend > 0 && amount > maxSend {
		return store.SellerTransfer{}, store.Balance{}, false,
			httpx.E(http.StatusBadRequest, "above_maximum", fmt.Sprintf("The maximum per send is %d.", maxSend))
	}
	if len(cfg.TargetRoleIDs) > 0 {
		roleIDs, err := h.store.UserActiveRoleIDs(ctx, receiverID)
		if err != nil {
			return store.SellerTransfer{}, store.Balance{}, false, err
		}
		allowed := false
		for _, rid := range roleIDs {
			for _, t := range cfg.TargetRoleIDs {
				if rid == t {
					allowed = true
				}
			}
		}
		if !allowed {
			return store.SellerTransfer{}, store.Balance{}, false,
				httpx.E(http.StatusForbidden, "receiver_not_allowed", "This account cannot receive seller top-ups because its current role is not allowed. Ask an admin to add this user's role in Seller settings → Allowed receiver roles, or leave that setting empty to allow everyone.")
		}
	}

	fee := amount * cfg.FeeBps / 10000
	if fee >= amount {
		fee = 0
	}
	var feeAccount int64
	if fee > 0 {
		var err error
		if feeAccount, err = h.resolveSellerFeeAccount(ctx, cfg); err != nil || feeAccount == 0 {
			fee = 0
		}
	}
	bonus := amount * cfg.BonusBps / 10000
	var bonusAccount int64
	if bonus > 0 {
		if up, err := h.store.SellerUplineUser(ctx, sellerID); err == nil && up > 0 && up != sellerID {
			bonusAccount = up
		} else {
			bonus = 0
		}
	}

	in := store.SellerSendInput{
		ID:       h.ids(),
		EntryIDs: [4]int64{h.ids(), h.ids(), h.ids(), h.ids()},
		SellerID: sellerID, ReceiverID: receiverID, Amount: amount,
		DebitCurrency: cfg.DebitCurrency, CreditCurrency: cfg.CreditCurrency,
		FeeAmount: fee, FeeReceiverID: feeAccount,
		BonusAmount: bonus, BonusReceiverID: bonusAccount,
		Note: note, RequestID: requestID, IdemKey: idem,
		MaxPerUserDay: cfg.MaxPerUserDay,
	}
	t, bal, applied, err := h.store.SellerSend(ctx, in)
	switch {
	case errors.Is(err, store.ErrInsufficientFunds):
		return t, bal, false, httpx.E(http.StatusConflict, "insufficient_funds",
			fmt.Sprintf("Your balance does not cover %d %s.", amount, cfg.DebitCurrency))
	case errors.Is(err, store.ErrSellerDailyCap):
		return t, bal, false, httpx.E(http.StatusConflict, "daily_cap",
			fmt.Sprintf("You can send this person at most %d per day.", cfg.MaxPerUserDay))
	case err != nil:
		return t, bal, false, err
	}
	if applied {
		h.profile.BalanceMoved(sellerID, bal)
		if rb, rerr := h.store.GetBalance(ctx, receiverID); rerr == nil {
			h.profile.BalanceMoved(receiverID, rb)
		}
		if cfg.Notify != "off" {
			h.media.NotifyModeration(ctx, receiverID, "seller", "Recharge received",
				fmt.Sprintf("@%s sent you %d %s.", t.SellerUsername, t.Amount-t.FeeAmount, cfg.CreditCurrency))
		}
	}
	return t, bal, applied, nil
}

// requireSeller resolves the caller as an active seller or writes the error.
func (h *handlers) requireSeller(ctx context.Context, p principal) (sellerCfg, store.SellerProfile, error) {
	cfg := h.sellerCfg()
	if !cfg.Enabled {
		return cfg, store.SellerProfile{}, httpx.E(http.StatusForbidden, "sellers_disabled", "Coin sellers are not enabled.")
	}
	ok, err := h.store.IsSellerMember(ctx, p.UserID, cfg.RoleIDs)
	if err != nil {
		return cfg, store.SellerProfile{}, err
	}
	if !ok {
		return cfg, store.SellerProfile{}, httpx.E(http.StatusForbidden, "not_seller", "You are not a coin seller.")
	}
	prof, err := h.store.GetSellerProfile(ctx, p.UserID)
	if err != nil {
		return cfg, prof, err
	}
	if !prof.Active {
		return cfg, prof, httpx.E(http.StatusForbidden, "seller_inactive", "Your seller account is inactive.")
	}
	return cfg, prof, nil
}

// ─── app: the seller's own screens ───────────────────────────────────────────

// sellerMe: GET /v1/seller/me — drawer gate plus the Overview tab in one read.
func (h *handlers) sellerMe(w http.ResponseWriter, r *http.Request, p principal) {
	ctx := r.Context()
	cfg := h.sellerCfg()
	isSeller := false
	if cfg.Enabled {
		var err error
		if isSeller, err = h.store.IsSellerMember(ctx, p.UserID, cfg.RoleIDs); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	enabled := cfg.Enabled && len(cfg.RoleIDs) > 0
	if !isSeller {
		httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"is_seller": false, "sellers_enabled": enabled})
		return
	}
	prof, err := h.store.GetSellerProfile(ctx, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	totals, err := h.store.GetSellerTotals(ctx, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	bal, err := h.store.GetBalance(ctx, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	minSend, maxSend := cfg.MinSend, cfg.MaxSend
	if prof.MinSend > 0 {
		minSend = prof.MinSend
	}
	if prof.MaxSend > 0 {
		maxSend = prof.MaxSend
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"is_seller":       true,
		"sellers_enabled": enabled,
		"active":          prof.Active,
		"can_send":        prof.Active && p.Grants.CanSlug(permSellersSend, store.ScopeGlobal, 0),
		"whatsapp":        prof.Whatsapp, "account_no": prof.AccountNo,
		"payroll_enabled": prof.Active && prof.PayrollEnabled && len(prof.PayrollCountryIDs) > 0,
		"payroll_country_ids": prof.PayrollCountryIDs,
		"min_send":        minSend, "max_send": maxSend, "max_per_user_day": cfg.MaxPerUserDay,
		"fee_bps": cfg.FeeBps, "bonus_bps": cfg.BonusBps,
		"debit_currency": cfg.DebitCurrency, "credit_currency": cfg.CreditCurrency,
		"policy": sellerPolicyText(cfg),
		"totals": totals,
		"balance": map[string]int64{
			"coins": bal.Coins, "diamonds": bal.Diamonds, "beans": bal.Beans,
		},
	})
}

// sellerLookup: GET /v1/seller/lookup?q= — receiver preview by id or username.
func (h *handlers) sellerLookup(w http.ResponseWriter, r *http.Request, p principal) {
	if _, _, err := h.requireSeller(r.Context(), p); err != nil {
		httpx.WriteError(w, err)
		return
	}
	u, err := h.store.SellerLookupUser(r.Context(), r.URL.Query().Get("q"))
	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "user_not_found", "No account matches that id or username."))
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", u)
}

// sellerSend: POST /v1/seller/send {"to","amount","note","client_id"}
func (h *handlers) sellerSend(w http.ResponseWriter, r *http.Request, p principal) {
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
	case len(note) > maxSellerNote:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "note_too_long", "Keep the note under 300 characters."))
		return
	case idem == "" || len(idem) > 64:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_client_id", "client_id is required."))
		return
	}
	ctx := r.Context()
	cfg, prof, err := h.requireSeller(ctx, p)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !p.Grants.CanSlug(permSellersSend, store.ScopeGlobal, 0) {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "send_not_allowed",
			"Sending is not enabled for your account yet."))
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
	t, bal, applied, err := h.performSellerSend(ctx, cfg, prof, p.UserID, target.UserID, req.Amount,
		note, "s"+strconv.FormatInt(p.UserID, 10)+":"+idem, 0)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Sent.", map[string]any{
		"transfer": h.sellerTransferView(t),
		"applied":  applied,
		"balance":  map[string]int64{"coins": bal.Coins, "diamonds": bal.Diamonds, "beans": bal.Beans},
	})
}

// sellerTransfers: GET /v1/seller/transfers?status=&from=&to=&before=&limit=
func (h *handlers) sellerTransfers(w http.ResponseWriter, r *http.Request, p principal) {
	if _, _, err := h.requireSeller(r.Context(), p); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.writeSellerTransfers(w, r, p.UserID, 0)
}

func (h *handlers) writeSellerTransfers(w http.ResponseWriter, r *http.Request, sellerID, receiverID int64) {
	q := r.URL.Query()
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	rows, err := h.store.ListSellerTransfers(r.Context(), store.SellerTransferFilter{
		SellerID:   sellerID,
		ReceiverID: receiverID,
		Status:     sellerTransferStatusCode(q.Get("status")),
		From:       sellerTimeParam(q.Get("from"), false),
		To:         sellerTimeParam(q.Get("to"), true),
		BeforeID:   before,
		Limit:      pageOr(atoi(q.Get("limit")), 50),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, t := range rows {
		out = append(out, h.sellerTransferView(t))
	}
	next := ""
	if n := len(rows); n > 0 && n >= pageOr(atoi(q.Get("limit")), 50) {
		next = strconv.FormatInt(rows[n-1].ID, 10)
	}
	httpx.WriteList(w, "OK", out, next)
}

// sellerTeam: GET /v1/seller/team — the role downline, read-only.
func (h *handlers) sellerTeam(w http.ResponseWriter, r *http.Request, p principal) {
	if _, _, err := h.requireSeller(r.Context(), p); err != nil {
		httpx.WriteError(w, err)
		return
	}
	rows, err := h.store.SellerTeam(r.Context(), p.UserID, pageOr(atoi(r.URL.Query().Get("limit")), 200))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"team": rows, "count": len(rows)})
}

// sellerRequests: GET /v1/seller/requests?status=&before= — requests to me.
func (h *handlers) sellerRequests(w http.ResponseWriter, r *http.Request, p principal) {
	if _, _, err := h.requireSeller(r.Context(), p); err != nil {
		httpx.WriteError(w, err)
		return
	}
	q := r.URL.Query()
	var status int16
	switch q.Get("status") {
	case "pending":
		status = store.SellerReqPending
	case "approved":
		status = store.SellerReqApproved
	case "rejected":
		status = store.SellerReqRejected
	}
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	rows, err := h.store.ListSellerRequests(r.Context(), store.SellerRequestFilter{
		SellerID: p.UserID, Status: status, BeforeID: before, Limit: pageOr(atoi(q.Get("limit")), 50),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, q := range rows {
		out = append(out, h.sellerRequestView(q))
	}
	next := ""
	if n := len(rows); n > 0 && n >= pageOr(atoi(r.URL.Query().Get("limit")), 50) {
		next = strconv.FormatInt(rows[n-1].ID, 10)
	}
	httpx.WriteList(w, "OK", out, next)
}

// sellerRequestDecide approves (sends the money, idempotent on the request
// id) or rejects one pending request addressed to the caller.
func (h *handlers) sellerRequestDecide(approve bool) authedHandler {
	return func(w http.ResponseWriter, r *http.Request, p principal) {
		var req struct {
			Note string `json:"note"`
		}
		if r.ContentLength > 0 {
			if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
				httpx.WriteError(w, err)
				return
			}
		}
		ctx := r.Context()
		cfg, prof, err := h.requireSeller(ctx, p)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		id, err := pathBigID(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		sr, err := h.store.GetSellerRequest(ctx, id)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		if sr.SellerID != p.UserID {
			httpx.WriteError(w, httpx.E(http.StatusForbidden, "forbidden", "That request is not addressed to you."))
			return
		}
		if sr.Status != store.SellerReqPending {
			httpx.WriteError(w, httpx.E(http.StatusConflict, "already_decided", "That request was already decided."))
			return
		}
		note := strings.TrimSpace(req.Note)
		if !approve {
			out, err := h.store.DecideSellerRequest(ctx, id, p.UserID, store.SellerReqRejected, note, 0)
			if err != nil {
				httpx.WriteError(w, sellerDecideErr(err))
				return
			}
			h.media.NotifyModeration(ctx, sr.UserID, "seller", "Request declined",
				fmt.Sprintf("@%s declined your recharge request of %d.", sr.SellerUsername, sr.Amount))
			httpx.WriteJSON(w, http.StatusOK, "Rejected.", h.sellerRequestView(out))
			return
		}
		if !p.Grants.CanSlug(permSellersSend, store.ScopeGlobal, 0) {
			httpx.WriteError(w, httpx.E(http.StatusForbidden, "send_not_allowed",
				"Sending is not enabled for your account yet."))
			return
		}
		// The idem key is the request id: a retried approve never double-sends.
		t, _, _, err := h.performSellerSend(ctx, cfg, prof, p.UserID, sr.UserID, sr.Amount,
			"Request #"+strconv.FormatInt(sr.ID, 10), "sreq:"+strconv.FormatInt(sr.ID, 10), sr.ID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		out, err := h.store.DecideSellerRequest(ctx, id, p.UserID, store.SellerReqApproved, note, t.ID)
		if err != nil {
			httpx.WriteError(w, sellerDecideErr(err))
			return
		}
		httpx.WriteJSON(w, http.StatusOK, "Approved.", map[string]any{
			"request": h.sellerRequestView(out), "transfer": h.sellerTransferView(t),
		})
	}
}

func sellerDecideErr(err error) error {
	if errors.Is(err, store.ErrSellerRequestDecided) {
		return httpx.E(http.StatusConflict, "already_decided", "That request was already decided.")
	}
	return err
}

// ─── app: the user side ──────────────────────────────────────────────────────

// sellersPublic: GET /v1/sellers — the list users browse, shaped entirely by
// the control panel (request mode, which fields show, the policy line).
// payroll_enabled is true only when the viewer's country is in that seller's
// payroll_country_ids (empty list = nobody).
func (h *handlers) sellersPublic(w http.ResponseWriter, r *http.Request, p principal) {
	cfg := h.sellerCfg()
	if !cfg.Enabled {
		httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"enabled": false, "sellers": []any{}})
		return
	}
	ctx := r.Context()
	viewerCountry, err := h.store.UserCountry(ctx, p.UserID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, err)
		return
	}
	rows, err := h.store.ListSellers(ctx, cfg.RoleIDs, r.URL.Query().Get("q"), true, 100)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	listOnly := cfg.RequestMode == "list"
	out := make([]map[string]any, 0, len(rows))
	for _, s := range rows {
		v := map[string]any{
			"user_id": strconv.FormatInt(s.UserID, 10), "username": s.Username,
			"full_name": s.FullName, "avatar_url": s.AvatarURL,
			"payroll_enabled": s.PayrollForCountry(viewerCountry),
		}
		if !listOnly {
			if cfg.ListShowWhatsapp && s.Whatsapp != "" {
				v["whatsapp"] = s.Whatsapp
			}
			if cfg.ListShowAccount && s.AccountNo != "" {
				v["account_no"] = s.AccountNo
			}
			if cfg.ListShowTotals {
				v["sent_count"] = s.SentCount
			}
		}
		out = append(out, v)
	}
	pol := h.withdrawPolicy()
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"enabled":             true,
		"sellers":             out,
		"request_mode":        cfg.RequestMode,
		"can_request":         cfg.RequestMode == "screenshot" || cfg.RequestMode == "optional",
		"screenshot_required": cfg.RequestMode == "screenshot",
		"policy":              sellerPolicyText(cfg),
		"credit_currency":     cfg.CreditCurrency,
		"min_send":            cfg.MinSend,
		"max_send":            cfg.MaxSend,
		"payroll": map[string]any{
			"window":       withdrawWindowView(pol),
			"min_diamonds": pol.MinDiamonds,
			"max_diamonds": pol.MaxDiamonds,
		},
	})
}

// sellerProofUpload: PUT /v1/sellers/proof?ext= — the payment screenshot.
func (h *handlers) sellerProofUpload(w http.ResponseWriter, r *http.Request, p principal) {
	if h.gifts == nil || h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "storage_unavailable",
			"File storage is not available on this server."))
		return
	}
	mime := r.Header.Get("Content-Type")
	ext := r.URL.Query().Get("ext")
	body := http.MaxBytesReader(w, r.Body, h.gifts.MaxBytes()+1024)
	defer body.Close()
	key, outMime, err := h.gifts.PutPrefixed(r.Context(), sellerMediaPrefix, h.ids(),
		"u"+strconv.FormatInt(p.UserID, 10), mime, ext, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Uploaded.", map[string]any{"key": key, "mime": outMime, "url": h.mediaURL(key)})
}

// sellerRequestCreate: POST /v1/sellers/{id}/request {"amount","screenshot_key","note","client_id"}
func (h *handlers) sellerRequestCreate(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		Amount        int64  `json:"amount"`
		ScreenshotKey string `json:"screenshot_key"`
		Note          string `json:"note"`
		ClientID      string `json:"client_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	cfg := h.sellerCfg()
	if !cfg.Enabled || (cfg.RequestMode != "screenshot" && cfg.RequestMode != "optional") {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "requests_disabled",
			"Recharge requests are not enabled. Contact the seller directly."))
		return
	}
	shot := strings.TrimSpace(req.ScreenshotKey)
	note := strings.TrimSpace(req.Note)
	idem := strings.TrimSpace(req.ClientID)
	switch {
	case req.Amount < 1:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_amount", "Enter an amount."))
		return
	case cfg.RequestMode == "screenshot" && shot == "":
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "missing_screenshot", "Attach a screenshot of your payment."))
		return
	case shot != "" && (len(shot) > 300 || !strings.HasPrefix(shot, sellerMediaPrefix+"/")):
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_screenshot", "Upload the screenshot again."))
		return
	case len(note) > maxSellerNote:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "note_too_long", "Keep the note under 300 characters."))
		return
	case idem == "" || len(idem) > 64:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_client_id", "client_id is required."))
		return
	}
	ctx := r.Context()
	sellerID, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ok, err := h.store.IsSellerMember(ctx, sellerID, cfg.RoleIDs)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	prof, perr := h.store.GetSellerProfile(ctx, sellerID)
	if perr != nil {
		httpx.WriteError(w, perr)
		return
	}
	if !ok || !prof.Active || sellerID == p.UserID {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "seller_unavailable", "That seller is not available."))
		return
	}
	out, err := h.store.CreateSellerRequest(ctx, store.SellerRequest{
		ID: h.ids(), SellerID: sellerID, UserID: p.UserID,
		Amount: req.Amount, ScreenshotKey: shot, Note: note,
	}, "u"+strconv.FormatInt(p.UserID, 10)+":"+idem)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.media.NotifyModeration(ctx, sellerID, "seller", "New recharge request",
		fmt.Sprintf("@%s requested a recharge of %d.", out.Username, out.Amount))
	httpx.WriteJSON(w, http.StatusCreated, "Request sent.", h.sellerRequestView(out))
}

// mySellerRequests: GET /v1/me/seller-requests — the user's own requests.
func (h *handlers) mySellerRequests(w http.ResponseWriter, r *http.Request, p principal) {
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	rows, err := h.store.ListSellerRequests(r.Context(), store.SellerRequestFilter{
		UserID: p.UserID, BeforeID: before, Limit: pageOr(atoi(r.URL.Query().Get("limit")), 50),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, q := range rows {
		out = append(out, h.sellerRequestView(q))
	}
	next := ""
	if n := len(rows); n > 0 && n >= pageOr(atoi(r.URL.Query().Get("limit")), 50) {
		next = strconv.FormatInt(rows[n-1].ID, 10)
	}
	httpx.WriteList(w, "OK", out, next)
}

// ─── disputes ────────────────────────────────────────────────────────────────

// sellerDisputeAccess: the filer, the seller, the console, and — when the
// console allows it — the seller's role upline.
func (h *handlers) sellerDisputeAccess(ctx context.Context, d store.SellerDispute, p principal) (bool, error) {
	if p.UserID == d.UserID || p.UserID == d.SellerID {
		return true, nil
	}
	if p.Grants.CanSlug(permSellersManage, store.ScopeGlobal, 0) ||
		p.Grants.CanSlug(permSellersView, store.ScopeGlobal, 0) {
		return true, nil
	}
	if h.sellerCfg().UplineDisputes {
		return h.store.IsSellerUpline(ctx, p.UserID, d.SellerID)
	}
	return false, nil
}

// sellerDisputeCreate: POST /v1/seller-disputes {"transfer_id"|"seller_id","reason"}
func (h *handlers) sellerDisputeCreate(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		TransferID string `json:"transfer_id"`
		SellerID   string `json:"seller_id"`
		Reason     string `json:"reason"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" || len(reason) > 1000 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_reason", "Describe the problem (up to 1000 characters)."))
		return
	}
	ctx := r.Context()
	transferID, _ := strconv.ParseInt(strings.TrimSpace(req.TransferID), 10, 64)
	sellerID, _ := strconv.ParseInt(strings.TrimSpace(req.SellerID), 10, 64)
	if transferID > 0 {
		t, err := h.store.GetSellerTransfer(ctx, transferID)
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "transfer_not_found", "That transaction was not found."))
			return
		}
		if t.ReceiverID != p.UserID {
			httpx.WriteError(w, httpx.E(http.StatusForbidden, "forbidden", "You can only dispute your own transactions."))
			return
		}
		sellerID = t.SellerID
	}
	if sellerID <= 0 || sellerID == p.UserID {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_seller", "Pick the seller the dispute is against."))
		return
	}
	d, err := h.store.CreateSellerDispute(ctx, store.SellerDispute{
		ID: h.ids(), TransferID: transferID, SellerID: sellerID, UserID: p.UserID, Reason: reason,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if _, err := h.store.AddSellerDisputeMessage(ctx, store.SellerDisputeMessage{
		ID: h.ids(), DisputeID: d.ID, SenderID: p.UserID, Body: reason,
	}); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.media.NotifyModeration(ctx, sellerID, "seller", "Dispute opened",
		fmt.Sprintf("@%s opened a dispute against you.", d.Username))
	httpx.WriteJSON(w, http.StatusCreated, "Dispute opened.", h.sellerDisputeView(d))
}

// mySellerDisputes: GET /v1/seller-disputes — every dispute I am part of,
// as filer or as the seller.
func (h *handlers) mySellerDisputes(w http.ResponseWriter, r *http.Request, p principal) {
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	rows, err := h.store.ListSellerDisputes(r.Context(), store.SellerDisputeFilter{
		PartyID: p.UserID, BeforeID: before, Limit: pageOr(atoi(r.URL.Query().Get("limit")), 50),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, d := range rows {
		out = append(out, h.sellerDisputeView(d))
	}
	next := ""
	if n := len(rows); n > 0 && n >= pageOr(atoi(r.URL.Query().Get("limit")), 50) {
		next = strconv.FormatInt(rows[n-1].ID, 10)
	}
	httpx.WriteList(w, "OK", out, next)
}

// sellerDisputeGet: GET /v1/seller-disputes/{id} — detail, thread and the
// disputed transaction.
func (h *handlers) sellerDisputeGet(w http.ResponseWriter, r *http.Request, p principal) {
	ctx := r.Context()
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	d, err := h.store.GetSellerDispute(ctx, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ok, err := h.sellerDisputeAccess(ctx, d, p)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !ok {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "forbidden", "You cannot view that dispute."))
		return
	}
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	msgs, err := h.store.ListSellerDisputeMessages(ctx, d.ID, after, 100)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	mv := make([]map[string]any, 0, len(msgs))
	for _, m := range msgs {
		mv = append(mv, sellerDisputeMessageView(m))
	}
	out := map[string]any{"dispute": h.sellerDisputeView(d), "messages": mv}
	if d.TransferID > 0 {
		if t, terr := h.store.GetSellerTransfer(ctx, d.TransferID); terr == nil {
			out["transfer"] = h.sellerTransferView(t)
		}
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

// sellerDisputeMessage: POST /v1/seller-disputes/{id}/messages {"body"}
func (h *handlers) sellerDisputeMessage(w http.ResponseWriter, r *http.Request, p principal) {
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
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_body", "Write a message (up to 1000 characters)."))
		return
	}
	ctx := r.Context()
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	d, err := h.store.GetSellerDispute(ctx, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ok, err := h.sellerDisputeAccess(ctx, d, p)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !ok {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "forbidden", "You cannot write in that dispute."))
		return
	}
	if d.Status != store.SellerDisputeOpen {
		httpx.WriteError(w, httpx.E(http.StatusConflict, "dispute_closed", "That dispute is closed."))
		return
	}
	sender := p.UserID
	if req.AsSystem && p.Grants.CanSlug(permSellersManage, store.ScopeGlobal, 0) {
		sender = 0 // the console speaking as the system
	}
	m, err := h.store.AddSellerDisputeMessage(ctx, store.SellerDisputeMessage{
		ID: h.ids(), DisputeID: d.ID, SenderID: sender, Body: body,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	// Tell the other party (not the writer) there is a reply.
	notify := d.UserID
	if p.UserID == d.UserID {
		notify = d.SellerID
	}
	h.media.NotifyModeration(ctx, notify, "seller", "Dispute reply",
		fmt.Sprintf("New message in dispute #%d.", d.ID))
	httpx.WriteJSON(w, http.StatusCreated, "Sent.", sellerDisputeMessageView(m))
}

// ─── admin: console handlers ─────────────────────────────────────────────────

// adminSellers: GET /v1/admin/sellers?q=&active=&limit=
func (h *handlers) adminSellers(w http.ResponseWriter, r *http.Request, _ principal) {
	cfg := h.sellerCfg()
	q := r.URL.Query()
	rows, err := h.store.ListSellers(r.Context(), cfg.RoleIDs, q.Get("q"), q.Get("active") == "true",
		pageOr(atoi(q.Get("limit")), 200))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"sellers": rows, "enabled": cfg.Enabled, "role_ids": cfg.RoleIDs,
		"debit_currency": cfg.DebitCurrency, "credit_currency": cfg.CreditCurrency,
	})
}

// adminSellerGet: GET /v1/admin/sellers/{id} — profile + totals + balance.
func (h *handlers) adminSellerGet(w http.ResponseWriter, r *http.Request, _ principal) {
	ctx := r.Context()
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	u, err := h.store.SellerLookupUser(ctx, strconv.FormatInt(id, 10))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	prof, err := h.store.GetSellerProfile(ctx, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	totals, err := h.store.GetSellerTotals(ctx, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	bal, err := h.store.GetBalance(ctx, id)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"user": u, "profile": prof, "totals": totals,
		"balance": map[string]int64{"coins": bal.Coins, "diamonds": bal.Diamonds, "beans": bal.Beans},
	})
}

// adminSellerPatch: PATCH /v1/admin/sellers/{id}
// {whatsapp?, account_no?, active?, min_send?, max_send?, note?, payroll_enabled?, payroll_country_ids?}
func (h *handlers) adminSellerPatch(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		Whatsapp          *string  `json:"whatsapp"`
		AccountNo         *string  `json:"account_no"`
		Active            *bool    `json:"active"`
		MinSend           *int64   `json:"min_send"`
		MaxSend           *int64   `json:"max_send"`
		Note              *string  `json:"note"`
		PayrollEnabled    *bool    `json:"payroll_enabled"`
		PayrollCountryIDs *[]int16 `json:"payroll_country_ids"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	prof, err := h.store.GetSellerProfile(ctx, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if req.Whatsapp != nil {
		prof.Whatsapp = strings.TrimSpace(*req.Whatsapp)
	}
	if req.AccountNo != nil {
		prof.AccountNo = strings.TrimSpace(*req.AccountNo)
	}
	if req.Active != nil {
		prof.Active = *req.Active
	}
	if req.MinSend != nil && *req.MinSend >= 0 {
		prof.MinSend = *req.MinSend
	}
	if req.MaxSend != nil && *req.MaxSend >= 0 {
		prof.MaxSend = *req.MaxSend
	}
	if req.Note != nil {
		prof.Note = strings.TrimSpace(*req.Note)
	}
	if req.PayrollEnabled != nil {
		prof.PayrollEnabled = *req.PayrollEnabled
	}
	if req.PayrollCountryIDs != nil {
		ids := make([]int16, 0, len(*req.PayrollCountryIDs))
		seen := map[int16]struct{}{}
		ref := h.svc.RefData()
		for _, cid := range *req.PayrollCountryIDs {
			if cid < 1 {
				continue
			}
			if _, ok := ref.CountryByID(cid); !ok {
				httpx.WriteError(w, httpx.E(http.StatusBadRequest, "bad_country",
					fmt.Sprintf("Unknown country id %d.", cid)))
				return
			}
			if _, dup := seen[cid]; dup {
				continue
			}
			seen[cid] = struct{}{}
			ids = append(ids, cid)
		}
		prof.PayrollCountryIDs = ids
	}
	if prof.PayrollEnabled && len(prof.PayrollCountryIDs) == 0 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "payroll_countries_required",
			"Select at least one country when payroll is on. Only users in those countries see Withdraw."))
		return
	}
	prof.UserID = id
	out, err := h.store.UpsertSellerProfile(ctx, prof)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if req.Active != nil {
		title, body := "Seller account activated", "Your coin seller account is active again."
		if !*req.Active {
			title, body = "Seller account deactivated", "Your coin seller account was deactivated. Contact support for details."
		}
		h.media.NotifyModeration(ctx, id, "seller", title, body)
	}
	if req.PayrollEnabled != nil {
		title, body := "Payroll enabled", "Users can send you diamond withdraw requests."
		if !*req.PayrollEnabled {
			title, body = "Payroll disabled", "Diamond withdraw requests to you are turned off."
		}
		h.media.NotifyModeration(ctx, id, "seller", title, body)
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", out)
}

// adminSellerTopup: POST /v1/admin/sellers/{id}/topup
// {"amount","currency","note","client_id"} — credits the seller's float
// through the ledger, idempotent on client_id.
func (h *handlers) adminSellerTopup(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		Amount   int64  `json:"amount"`
		Currency string `json:"currency"`
		Note     string `json:"note"`
		ClientID string `json:"client_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	cur := strings.TrimSpace(req.Currency)
	if cur == "" {
		cur = h.sellerCfg().DebitCurrency
	}
	idem := strings.TrimSpace(req.ClientID)
	switch {
	case req.Amount == 0 || req.Amount < -1000000000 || req.Amount > 1000000000:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_amount", "Enter a non-zero amount."))
		return
	case cur != "coins" && cur != "diamonds" && cur != "beans":
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_currency", "currency must be coins, diamonds or beans."))
		return
	case idem == "" || len(idem) > 64:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_client_id", "client_id is required."))
		return
	}
	ctx := r.Context()
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	c, d, b := currencyDeltaAPI(cur, req.Amount)
	entryID := h.ids()
	bal, applied, err := h.store.ApplyEntry(ctx, store.WalletEntry{
		ID: entryID, UserID: id, Kind: store.WalletSellerTopup,
		Coins: c, Diamonds: d, Beans: b,
		Ref:     "stopup:u" + strconv.FormatInt(id, 10) + ":" + idem,
		ActorID: p.UserID, Note: strings.TrimSpace(req.Note),
	})
	if err != nil {
		if store.CheckViolation(err) {
			httpx.WriteError(w, httpx.E(http.StatusConflict, "insufficient_funds",
				"The seller's balance does not cover that deduction."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	if applied {
		h.profile.BalanceMoved(id, bal)
		if req.Amount > 0 {
			h.media.NotifyModeration(ctx, id, "seller", "Balance added",
				fmt.Sprintf("%d %s were added to your seller balance.", req.Amount, cur))
		}
	}
	httpx.WriteJSON(w, http.StatusOK, "Done.", map[string]any{
		"applied": applied,
		"balance": map[string]int64{"coins": bal.Coins, "diamonds": bal.Diamonds, "beans": bal.Beans},
	})
}

func currencyDeltaAPI(cur string, n int64) (coins, diamonds, beans int64) {
	switch cur {
	case "diamonds":
		return 0, n, 0
	case "beans":
		return 0, 0, n
	default:
		return n, 0, 0
	}
}

// adminSellerTopups: GET /v1/admin/sellers/{id}/topups
func (h *handlers) adminSellerTopups(w http.ResponseWriter, r *http.Request, _ principal) {
	q := r.URL.Query()
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	rows, err := h.store.ListSellerTopups(r.Context(), id, before, pageOr(atoi(q.Get("limit")), 50))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	next := ""
	if n := len(rows); n > 0 && n >= pageOr(atoi(q.Get("limit")), 50) {
		next = strconv.FormatInt(rows[n-1].ID, 10)
	}
	httpx.WriteList(w, "OK", rows, next)
}

// adminSellerTransfers: GET /v1/admin/sellers/{id}/transfers
func (h *handlers) adminSellerTransfers(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.writeSellerTransfers(w, r, id, 0)
}

// adminSellerTeam: GET /v1/admin/sellers/{id}/team
func (h *handlers) adminSellerTeam(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	rows, err := h.store.SellerTeam(r.Context(), id, pageOr(atoi(r.URL.Query().Get("limit")), 200))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"team": rows, "count": len(rows)})
}

// adminSellerTransfersAll: GET /v1/admin/sellers/transfers?seller=&receiver=&status=&from=&to=
func (h *handlers) adminSellerTransfersAll(w http.ResponseWriter, r *http.Request, _ principal) {
	q := r.URL.Query()
	sellerID, _ := strconv.ParseInt(q.Get("seller"), 10, 64)
	receiverID, _ := strconv.ParseInt(q.Get("receiver"), 10, 64)
	h.writeSellerTransfers(w, r, sellerID, receiverID)
}

// adminSellerTransferStatus: POST /v1/admin/sellers/transfers/{id}/status
// {"status":"pending|completed|disputed|failed","note"}
func (h *handlers) adminSellerTransferStatus(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	code := sellerTransferStatusCode(strings.TrimSpace(req.Status))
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
	t, err := h.store.SetSellerTransferStatus(ctx, id, code, strings.TrimSpace(req.Note))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.media.NotifyModeration(ctx, t.SellerID, "seller", "Transaction "+sellerTransferStatusName(code),
		fmt.Sprintf("Your send of %d to @%s is now %s.", t.Amount, t.ReceiverUsername, sellerTransferStatusName(code)))
	httpx.WriteJSON(w, http.StatusOK, "Saved.", h.sellerTransferView(t))
}

// adminSellerDisputes: GET /v1/admin/sellers/disputes?status=&seller=&before=
func (h *handlers) adminSellerDisputes(w http.ResponseWriter, r *http.Request, _ principal) {
	q := r.URL.Query()
	var status int16
	switch q.Get("status") {
	case "open":
		status = store.SellerDisputeOpen
	case "resolved":
		status = store.SellerDisputeResolved
	case "dismissed":
		status = store.SellerDisputeDismissed
	}
	sellerID, _ := strconv.ParseInt(q.Get("seller"), 10, 64)
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	rows, err := h.store.ListSellerDisputes(r.Context(), store.SellerDisputeFilter{
		SellerID: sellerID, Status: status, BeforeID: before, Limit: pageOr(atoi(q.Get("limit")), 50),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, d := range rows {
		out = append(out, h.sellerDisputeView(d))
	}
	next := ""
	if n := len(rows); n > 0 && n >= pageOr(atoi(q.Get("limit")), 50) {
		next = strconv.FormatInt(rows[n-1].ID, 10)
	}
	httpx.WriteList(w, "OK", out, next)
}

// adminSellerDisputeResolve: POST /v1/admin/sellers/disputes/{id}/resolve
// {"status":"resolved|dismissed","resolution","transfer_status":"completed|failed"?}
func (h *handlers) adminSellerDisputeResolve(w http.ResponseWriter, r *http.Request, p principal) {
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
		status = store.SellerDisputeResolved
	case "dismissed":
		status = store.SellerDisputeDismissed
	default:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_status", "status must be resolved or dismissed."))
		return
	}
	resolution := strings.TrimSpace(req.Resolution)
	if resolution == "" || len(resolution) > 1000 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_resolution", "Write a short resolution note."))
		return
	}
	var transferStatus int16
	if ts := strings.TrimSpace(req.TransferStatus); ts != "" {
		if transferStatus = sellerTransferStatusCode(ts); transferStatus == 0 {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_transfer_status",
				"transfer_status must be pending, completed, disputed or failed."))
			return
		}
	}
	ctx := r.Context()
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	d, err := h.store.ResolveSellerDispute(ctx, id, status, resolution, p.UserID, transferStatus)
	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, httpx.E(http.StatusConflict, "not_open", "That dispute is not open."))
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	// The system closes the thread with the resolution so both parties see it
	// inside the conversation too.
	if _, err := h.store.AddSellerDisputeMessage(ctx, store.SellerDisputeMessage{
		ID: h.ids(), DisputeID: d.ID, SenderID: 0,
		Body: "Dispute " + sellerDisputeStatusName(status) + ": " + resolution,
	}); err == nil {
		h.media.NotifyModeration(ctx, d.UserID, "seller", "Dispute "+sellerDisputeStatusName(status), resolution)
		h.media.NotifyModeration(ctx, d.SellerID, "seller", "Dispute "+sellerDisputeStatusName(status), resolution)
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", h.sellerDisputeView(d))
}

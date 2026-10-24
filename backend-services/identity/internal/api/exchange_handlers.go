package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Currency exchange with the system: a user instantly converts their own
// beans / coins / diamonds into another currency at a configured rate minus
// a configured fee. Which pairs exist is data (the `exchange.rules` setting,
// cached in-process). Separate feature from transfers — no second user, no
// disputes; its own settings, mechanism and history.

const (
	permExchangeManage = "exchange.manage"
	permExchangeView   = "exchange.view"
	permExchangeUse    = "exchange.use"

	settingExchangeRules = "exchange.rules"
)

// ─── control panel ───────────────────────────────────────────────────────────

// exchangeRule is one allowed conversion pair. Rate and fee are basis points:
// rate 10000 = 1:1, fee 300 = 3%. Received = amount × rate − fee.
type exchangeRule struct {
	From       string `json:"from_currency"`
	To         string `json:"to_currency"`
	RateBps    int64  `json:"rate_bps"`
	FeeBps     int64  `json:"fee_bps"`
	MinAmount  int64  `json:"min_amount"`
	MaxAmount  int64  `json:"max_amount"`  // 0 = unlimited per conversion
	WindowDays int    `json:"window_days"` // rolling window for WindowMax
	WindowMax  int64  `json:"window_max"`  // 0 = no window cap
	Enabled    bool   `json:"enabled"`
}

var exchangeControls = []sellerControl{
	{Key: "exchange.enabled", Name: "enabled", Kind: "bool", Def: false,
		Label: "Exchange enabled", Help: "Master switch for currency exchange."},
	{Key: "exchange.role_ids", Name: "role_ids", Kind: "string", Def: "",
		Label: "Allowed roles", Help: "Comma-separated role ids that may exchange. Empty = every user."},
	{Key: "exchange.fee_receiver", Name: "fee_receiver", Kind: "string", Def: "",
		Label: "Fee receiver username", Help: "Account every exchange fee lands on. Empty = the platform (administrator) account."},
	{Key: "exchange.show_policy", Name: "show_policy", Kind: "bool", Def: true,
		Label: "Show policy", Help: "Show users the fee and limit policy on the exchange screen."},
}

type exchangeCfg struct {
	Enabled     bool
	RoleIDs     []int16
	FeeReceiver string
	ShowPolicy  bool
	Rules       []exchangeRule
}

func (h *handlers) exchangeCfg() exchangeCfg {
	cfg := exchangeCfg{
		Enabled:     h.settings.Bool("exchange.enabled", false),
		RoleIDs:     parseRoleIDList(h.settings.String("exchange.role_ids", "")),
		FeeReceiver: h.settings.String("exchange.fee_receiver", ""),
		ShowPolicy:  h.settings.Bool("exchange.show_policy", true),
	}
	h.settings.JSON(settingExchangeRules, &cfg.Rules)
	return cfg
}

func exchangeRuleFor(rules []exchangeRule, from, to string) *exchangeRule {
	for i := range rules {
		if rules[i].Enabled && rules[i].From == from && rules[i].To == to {
			return &rules[i]
		}
	}
	return nil
}

// exchangePolicyText is the human line users see on the exchange screen.
func exchangePolicyText(cfg exchangeCfg, rule exchangeRule) string {
	if !cfg.ShowPolicy {
		return ""
	}
	parts := make([]string, 0, 3)
	if rule.FeeBps > 0 {
		parts = append(parts, fmt.Sprintf("A %s%% fee is deducted from every exchange.", bpsPercent(rule.FeeBps)))
	}
	switch {
	case rule.MaxAmount > 0:
		parts = append(parts, fmt.Sprintf("Per exchange: %d – %d %s.", rule.MinAmount, rule.MaxAmount, rule.From))
	case rule.MinAmount > 1:
		parts = append(parts, fmt.Sprintf("Minimum per exchange: %d %s.", rule.MinAmount, rule.From))
	}
	if rule.WindowMax > 0 {
		parts = append(parts, fmt.Sprintf("Limit: %d %s per %d day(s).", rule.WindowMax, rule.From, rule.WindowDays))
	}
	return strings.Join(parts, " ")
}

// adminExchangeSettingsGet: GET /v1/admin/settings/exchange → {values, controls, rules}
func (h *handlers) adminExchangeSettingsGet(w http.ResponseWriter, _ *http.Request, _ principal) {
	values := map[string]any{}
	schema := make([]map[string]any, 0, len(exchangeControls))
	for _, c := range exchangeControls {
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
	rules := []exchangeRule{}
	h.settings.JSON(settingExchangeRules, &rules)
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"values": values, "controls": schema, "rules": rules,
	})
}

// adminExchangeSettingsPut: PUT /v1/admin/settings/exchange
// {<control name>: value, ..., "rules": [...]} — rules replace the whole set.
func (h *handlers) adminExchangeSettingsPut(w http.ResponseWriter, r *http.Request, p principal) {
	var req map[string]json.RawMessage
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if raw, ok := req["rules"]; ok {
		var rules []exchangeRule
		if err := json.Unmarshal(raw, &rules); err != nil || len(rules) > 50 {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_rules", "rules must be a list of up to 50 pairs."))
			return
		}
		seen := map[string]bool{}
		for i := range rules {
			rl := &rules[i]
			if rl.WindowDays < 1 {
				rl.WindowDays = 1
			}
			if rl.MinAmount < 1 {
				rl.MinAmount = 1
			}
			if rl.RateBps == 0 {
				rl.RateBps = 10000
			}
			key := rl.From + ">" + rl.To
			switch {
			case !validWalletCurrency(rl.From) || !validWalletCurrency(rl.To) || rl.From == rl.To:
				httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_rules",
					"Each pair needs two different currencies out of coins, diamonds, beans."))
				return
			case seen[key]:
				httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_rules", "Duplicate pair: "+key+"."))
				return
			case rl.RateBps < 1 || rl.RateBps > 10000000:
				httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_rules", "Rate must be between 1 and 10 000 000 bps."))
				return
			case rl.FeeBps < 0 || rl.FeeBps > 5000:
				httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_rules", "Fee must be between 0 and 5000 bps (50%)."))
				return
			case rl.MaxAmount < 0 || rl.WindowMax < 0 || rl.WindowDays > 365:
				httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_rules", "Limits must be zero or positive; windows at most 365 days."))
				return
			}
			seen[key] = true
		}
		b, _ := json.Marshal(rules)
		if err := h.store.UpsertSetting(r.Context(), settingExchangeRules, b); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settingExchangeRules, b)
	}
	if err := h.saveControls(r.Context(), exchangeControls, req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.adminExchangeSettingsGet(w, r, p)
}

// ─── shared pieces ───────────────────────────────────────────────────────────

func exchangeView(x store.ExchangeRecord) map[string]any {
	return map[string]any{
		"id": strconv.FormatInt(x.ID, 10), "user_id": strconv.FormatInt(x.UserID, 10),
		"from_currency": x.FromCurrency, "to_currency": x.ToCurrency,
		"amount": x.Amount, "converted": x.Converted,
		"fee_amount": x.FeeAmount, "received": x.Received,
		"rate_bps": x.RateBps, "fee_bps": x.FeeBps,
		"created_at_ms": x.CreatedAt.UnixMilli(),
		"username":      x.Username, "full_name": x.FullName, "avatar_url": x.AvatarURL,
	}
}

// exchangeAllowed: the feature is on, the user's roles pass the allowlist and
// exchange.use is held (deny wins).
func (h *handlers) exchangeAllowed(r *http.Request, cfg exchangeCfg, p principal) (bool, error) {
	if !cfg.Enabled || !p.Grants.HasAny(permExchangeUse) {
		return false, nil
	}
	if len(cfg.RoleIDs) == 0 {
		return true, nil
	}
	roleIDs, err := h.store.UserActiveRoleIDs(r.Context(), p.UserID)
	if err != nil {
		return false, err
	}
	return roleIntersects(roleIDs, cfg.RoleIDs), nil
}

// exchangeQuote prices one conversion: converted = amount × rate, fee from
// the converted side, received = converted − fee.
func exchangeQuote(rule *exchangeRule, amount int64) (converted, fee, received int64) {
	converted = amount * rule.RateBps / 10000
	fee = converted * rule.FeeBps / 10000
	if fee >= converted {
		fee = 0
	}
	return converted, fee, converted - fee
}

// ─── app: user side ──────────────────────────────────────────────────────────

// exchangeMe: GET /v1/exchange/me — drawer gate, the enabled pairs (with the
// caller's window usage where capped), totals and balance in one read.
func (h *handlers) exchangeMe(w http.ResponseWriter, r *http.Request, p principal) {
	ctx := r.Context()
	cfg := h.exchangeCfg()
	ok, err := h.exchangeAllowed(r, cfg, p)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !ok {
		httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"enabled": false, "can_use": false})
		return
	}
	rules := make([]map[string]any, 0, len(cfg.Rules))
	for _, rl := range cfg.Rules {
		if !rl.Enabled {
			continue
		}
		v := map[string]any{
			"from_currency": rl.From, "to_currency": rl.To,
			"rate_bps": rl.RateBps, "fee_bps": rl.FeeBps,
			"min_amount": rl.MinAmount, "max_amount": rl.MaxAmount,
			"window_days": rl.WindowDays, "window_max": rl.WindowMax,
			"policy": exchangePolicyText(cfg, rl),
		}
		if rl.WindowMax > 0 {
			// Rules are a handful at most; one indexed range scan per capped pair.
			used, err := h.store.ExchangeWindowUsed(ctx, p.UserID, rl.From, rl.To, rl.WindowDays)
			if err != nil {
				httpx.WriteError(w, err)
				return
			}
			v["window_used"] = used
		}
		rules = append(rules, v)
	}
	totals, err := h.store.GetExchangeTotals(ctx, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	bal, err := h.store.GetBalance(ctx, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"enabled": true, "can_use": true,
		"rules":  rules,
		"totals": totals,
		"balance": map[string]int64{
			"coins": bal.Coins, "diamonds": bal.Diamonds, "beans": bal.Beans,
		},
	})
}

// exchangeConvert: POST /v1/exchange/convert {"from","to","amount","client_id"}
// Instant: the debit, the credit and the fee land in one transaction.
func (h *handlers) exchangeConvert(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		From     string `json:"from"`
		To       string `json:"to"`
		Amount   int64  `json:"amount"`
		ClientID string `json:"client_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	idem := strings.TrimSpace(req.ClientID)
	from := strings.TrimSpace(req.From)
	to := strings.TrimSpace(req.To)
	switch {
	case req.Amount < 1:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_amount", "Enter an amount."))
		return
	case !validWalletCurrency(from) || !validWalletCurrency(to):
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_currency", "Currencies must be coins, diamonds or beans."))
		return
	case idem == "" || len(idem) > 64:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_client_id", "client_id is required."))
		return
	}
	ctx := r.Context()
	cfg := h.exchangeCfg()
	ok, err := h.exchangeAllowed(r, cfg, p)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !ok {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "exchange_disabled", "Exchange is not available for your account."))
		return
	}
	rule := exchangeRuleFor(cfg.Rules, from, to)
	if rule == nil {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "pair_not_allowed",
			fmt.Sprintf("Exchanging %s to %s is not available.", from, to)))
		return
	}
	if req.Amount < rule.MinAmount {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "below_minimum",
			fmt.Sprintf("The minimum per exchange is %d %s.", rule.MinAmount, from)))
		return
	}
	if rule.MaxAmount > 0 && req.Amount > rule.MaxAmount {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "above_maximum",
			fmt.Sprintf("The maximum per exchange is %d %s.", rule.MaxAmount, from)))
		return
	}
	converted, fee, received := exchangeQuote(rule, req.Amount)
	if received < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "amount_too_small",
			"That amount is too small to convert."))
		return
	}
	var feeAccount int64
	if fee > 0 {
		if feeAccount, err = h.resolveTransferFeeAccount(ctx, cfg.FeeReceiver); err != nil || feeAccount == 0 {
			fee = 0
			received = converted
		}
	}
	x, bal, applied, err := h.store.ExchangeConvert(ctx, store.ExchangeConvertInput{
		ID:       h.ids(),
		EntryIDs: [3]int64{h.ids(), h.ids(), h.ids()},
		UserID:   p.UserID, FromCurrency: from, ToCurrency: to,
		Amount: req.Amount, Converted: converted, FeeAmount: fee, Received: received,
		RateBps: rule.RateBps, FeeBps: rule.FeeBps, FeeReceiverID: feeAccount,
		IdemKey:   "x" + strconv.FormatInt(p.UserID, 10) + ":" + idem,
		WindowMax: rule.WindowMax, WindowDays: rule.WindowDays,
	})
	switch {
	case errors.Is(err, store.ErrInsufficientFunds):
		httpx.WriteError(w, httpx.E(http.StatusConflict, "insufficient_funds",
			fmt.Sprintf("Your balance does not cover %d %s.", req.Amount, from)))
		return
	case errors.Is(err, store.ErrExchangeCap):
		httpx.WriteError(w, httpx.E(http.StatusConflict, "exchange_limit",
			fmt.Sprintf("You can exchange at most %d %s per %d day(s).", rule.WindowMax, from, rule.WindowDays)))
		return
	case err != nil:
		httpx.WriteError(w, err)
		return
	}
	if applied {
		h.profile.BalanceMoved(p.UserID, bal)
	}
	httpx.WriteJSON(w, http.StatusOK, "Exchanged.", map[string]any{
		"exchange": exchangeView(x),
		"applied":  applied,
		"balance":  map[string]int64{"coins": bal.Coins, "diamonds": bal.Diamonds, "beans": bal.Beans},
	})
}

// exchangeHistory: GET /v1/exchange/history?from=&to=&before=&limit= — the
// caller's own conversions, date-filterable.
func (h *handlers) exchangeHistory(w http.ResponseWriter, r *http.Request, p principal) {
	q := r.URL.Query()
	f := store.ExchangeFilter{
		UserID: p.UserID,
		From:   sellerTimeParam(q.Get("from"), false),
		To:     sellerTimeParam(q.Get("to"), true),
		Limit:  pageOr(atoi(q.Get("limit")), 50),
	}
	f.BeforeID, _ = strconv.ParseInt(q.Get("before"), 10, 64)
	rows, err := h.store.ListExchanges(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, x := range rows {
		out = append(out, exchangeView(x))
	}
	next := ""
	if n := len(rows); n > 0 && n >= f.Limit {
		next = strconv.FormatInt(rows[n-1].ID, 10)
	}
	httpx.WriteList(w, "OK", out, next)
}

// ─── admin ───────────────────────────────────────────────────────────────────

// adminExchanges: GET /v1/admin/exchanges?user=&from=&to=&before=&limit=
func (h *handlers) adminExchanges(w http.ResponseWriter, r *http.Request, _ principal) {
	q := r.URL.Query()
	f := store.ExchangeFilter{
		From:  sellerTimeParam(q.Get("from"), false),
		To:    sellerTimeParam(q.Get("to"), true),
		Limit: pageOr(atoi(q.Get("limit")), 50),
	}
	f.UserID, _ = strconv.ParseInt(q.Get("user"), 10, 64)
	f.BeforeID, _ = strconv.ParseInt(q.Get("before"), 10, 64)
	rows, err := h.store.ListExchanges(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, x := range rows {
		out = append(out, exchangeView(x))
	}
	next := ""
	if n := len(rows); n > 0 && n >= f.Limit {
		next = strconv.FormatInt(rows[n-1].ID, 10)
	}
	httpx.WriteList(w, "OK", out, next)
}

package paidcontact

import (
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/settings"
)

// Control is one console switch: storage key, wire name, type, default and
// bounds. The dashboard renders the panel from this schema, so a new
// setting is one entry here plus a read in Load.
type Control struct {
	Key   string
	Name  string
	Kind  string // bool | int | string | enum | roles | datetime | username
	Group string // general | payout | free | promo | notify
	Label string
	Help  string
	Def   any
	Min   int
	Max   int
	Enum  []string
}

// Controls is the paid chat & calls control panel.
var Controls = []Control{
	{Key: "paid_contact.enabled", Name: "enabled", Kind: "bool", Group: "general", Def: false,
		Label: "Paid chat & calls enabled", Help: "Master switch. Off = nothing is charged and nothing is shown in the app."},
	{Key: "paid_contact.debit_currency", Name: "debit_currency", Kind: "enum", Group: "general", Def: "coins", Enum: []string{"coins", "diamonds"},
		Label: "Sender pays in", Help: "The currency deducted from the person who messages or calls."},
	{Key: "paid_contact.credit_currency", Name: "credit_currency", Kind: "enum", Group: "general", Def: "diamonds", Enum: []string{"coins", "diamonds"},
		Label: "Receiver earns in", Help: "The currency credited to the person being messaged or called. 1 unit paid = 1 unit earned before the fee."},
	{Key: "paid_contact.fee_mode", Name: "fee_mode", Kind: "enum", Group: "general", Def: "percent", Enum: []string{"percent", "fixed"},
		Label: "Platform fee type", Help: "percent = a share of each charge · fixed = a flat amount per charge (never more than the charge)."},
	{Key: "paid_contact.fee_bps", Name: "fee_bps", Kind: "int", Group: "general", Def: 0, Min: 0, Max: 10000,
		Label: "Platform fee (bps)", Help: "Basis points taken from the receiver's side of every charge (100 = 1%). Used when fee type is percent."},
	{Key: "paid_contact.fee_fixed", Name: "fee_fixed", Kind: "int", Group: "general", Def: 0, Min: 0, Max: 1000000000,
		Label: "Platform fee (fixed)", Help: "Flat amount taken from the receiver's side of every charge. Used when fee type is fixed."},
	{Key: "paid_contact.fee_receiver", Name: "fee_receiver", Kind: "username", Group: "general", Def: "",
		Label: "Fee receiver username", Help: "Account the fee lands on. Empty = the platform (administrator) account."},
	{Key: "paid_contact.show_rate_banner", Name: "show_rate_banner", Kind: "bool", Group: "general", Def: true,
		Label: "Show rates in chat", Help: "Show the price line at the top of a conversation so people know before they send or call."},

	{Key: "paid_contact.user_rates_enabled", Name: "user_rates_enabled", Kind: "bool", Group: "user", Def: false,
		Label: "Users may set their own rates", Help: "On = allowed users price their own messages and calls (their price replaces the admin rule when set)."},
	{Key: "paid_contact.user_rate_role_ids", Name: "user_rate_role_ids", Kind: "roles", Group: "user", Def: "",
		Label: "Roles that may set own rates", Help: "Only members of these roles see the 'My rates' option. Empty = everyone (when the switch above is on)."},
	{Key: "paid_contact.user_rate_max", Name: "user_rate_max", Kind: "int", Group: "user", Def: 0, Min: 0, Max: 1000000000,
		Label: "Maximum user-set price", Help: "Highest price a user may set per message, conversation, call or minute. 0 = no cap."},

	{Key: "paid_contact.free_role_ids", Name: "free_role_ids", Kind: "roles", Group: "free", Def: "",
		Label: "Free roles (never charged)", Help: "Members of these roles message and call everyone for free, even when a rule or a user's own price says otherwise. Admin-only; users cannot change this."},

	{Key: "paid_contact.claim_required", Name: "claim_required", Kind: "bool", Group: "payout", Def: false,
		Label: "Receiver must claim", Help: "Off = earnings are added to the receiver's wallet at once. On = earnings wait as claimable until the receiver claims them."},
	{Key: "paid_contact.claim_expiry_days", Name: "claim_expiry_days", Kind: "int", Group: "payout", Def: 0, Min: 0, Max: 3650,
		Label: "Claim expires after (days)", Help: "Each claimable earning stays open this many days from when it was earned. 0 = never expires. Stamped at earning time, so changing it later leaves older earnings as they were."},
	{Key: "paid_contact.pending_claim_deadline", Name: "pending_claim_deadline", Kind: "datetime", Group: "payout", Def: "",
		Label: "Deadline for pending claims", Help: "Optional date/time after which earnings that have no expiry of their own expire. Use it when switching from claim to direct add so old claimables stay open until this moment. Empty = no deadline."},

	{Key: "paid_contact.notify", Name: "notify", Kind: "enum", Group: "notify", Def: "live", Enum: []string{"live", "notice", "off"},
		Label: "Notify on charge", Help: "live = in-app toast to sender and receiver · notice = toast plus an inbox notice (calls: one notice at call end) · off = wallet updates only."},

	{Key: "paid_contact.promo_enabled", Name: "promo_enabled", Kind: "bool", Group: "promo", Def: false,
		Label: "Promotion enabled", Help: "Give every payer some free messages and call minutes per period before charges start."},
	{Key: "paid_contact.promo_free_messages", Name: "promo_free_messages", Kind: "int", Group: "promo", Def: 0, Min: 0, Max: 100000,
		Label: "Free messages per period", Help: "Per-message charges skipped per payer per period, across all chats. 0 = none. Does not apply to per-conversation prices."},
	{Key: "paid_contact.promo_free_minutes", Name: "promo_free_minutes", Kind: "int", Group: "promo", Def: 0, Min: 0, Max: 100000,
		Label: "Free call minutes per period", Help: "Per-minute charges skipped per payer per period, audio and video together. 0 = none. Does not apply to per-call prices."},
	{Key: "paid_contact.promo_period", Name: "promo_period", Kind: "enum", Group: "promo", Def: "day", Enum: []string{"day", "week", "month"},
		Label: "Promotion resets every", Help: "Business-calendar day, week or month after which free units reset."},
	{Key: "paid_contact.promo_starts_at", Name: "promo_starts_at", Kind: "datetime", Group: "promo", Def: "",
		Label: "Promotion starts", Help: "Optional. Empty = active as soon as enabled."},
	{Key: "paid_contact.promo_ends_at", Name: "promo_ends_at", Kind: "datetime", Group: "promo", Def: "",
		Label: "Promotion ends", Help: "Optional. Empty = runs until disabled."},
}

// Config is the control panel resolved to typed values.
type Config struct {
	Enabled        bool
	DebitCurrency  string
	CreditCurrency string
	FeeMode        string
	FeeBps         int64
	FeeFixed       int64
	FeeReceiver    string
	ShowRateBanner bool

	UserRatesEnabled bool
	UserRateRoleIDs  []int16
	UserRateMax      int64

	FreeRoleIDs []int16

	ClaimRequired        bool
	ClaimExpiryDays      int
	PendingClaimDeadline time.Time // zero = none

	Notify string

	PromoEnabled      bool
	PromoFreeMessages int
	PromoFreeMinutes  int
	PromoPeriod       string
	PromoStartsAt     time.Time
	PromoEndsAt       time.Time
}

// Load reads the panel from the settings cache (in-memory; safe per request).
func Load(c *settings.Cache) Config {
	return Config{
		Enabled:              c.Bool("paid_contact.enabled", false),
		DebitCurrency:        currency(c.String("paid_contact.debit_currency", "coins"), "coins"),
		CreditCurrency:       currency(c.String("paid_contact.credit_currency", "diamonds"), "diamonds"),
		FeeMode:              c.String("paid_contact.fee_mode", "percent"),
		FeeBps:               int64(c.Int("paid_contact.fee_bps", 0)),
		FeeFixed:             int64(c.Int("paid_contact.fee_fixed", 0)),
		FeeReceiver:          c.String("paid_contact.fee_receiver", ""),
		ShowRateBanner:       c.Bool("paid_contact.show_rate_banner", true),
		UserRatesEnabled:     c.Bool("paid_contact.user_rates_enabled", false),
		UserRateRoleIDs:      ParseRoleIDs(c.String("paid_contact.user_rate_role_ids", "")),
		UserRateMax:          int64(c.Int("paid_contact.user_rate_max", 0)),
		FreeRoleIDs:          ParseRoleIDs(c.String("paid_contact.free_role_ids", "")),
		ClaimRequired:        c.Bool("paid_contact.claim_required", false),
		ClaimExpiryDays:      c.Int("paid_contact.claim_expiry_days", 0),
		PendingClaimDeadline: parseTime(c.String("paid_contact.pending_claim_deadline", "")),
		Notify:               c.String("paid_contact.notify", "live"),
		PromoEnabled:         c.Bool("paid_contact.promo_enabled", false),
		PromoFreeMessages:    c.Int("paid_contact.promo_free_messages", 0),
		PromoFreeMinutes:     c.Int("paid_contact.promo_free_minutes", 0),
		PromoPeriod:          c.String("paid_contact.promo_period", "day"),
		PromoStartsAt:        parseTime(c.String("paid_contact.promo_starts_at", "")),
		PromoEndsAt:          parseTime(c.String("paid_contact.promo_ends_at", "")),
	}
}

func currency(v, def string) string {
	switch v {
	case "coins", "diamonds":
		return v
	}
	return def
}

// ParseRoleIDs reads a comma-separated role id list.
func ParseRoleIDs(s string) []int16 {
	out := make([]int16, 0, 4)
	for _, part := range strings.Split(s, ",") {
		if n, err := strconv.ParseInt(strings.TrimSpace(part), 10, 16); err == nil && n > 0 {
			out = append(out, int16(n))
		}
	}
	return out
}

// ParseTime accepts RFC3339 (what the console stores); empty = zero.
func ParseTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, true
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func parseTime(s string) time.Time {
	t, _ := ParseTime(s)
	return t
}

// PromoActive is whether the promotion window covers `now`.
func (c Config) PromoActive(now time.Time) bool {
	if !c.Enabled || !c.PromoEnabled || (c.PromoFreeMessages <= 0 && c.PromoFreeMinutes <= 0) {
		return false
	}
	if !c.PromoStartsAt.IsZero() && now.Before(c.PromoStartsAt) {
		return false
	}
	if !c.PromoEndsAt.IsZero() && !now.Before(c.PromoEndsAt) {
		return false
	}
	return true
}

// Fee is the platform's cut of one charge under this config.
func (c Config) Fee(amount int64) int64 {
	if amount <= 0 {
		return 0
	}
	var fee int64
	if c.FeeMode == "fixed" {
		fee = c.FeeFixed
	} else {
		fee = amount * c.FeeBps / 10_000
	}
	if fee > amount {
		fee = amount
	}
	if fee < 0 {
		fee = 0
	}
	return fee
}

// FeeText is the one human line the app shows about the fee.
func (c Config) FeeText() string {
	switch {
	case c.FeeMode == "fixed" && c.FeeFixed > 0:
		return "A fee of " + strconv.FormatInt(c.FeeFixed, 10) + " " + c.CreditCurrency + " is deducted from each earning."
	case c.FeeMode != "fixed" && c.FeeBps > 0:
		return "A " + strconv.FormatFloat(float64(c.FeeBps)/100, 'f', -1, 64) + "% fee is deducted from each earning."
	}
	return ""
}

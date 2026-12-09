package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Diamond withdrawals: the user picks a payment method the console set up
// for their country, asks for an amount inside the policy bounds during the
// month's window, and the diamonds are held at once. The console works the
// queue by country and approves or rejects (rejection refunds).

const (
	keyWithdrawMin     = "withdraw.min_diamonds"
	keyWithdrawMax     = "withdraw.max_diamonds"
	keyWithdrawDayFrom = "withdraw.day_from"
	keyWithdrawDayTo   = "withdraw.day_to"
	keyWithdrawClosed  = "withdraw.closed_message"

	permWithdrawals = "finance.manage_withdrawals"
	maxAccountField = 120
)

// withdrawPolicy is the console policy as it stands right now.
type withdrawPolicy struct {
	MinDiamonds   int64  `json:"min_diamonds"`
	MaxDiamonds   int64  `json:"max_diamonds"`
	DayFrom       int    `json:"day_from"`
	DayTo         int    `json:"day_to"`
	ClosedMessage string `json:"closed_message"`
}

func (h *handlers) withdrawPolicy() withdrawPolicy {
	p := withdrawPolicy{
		MinDiamonds:   int64(h.settings.Int(keyWithdrawMin, 1_000)),
		MaxDiamonds:   int64(h.settings.Int(keyWithdrawMax, 1_000_000)),
		DayFrom:       h.settings.Int(keyWithdrawDayFrom, 1),
		DayTo:         h.settings.Int(keyWithdrawDayTo, 31),
		ClosedMessage: h.settings.String(keyWithdrawClosed, ""),
	}
	if p.DayFrom < 1 || p.DayFrom > 31 {
		p.DayFrom = 1
	}
	if p.DayTo < 1 || p.DayTo > 31 {
		p.DayTo = 31
	}
	return p
}

// windowOpen reports whether day-of-month d is inside [from, to]; a window
// that wraps the month end (28 → 3) is allowed.
func windowOpen(d, from, to int) bool {
	if from <= to {
		return d >= from && d <= to
	}
	return d >= from || d <= to
}

// nextOpen is the first day (today included) the window is open, in UTC.
func nextOpen(p withdrawPolicy, now time.Time) time.Time {
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	for i := 0; i < 62; i++ {
		if windowOpen(day.Day(), p.DayFrom, p.DayTo) {
			return day
		}
		day = day.AddDate(0, 0, 1)
	}
	return day
}

// withdrawWindowView is the "can I ask today" block the app renders.
func withdrawWindowView(p withdrawPolicy) map[string]any {
	now := time.Now().UTC()
	open := windowOpen(now.Day(), p.DayFrom, p.DayTo)
	out := map[string]any{
		"open": open, "day_from": p.DayFrom, "day_to": p.DayTo, "today": now.Day(),
		"message": p.ClosedMessage,
	}
	if !open {
		out["next_open"] = nextOpen(p, now).Format("2006-01-02")
	}
	return out
}

func (h *handlers) withdrawMethodView(m store.PaymentMethod, p withdrawPolicy) map[string]any {
	minD, maxD := p.MinDiamonds, p.MaxDiamonds
	if m.MinDiamonds > 0 {
		minD = m.MinDiamonds
	}
	if m.MaxDiamonds > 0 {
		maxD = m.MaxDiamonds
	}
	return map[string]any{
		"id": strconv.FormatInt(m.ID, 10), "name": m.Name, "title": m.Title, "description": m.Description,
		"message": m.Message, "account_label": m.AccountLabel, "country_id": m.CountryID,
		"min_diamonds": minD, "max_diamonds": maxD,
		"enabled": m.Status == 1, "listing_url": h.mediaURL(m.ListingKey),
	}
}

func withdrawView(r store.WithdrawRequest) map[string]any {
	out := map[string]any{
		"id": strconv.FormatInt(r.ID, 10), "user_id": strconv.FormatInt(r.UserID, 10),
		"method_id": strconv.FormatInt(r.MethodID, 10), "method_name": r.MethodName,
		"country_id": r.CountryID, "account_title": r.AccountTitle, "account_no": r.AccountNo,
		"diamonds": r.Diamonds, "status": withdrawStatusName(r.Status), "note": r.Note,
		"created_at_ms": r.CreatedAt.UnixMilli(),
		"username":      r.Username, "full_name": r.FullName, "avatar_url": r.AvatarURL,
	}
	if r.DecidedAt != nil {
		out["decided_at_ms"] = r.DecidedAt.UnixMilli()
	}
	return out
}

func withdrawStatusName(s int16) string {
	switch s {
	case store.WithdrawApproved:
		return "approved"
	case store.WithdrawRejected:
		return "rejected"
	default:
		return "pending"
	}
}

func withdrawStatusCode(name string) int16 {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "pending":
		return store.WithdrawPending
	case "approved":
		return store.WithdrawApproved
	case "rejected":
		return store.WithdrawRejected
	default:
		return -1
	}
}

// ─── user ────────────────────────────────────────────────────────────────────

// myWithdrawHome: GET /v1/me/withdraw — balance, what is pending, the
// policy, whether today is open, and the methods this user may pick.
func (h *handlers) myWithdrawHome(w http.ResponseWriter, r *http.Request, p principal) {
	ctx := r.Context()
	pol := h.withdrawPolicy()
	bal, err := h.store.GetBalance(ctx, p.UserID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, err)
		return
	}
	country, err := h.store.UserCountry(ctx, p.UserID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, err)
		return
	}
	methods, err := h.store.ListPaymentMethods(ctx, true, country)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	pendingD, pendingN, err := h.store.PendingWithdrawDiamonds(ctx, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(methods))
	for _, m := range methods {
		items = append(items, h.withdrawMethodView(m, pol))
	}
	countryName := ""
	if c, ok := h.svc.RefData().CountryByID(country); ok {
		countryName = c.Name
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"diamonds": bal.Diamonds, "pending_diamonds": pendingD, "pending_count": pendingN,
		"min_diamonds": pol.MinDiamonds, "max_diamonds": pol.MaxDiamonds,
		"country_id": country, "country": countryName,
		"window":  withdrawWindowView(pol),
		"methods": items,
	})
}

// myWithdrawCreate: POST /v1/me/withdraw
// body {"method_id","account_title","account_no","diamonds","client_id"}
func (h *handlers) myWithdrawCreate(w http.ResponseWriter, r *http.Request, p principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	var req struct {
		MethodID     string `json:"method_id"`
		AccountTitle string `json:"account_title"`
		AccountNo    string `json:"account_no"`
		Diamonds     int64  `json:"diamonds"`
		ClientID     string `json:"client_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	methodID, _ := strconv.ParseInt(strings.TrimSpace(req.MethodID), 10, 64)
	title := strings.TrimSpace(req.AccountTitle)
	acct := strings.TrimSpace(req.AccountNo)
	idem := strings.TrimSpace(req.ClientID)
	switch {
	case methodID < 1:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_method", "Pick a payment method."))
		return
	case title == "" || len(title) > maxAccountField:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_account_title", "Enter the account holder's name."))
		return
	case acct == "" || len(acct) > maxAccountField:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_account_no", "Enter the account number."))
		return
	case req.Diamonds <= 0:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_amount", "Enter how many diamonds to withdraw."))
		return
	case idem == "" || len(idem) > 64:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_client_id", "client_id is required."))
		return
	}

	ctx := r.Context()
	pol := h.withdrawPolicy()
	if !windowOpen(time.Now().UTC().Day(), pol.DayFrom, pol.DayTo) {
		msg := pol.ClosedMessage
		if msg == "" {
			next := nextOpen(pol, time.Now().UTC())
			msg = "Withdrawals open on the " + ordinal(pol.DayFrom)
			if pol.DayFrom != pol.DayTo {
				msg += " to " + ordinal(pol.DayTo)
			}
			msg += " of each month. Next window: " + next.Format("2 Jan") + "."
		}
		httpx.WriteError(w, httpx.E(http.StatusConflict, "window_closed", msg))
		return
	}
	m, err := h.store.GetPaymentMethod(ctx, methodID)
	if err != nil || !m.Visible {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "method_unavailable", "That payment method is not available."))
		return
	}
	if m.Status != 1 {
		httpx.WriteError(w, httpx.E(http.StatusConflict, "method_closed", "This payment method is closed."))
		return
	}
	country, err := h.store.UserCountry(ctx, p.UserID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, err)
		return
	}
	if m.CountryID != 0 && m.CountryID != country {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "method_country", "That payment method is not offered in your country."))
		return
	}
	minD, maxD := pol.MinDiamonds, pol.MaxDiamonds
	if m.MinDiamonds > 0 {
		minD = m.MinDiamonds
	}
	if m.MaxDiamonds > 0 {
		maxD = m.MaxDiamonds
	}
	if req.Diamonds < minD {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "below_minimum",
			"The minimum withdrawal is "+strconv.FormatInt(minD, 10)+" diamonds."))
		return
	}
	if maxD > 0 && req.Diamonds > maxD {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "above_maximum",
			"The maximum withdrawal is "+strconv.FormatInt(maxD, 10)+" diamonds."))
		return
	}
	// The balance is enforced by the wallets CHECK inside the transaction;
	// this early read only shapes the message for the common case.
	if bal, err := h.store.GetBalance(ctx, p.UserID); err == nil && bal.Diamonds < req.Diamonds {
		httpx.WriteError(w, httpx.E(http.StatusConflict, "insufficient_funds",
			"You have "+strconv.FormatInt(bal.Diamonds, 10)+" diamonds; that is not enough for this withdrawal."))
		return
	}

	res, bal, applied, err := h.store.CreateWithdraw(ctx, store.CreateWithdrawInput{
		ID: h.ids(), EntryID: h.ids(), UserID: p.UserID, Method: m, CountryID: country,
		AccountTitle: title, AccountNo: acct, Diamonds: req.Diamonds,
		IdemKey: "u" + strconv.FormatInt(p.UserID, 10) + ":" + idem,
	})
	if err != nil {
		if errors.Is(err, store.ErrInsufficientFunds) {
			httpx.WriteError(w, httpx.E(http.StatusConflict, "insufficient_funds", "You do not have enough diamonds for this withdrawal."))
			return
		}
		slog.Error("withdraw: create", "user", p.UserID, "err", err)
		httpx.WriteError(w, err)
		return
	}
	msg := "Withdrawal requested."
	if !applied {
		msg = "Already requested."
	}
	httpx.WriteJSON(w, http.StatusOK, msg, map[string]any{
		"request": withdrawView(res),
		"balance": map[string]any{"coins": bal.Coins, "diamonds": bal.Diamonds, "beans": bal.Beans, "rev": bal.Rev},
		"applied": applied,
	})
}

func ordinal(n int) string {
	suffix := "th"
	switch {
	case n%100 >= 11 && n%100 <= 13:
	case n%10 == 1:
		suffix = "st"
	case n%10 == 2:
		suffix = "nd"
	case n%10 == 3:
		suffix = "rd"
	}
	return strconv.Itoa(n) + suffix
}

// myWithdraws: GET /v1/me/withdraw/requests?before_id&limit
func (h *handlers) myWithdraws(w http.ResponseWriter, r *http.Request, p principal) {
	q := r.URL.Query()
	before, _ := strconv.ParseInt(q.Get("before_id"), 10, 64)
	limit := pageOr(atoi(q.Get("limit")), 50)
	rows, err := h.store.UserWithdraws(r.Context(), p.UserID, before, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		items = append(items, withdrawView(row))
	}
	next := ""
	if len(rows) >= limit {
		next = strconv.FormatInt(rows[len(rows)-1].ID, 10)
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"items": items, "next_cursor": next})
}

// ─── console: payment methods ────────────────────────────────────────────────

func (h *handlers) adminPaymentMethods(w http.ResponseWriter, r *http.Request, _ principal) {
	items, err := h.store.ListPaymentMethods(r.Context(), false, 0)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, m := range items {
		out = append(out, h.paymentMethodAdminView(m))
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"items": out})
}

func (h *handlers) paymentMethodAdminView(m store.PaymentMethod) map[string]any {
	return map[string]any{
		"id": strconv.FormatInt(m.ID, 10), "name": m.Name, "title": m.Title, "description": m.Description,
		"message": m.Message, "account_label": m.AccountLabel, "country_id": m.CountryID,
		"min_diamonds": m.MinDiamonds, "max_diamonds": m.MaxDiamonds,
		"status": m.Status, "visible": m.Visible, "listing_key": m.ListingKey,
		"listing_url": h.mediaURL(m.ListingKey), "sort_order": m.SortOrder,
		"created_at": m.CreatedAt, "updated_at": m.UpdatedAt,
	}
}

type paymentMethodReq struct {
	Name         string `json:"name"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	Message      string `json:"message"`
	AccountLabel string `json:"account_label"`
	CountryID    int    `json:"country_id"`
	MinDiamonds  int64  `json:"min_diamonds"`
	MaxDiamonds  int64  `json:"max_diamonds"`
	Status       int    `json:"status"`
	Visible      bool   `json:"visible"`
	ListingKey   string `json:"listing_key"`
	SortOrder    int    `json:"sort_order"`
}

func (req paymentMethodReq) into(id int64) (store.PaymentMethod, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 80 {
		return store.PaymentMethod{}, httpx.E(http.StatusUnprocessableEntity, "invalid_name", "Name must be 1–80 characters.")
	}
	if len(req.Title) > 120 || len(req.Description) > 2000 || len(req.Message) > 2000 || len(req.AccountLabel) > 60 {
		return store.PaymentMethod{}, httpx.E(http.StatusUnprocessableEntity, "too_long", "One of the fields is too long.")
	}
	key := strings.TrimSpace(req.ListingKey)
	if len(key) > 240 {
		return store.PaymentMethod{}, httpx.E(http.StatusUnprocessableEntity, "too_long", "Listing image key is too long.")
	}
	if req.MinDiamonds < 0 || req.MaxDiamonds < 0 || (req.MaxDiamonds > 0 && req.MinDiamonds > req.MaxDiamonds) {
		return store.PaymentMethod{}, httpx.E(http.StatusUnprocessableEntity, "invalid_bounds", "Minimum must not exceed maximum.")
	}
	if req.CountryID < 0 || req.CountryID > 32767 {
		return store.PaymentMethod{}, httpx.E(http.StatusUnprocessableEntity, "invalid_country", "Unknown country.")
	}
	label := strings.TrimSpace(req.AccountLabel)
	if label == "" {
		label = "Account number"
	}
	status := int16(1)
	if req.Status == 0 {
		status = 0
	}
	return store.PaymentMethod{
		ID: id, Name: name, Title: strings.TrimSpace(req.Title), Description: strings.TrimSpace(req.Description),
		Message: strings.TrimSpace(req.Message), AccountLabel: label, CountryID: int16(req.CountryID),
		MinDiamonds: req.MinDiamonds, MaxDiamonds: req.MaxDiamonds, Status: status,
		Visible: req.Visible, ListingKey: key, SortOrder: req.SortOrder,
	}, nil
}

func (h *handlers) adminPaymentMethodCreate(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	var req paymentMethodReq
	req.Status = 1
	req.Visible = true
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	m, err := req.into(h.ids())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if m.CountryID != 0 {
		if _, ok := h.svc.RefData().CountryByID(m.CountryID); !ok {
			httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_country", "Unknown country."))
			return
		}
	}
	out, err := h.store.UpsertPaymentMethod(r.Context(), m)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, "Payment method created.", h.paymentMethodAdminView(out))
}

func (h *handlers) adminPaymentMethodUpdate(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	cur, err := h.store.GetPaymentMethod(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Payment method not found."))
		return
	}
	// Partial: unset fields keep their value.
	req := paymentMethodReq{
		Name: cur.Name, Title: cur.Title, Description: cur.Description, Message: cur.Message,
		AccountLabel: cur.AccountLabel, CountryID: int(cur.CountryID), MinDiamonds: cur.MinDiamonds,
		MaxDiamonds: cur.MaxDiamonds, Status: int(cur.Status), Visible: cur.Visible,
		ListingKey: cur.ListingKey, SortOrder: cur.SortOrder,
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	m, err := req.into(id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if m.CountryID != 0 {
		if _, ok := h.svc.RefData().CountryByID(m.CountryID); !ok {
			httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_country", "Unknown country."))
			return
		}
	}
	out, err := h.store.UpsertPaymentMethod(r.Context(), m)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", h.paymentMethodAdminView(out))
}

// adminPaymentMethodUpload: PUT /v1/admin/payment-methods/upload?ext= — listing image.
func (h *handlers) adminPaymentMethodUpload(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.gifts == nil || h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "storage_unavailable",
			"File storage is not available on this server."))
		return
	}
	mime := r.Header.Get("Content-Type")
	ext := r.URL.Query().Get("ext")
	body := http.MaxBytesReader(w, r.Body, h.gifts.MaxBytes()+1024)
	defer body.Close()
	key, outMime, err := h.gifts.PutPrefixed(r.Context(), "pm", h.ids(), "listing", mime, ext, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !strings.HasPrefix(outMime, "image/") {
		_ = h.gifts.Drop(r.Context(), key)
		httpx.WriteError(w, httpx.E(http.StatusUnsupportedMediaType, "invalid_media",
			"The listing image must be JPEG, PNG, WebP, GIF or SVG."))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Uploaded.", map[string]any{"key": key, "mime": outMime, "url": h.mediaURL(key)})
}

func (h *handlers) adminPaymentMethodDelete(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	deleted, err := h.store.DeletePaymentMethod(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Payment method not found."))
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if deleted {
		httpx.WriteJSON(w, http.StatusOK, "Deleted.", map[string]any{"deleted": true})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "This method has withdrawal history, so it was switched off instead of deleted.",
		map[string]any{"deleted": false})
}

// ─── console: policy ─────────────────────────────────────────────────────────

func (h *handlers) adminWithdrawSettingsGet(w http.ResponseWriter, r *http.Request, _ principal) {
	pol := h.withdrawPolicy()
	stats, err := h.store.WithdrawStatsAll(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"policy": pol, "window": withdrawWindowView(pol), "stats": stats,
	})
}

func (h *handlers) adminWithdrawSettingsPut(w http.ResponseWriter, r *http.Request, _ principal) {
	var req struct {
		MinDiamonds   *int64  `json:"min_diamonds"`
		MaxDiamonds   *int64  `json:"max_diamonds"`
		DayFrom       *int    `json:"day_from"`
		DayTo         *int    `json:"day_to"`
		ClosedMessage *string `json:"closed_message"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	cur := h.withdrawPolicy()
	if req.MinDiamonds != nil {
		cur.MinDiamonds = *req.MinDiamonds
	}
	if req.MaxDiamonds != nil {
		cur.MaxDiamonds = *req.MaxDiamonds
	}
	if req.DayFrom != nil {
		cur.DayFrom = *req.DayFrom
	}
	if req.DayTo != nil {
		cur.DayTo = *req.DayTo
	}
	if req.ClosedMessage != nil {
		cur.ClosedMessage = strings.TrimSpace(*req.ClosedMessage)
	}
	switch {
	case cur.MinDiamonds < 1:
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_min", "Minimum must be at least 1 diamond."))
		return
	case cur.MaxDiamonds < cur.MinDiamonds:
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_max", "Maximum must be at least the minimum."))
		return
	case cur.DayFrom < 1 || cur.DayFrom > 31 || cur.DayTo < 1 || cur.DayTo > 31:
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_window", "Days must be between 1 and 31."))
		return
	case len(cur.ClosedMessage) > 300:
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "too_long", "The closed message is too long."))
		return
	}
	writes := []struct {
		key string
		val any
	}{
		{keyWithdrawMin, cur.MinDiamonds}, {keyWithdrawMax, cur.MaxDiamonds},
		{keyWithdrawDayFrom, cur.DayFrom}, {keyWithdrawDayTo, cur.DayTo},
		{keyWithdrawClosed, cur.ClosedMessage},
	}
	for _, wr := range writes {
		raw, _ := json.Marshal(wr.val)
		if err := h.store.UpsertSetting(r.Context(), wr.key, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(wr.key, raw)
	}
	httpx.WriteJSON(w, http.StatusOK, "Withdrawal policy saved.", map[string]any{
		"policy": cur, "window": withdrawWindowView(cur),
	})
}

// ─── console: queue ──────────────────────────────────────────────────────────

// adminWithdrawCountries: GET /v1/admin/withdrawals/countries?status=pending
func (h *handlers) adminWithdrawCountries(w http.ResponseWriter, r *http.Request, _ principal) {
	status := int16(-1)
	if s := r.URL.Query().Get("status"); s != "" && s != "all" {
		status = withdrawStatusCode(s)
		if status < 0 {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_status", "status must be pending, approved, rejected or all."))
			return
		}
	}
	rows, err := h.store.WithdrawsByCountry(r.Context(), status)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ref := h.svc.RefData()
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		name, iso := "Unknown", ""
		if c, ok := ref.CountryByID(row.CountryID); ok {
			name, iso = c.Name, c.ISO2
		}
		items = append(items, map[string]any{
			"country_id": row.CountryID, "country": name, "iso2": iso,
			"count": row.Count, "diamonds": row.Diamonds,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"items": items})
}

// adminWithdraws: GET /v1/admin/withdrawals?status=&country_id=&before_id&limit
func (h *handlers) adminWithdraws(w http.ResponseWriter, r *http.Request, _ principal) {
	q := r.URL.Query()
	status := int16(-1)
	if s := q.Get("status"); s != "" && s != "all" {
		status = withdrawStatusCode(s)
		if status < 0 {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_status", "status must be pending, approved, rejected or all."))
			return
		}
	}
	country := -1
	if c := strings.TrimSpace(q.Get("country_id")); c != "" {
		country = atoi(c)
	}
	before, _ := strconv.ParseInt(q.Get("before_id"), 10, 64)
	limit := pageOr(atoi(q.Get("limit")), 50)
	rows, err := h.store.ListWithdraws(r.Context(), status, country, before, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ref := h.svc.RefData()
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		v := withdrawView(row)
		if c, ok := ref.CountryByID(row.CountryID); ok {
			v["country"] = c.Name
			v["iso2"] = c.ISO2
		}
		items = append(items, v)
	}
	next := ""
	if len(rows) >= limit {
		next = strconv.FormatInt(rows[len(rows)-1].ID, 10)
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"items": items, "next_cursor": next})
}

// adminWithdrawDecide: POST /v1/admin/withdrawals/{id}/approve | /reject  body {"note"}
func (h *handlers) adminWithdrawDecide(approve bool) authedHandler {
	return func(w http.ResponseWriter, r *http.Request, p principal) {
		if h.ids == nil {
			httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
			return
		}
		id, err := pathBigID(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var req struct {
			Note string `json:"note"`
		}
		_ = httpx.ReadJSON(w, r, &req, maxBody)
		note := strings.TrimSpace(req.Note)
		if len(note) > 500 {
			note = note[:500]
		}
		res, err := h.store.DecideWithdraw(r.Context(), id, approve, p.UserID, note, h.ids())
		switch {
		case errors.Is(err, store.ErrNotFound):
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Request not found."))
			return
		case errors.Is(err, store.ErrWithdrawDecided):
			httpx.WriteError(w, httpx.E(http.StatusConflict, "already_decided", "This request was already decided."))
			return
		case err != nil:
			slog.Error("withdraw: decide", "id", id, "err", err)
			httpx.WriteError(w, err)
			return
		}
		msg := "Rejected; diamonds returned to the user."
		if approve {
			msg = "Approved."
		}
		v := withdrawView(res)
		if c, ok := h.svc.RefData().CountryByID(res.CountryID); ok {
			v["country"] = c.Name
			v["iso2"] = c.ISO2
		}
		httpx.WriteJSON(w, http.StatusOK, msg, v)
	}
}

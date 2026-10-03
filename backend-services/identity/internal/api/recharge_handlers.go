package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Coin recharge: packages (fiat price → coins) and receiving accounts come
// from the console; the user picks one of each, pays, uploads the proof and
// waits. Reviewers approve (coins credited through the ledger, user told in
// the inbox and by push) or reject with a reason the user sees.

const (
	permRecharge        = "finance.manage_recharge"
	rechargeMediaPrefix = "rc"
	maxRechargeNote     = 300

	noticeRechargeApproved = "recharge_approved"
	noticeRechargeRejected = "recharge_rejected"
)

func rechargeStatusName(s int16) string {
	switch s {
	case store.RechargeApproved:
		return "approved"
	case store.RechargeRejected:
		return "rejected"
	default:
		return "pending"
	}
}

func rechargeStatusCode(name string) int16 {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "pending":
		return store.RechargePending
	case "approved":
		return store.RechargeApproved
	case "rejected":
		return store.RechargeRejected
	default:
		return -1
	}
}

func rechargePackageView(p store.RechargePackage) map[string]any {
	return map[string]any{
		"id": strconv.FormatInt(p.ID, 10), "title": p.Title, "country_id": p.CountryID,
		"currency": p.Currency, "price_minor": p.PriceMinor, "price": formatMinor(p.PriceMinor),
		"coins": p.Coins, "bonus_coins": p.BonusCoins, "total_coins": p.Coins + p.BonusCoins,
		"status": p.Status, "sort_order": p.SortOrder,
	}
}

func rechargeMethodView(m store.RechargeMethod) map[string]any {
	return map[string]any{
		"id": strconv.FormatInt(m.ID, 10), "name": m.Name, "title": m.Title,
		"account_title": m.AccountTitle, "account_no": m.AccountNo, "instructions": m.Instructions,
		"country_id": m.CountryID, "status": m.Status, "sort_order": m.SortOrder,
	}
}

func (h *handlers) rechargeView(r store.RechargeRequest) map[string]any {
	out := map[string]any{
		"id": strconv.FormatInt(r.ID, 10), "user_id": strconv.FormatInt(r.UserID, 10),
		"package_id": strconv.FormatInt(r.PackageID, 10), "package_title": r.PackageTitle,
		"currency": r.Currency, "price_minor": r.PriceMinor, "price": formatMinor(r.PriceMinor),
		"coins": r.Coins, "credited_coins": r.CreditedCoins,
		"method_id": strconv.FormatInt(r.MethodID, 10), "method_name": r.MethodName,
		"account_title": r.AccountTitle, "account_no": r.AccountNo, "country_id": r.CountryID,
		"screenshot_key": r.ScreenshotKey, "screenshot_url": h.mediaURL(r.ScreenshotKey),
		"user_note": r.UserNote, "status": rechargeStatusName(r.Status), "note": r.Note,
		"created_at_ms": r.CreatedAt.UnixMilli(),
		"username": r.Username, "full_name": r.FullName, "avatar_url": r.AvatarURL,
	}
	if r.DecidedAt != nil {
		out["decided_at_ms"] = r.DecidedAt.UnixMilli()
	}
	if c, ok := h.svc.RefData().CountryByID(r.CountryID); ok {
		out["country"] = c.Name
		out["iso2"] = c.ISO2
	}
	return out
}

// mediaURL turns a stored key into what a client can load; absolute values
// pass through.
func (h *handlers) mediaURL(key string) string {
	key = strings.TrimSpace(key)
	if key == "" || strings.HasPrefix(key, "http://") || strings.HasPrefix(key, "https://") || h.mediaBase == "" {
		return key
	}
	return strings.TrimRight(h.mediaBase, "/") + "/" + strings.TrimLeft(key, "/")
}

// formatMinor renders minor units as "1,000.00"-free plain decimal ("10.50").
func formatMinor(minor int64) string {
	neg := minor < 0
	if neg {
		minor = -minor
	}
	s := strconv.FormatInt(minor/100, 10) + "." + pad2(minor%100)
	if neg {
		return "-" + s
	}
	return s
}

func pad2(n int64) string {
	if n < 10 {
		return "0" + strconv.FormatInt(n, 10)
	}
	return strconv.FormatInt(n, 10)
}

// parseMinor reads "10", "10.5", "10.50" into minor units; rejects junk.
func parseMinor(raw string) (int64, bool) {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, ",", ""))
	if raw == "" {
		return 0, false
	}
	whole, frac, _ := strings.Cut(raw, ".")
	if whole == "" {
		whole = "0"
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || w < 0 {
		return 0, false
	}
	var f int64
	if frac != "" {
		if len(frac) > 2 {
			frac = frac[:2]
		}
		for len(frac) < 2 {
			frac += "0"
		}
		f, err = strconv.ParseInt(frac, 10, 64)
		if err != nil || f < 0 {
			return 0, false
		}
	}
	return w*100 + f, true
}

// ─── user ────────────────────────────────────────────────────────────────────

// myRechargeHome: GET /v1/me/recharge — balance, the packages and receiving
// accounts offered in this user's country, and what is still pending.
func (h *handlers) myRechargeHome(w http.ResponseWriter, r *http.Request, p principal) {
	ctx := r.Context()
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
	packages, err := h.store.ListRechargePackages(ctx, true, country)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	methods, err := h.store.ListRechargeMethods(ctx, true, country)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	pending, err := h.store.PendingRecharges(ctx, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	pk := make([]map[string]any, 0, len(packages))
	for _, x := range packages {
		pk = append(pk, rechargePackageView(x))
	}
	ms := make([]map[string]any, 0, len(methods))
	for _, m := range methods {
		ms = append(ms, rechargeMethodView(m))
	}
	countryName := ""
	if c, ok := h.svc.RefData().CountryByID(country); ok {
		countryName = c.Name
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"balance":       map[string]any{"coins": bal.Coins, "diamonds": bal.Diamonds, "beans": bal.Beans, "rev": bal.Rev},
		"country_id":    country,
		"country":       countryName,
		"pending_count": pending,
		"packages":      pk,
		"methods":       ms,
	})
}

// myRechargeProof: PUT /v1/me/recharge/proof?ext= — raw image body → key.
func (h *handlers) myRechargeProof(w http.ResponseWriter, r *http.Request, p principal) {
	if h.gifts == nil || h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "storage_unavailable",
			"File storage is not available on this server."))
		return
	}
	mime := r.Header.Get("Content-Type")
	ext := r.URL.Query().Get("ext")
	body := http.MaxBytesReader(w, r.Body, h.gifts.MaxBytes()+1024)
	defer body.Close()
	key, outMime, err := h.gifts.PutPrefixed(r.Context(), rechargeMediaPrefix, h.ids(), "u"+strconv.FormatInt(p.UserID, 10), mime, ext, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Uploaded.", map[string]any{"key": key, "mime": outMime, "url": h.mediaURL(key)})
}

// myRechargeCreate: POST /v1/me/recharge
// body {"package_id","method_id","screenshot_key","note","client_id"}
func (h *handlers) myRechargeCreate(w http.ResponseWriter, r *http.Request, p principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	var req struct {
		PackageID     string `json:"package_id"`
		MethodID      string `json:"method_id"`
		ScreenshotKey string `json:"screenshot_key"`
		Note          string `json:"note"`
		ClientID      string `json:"client_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	pkgID, _ := strconv.ParseInt(strings.TrimSpace(req.PackageID), 10, 64)
	methodID, _ := strconv.ParseInt(strings.TrimSpace(req.MethodID), 10, 64)
	shot := strings.TrimSpace(req.ScreenshotKey)
	note := strings.TrimSpace(req.Note)
	idem := strings.TrimSpace(req.ClientID)
	switch {
	case pkgID < 1:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_package", "Pick a package."))
		return
	case methodID < 1:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_method", "Pick a payment method."))
		return
	case shot == "" || len(shot) > 300 || !strings.HasPrefix(shot, rechargeMediaPrefix+"/"):
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "missing_screenshot", "Attach a screenshot of your payment."))
		return
	case len(note) > maxRechargeNote:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "note_too_long", "Keep the note under 300 characters."))
		return
	case idem == "" || len(idem) > 64:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_client_id", "client_id is required."))
		return
	}

	ctx := r.Context()
	pkg, err := h.store.GetRechargePackage(ctx, pkgID)
	if err != nil || pkg.Status != 1 {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "package_unavailable", "That package is not available."))
		return
	}
	m, err := h.store.GetRechargeMethod(ctx, methodID)
	if err != nil || m.Status != 1 {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "method_unavailable", "That payment method is not available."))
		return
	}
	country, err := h.store.UserCountry(ctx, p.UserID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, err)
		return
	}
	if (pkg.CountryID != 0 && pkg.CountryID != country) || (m.CountryID != 0 && m.CountryID != country) {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "not_in_country", "That option is not offered in your country."))
		return
	}
	res, applied, err := h.store.CreateRecharge(ctx, store.CreateRechargeInput{
		ID: h.ids(), UserID: p.UserID, Package: pkg, Method: m, CountryID: country,
		ScreenshotKey: shot, UserNote: note,
		IdemKey: "u" + strconv.FormatInt(p.UserID, 10) + ":" + idem,
	})
	if err != nil {
		slog.Error("recharge: create", "user", p.UserID, "err", err)
		httpx.WriteError(w, err)
		return
	}
	msg := "Submitted. We will credit your coins once the payment is confirmed."
	if !applied {
		msg = "Already submitted."
	}
	httpx.WriteJSON(w, http.StatusOK, msg, map[string]any{"request": h.rechargeView(res), "applied": applied})
}

// myRecharges: GET /v1/me/recharge/requests?before_id&limit
func (h *handlers) myRecharges(w http.ResponseWriter, r *http.Request, p principal) {
	q := r.URL.Query()
	before, _ := strconv.ParseInt(q.Get("before_id"), 10, 64)
	limit := pageOr(atoi(q.Get("limit")), 50)
	rows, err := h.store.UserRecharges(r.Context(), p.UserID, before, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		items = append(items, h.rechargeView(row))
	}
	next := ""
	if len(rows) >= limit {
		next = strconv.FormatInt(rows[len(rows)-1].ID, 10)
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"items": items, "next_cursor": next})
}

// ─── console: packages ───────────────────────────────────────────────────────

func (h *handlers) adminRechargePackages(w http.ResponseWriter, r *http.Request, _ principal) {
	items, err := h.store.ListRechargePackages(r.Context(), false, 0)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, p := range items {
		out = append(out, rechargePackageView(p))
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"items": out})
}

type rechargePackageReq struct {
	Title      string `json:"title"`
	CountryID  int    `json:"country_id"`
	Currency   string `json:"currency"`
	Price      string `json:"price"` // decimal string, e.g. "1000" or "9.99"
	Coins      int64  `json:"coins"`
	BonusCoins int64  `json:"bonus_coins"`
	Status     int    `json:"status"`
	SortOrder  int    `json:"sort_order"`
}

func (req rechargePackageReq) into(id int64) (store.RechargePackage, error) {
	cur := strings.ToUpper(strings.TrimSpace(req.Currency))
	if len(cur) < 3 || len(cur) > 8 {
		return store.RechargePackage{}, httpx.E(http.StatusUnprocessableEntity, "invalid_currency", "Enter a currency code such as PKR or USD.")
	}
	price, ok := parseMinor(req.Price)
	if !ok || price <= 0 {
		return store.RechargePackage{}, httpx.E(http.StatusUnprocessableEntity, "invalid_price", "Enter the price, e.g. 1000 or 9.99.")
	}
	if req.Coins <= 0 || req.BonusCoins < 0 {
		return store.RechargePackage{}, httpx.E(http.StatusUnprocessableEntity, "invalid_coins", "Coins must be a positive number.")
	}
	if len(req.Title) > 80 {
		return store.RechargePackage{}, httpx.E(http.StatusUnprocessableEntity, "too_long", "Title must be under 80 characters.")
	}
	if req.CountryID < 0 || req.CountryID > 32767 {
		return store.RechargePackage{}, httpx.E(http.StatusUnprocessableEntity, "invalid_country", "Unknown country.")
	}
	status := int16(1)
	if req.Status == 0 {
		status = 0
	}
	return store.RechargePackage{
		ID: id, Title: strings.TrimSpace(req.Title), CountryID: int16(req.CountryID), Currency: cur,
		PriceMinor: price, Coins: req.Coins, BonusCoins: req.BonusCoins, Status: status, SortOrder: req.SortOrder,
	}, nil
}

func (h *handlers) adminRechargePackageCreate(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	var req rechargePackageReq
	req.Status = 1
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	p, err := req.into(h.ids())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if p.CountryID != 0 {
		if _, ok := h.svc.RefData().CountryByID(p.CountryID); !ok {
			httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_country", "Unknown country."))
			return
		}
	}
	out, err := h.store.UpsertRechargePackage(r.Context(), p)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, "Package created.", rechargePackageView(out))
}

func (h *handlers) adminRechargePackageUpdate(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	cur, err := h.store.GetRechargePackage(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Package not found."))
		return
	}
	// Partial: unset fields keep their value.
	req := rechargePackageReq{
		Title: cur.Title, CountryID: int(cur.CountryID), Currency: cur.Currency, Price: formatMinor(cur.PriceMinor),
		Coins: cur.Coins, BonusCoins: cur.BonusCoins, Status: int(cur.Status), SortOrder: cur.SortOrder,
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	p, err := req.into(id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if p.CountryID != 0 {
		if _, ok := h.svc.RefData().CountryByID(p.CountryID); !ok {
			httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_country", "Unknown country."))
			return
		}
	}
	out, err := h.store.UpsertRechargePackage(r.Context(), p)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", rechargePackageView(out))
}

func (h *handlers) adminRechargePackageDelete(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	deleted, err := h.store.DeleteRechargePackage(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Package not found."))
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
	httpx.WriteJSON(w, http.StatusOK, "This package has recharge history, so it was switched off instead of deleted.",
		map[string]any{"deleted": false})
}

// ─── console: methods ────────────────────────────────────────────────────────

func (h *handlers) adminRechargeMethods(w http.ResponseWriter, r *http.Request, _ principal) {
	items, err := h.store.ListRechargeMethods(r.Context(), false, 0)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, m := range items {
		out = append(out, rechargeMethodView(m))
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"items": out})
}

type rechargeMethodReq struct {
	Name         string `json:"name"`
	Title        string `json:"title"`
	AccountTitle string `json:"account_title"`
	AccountNo    string `json:"account_no"`
	Instructions string `json:"instructions"`
	CountryID    int    `json:"country_id"`
	Status       int    `json:"status"`
	SortOrder    int    `json:"sort_order"`
}

func (req rechargeMethodReq) into(id int64) (store.RechargeMethod, error) {
	name := strings.TrimSpace(req.Name)
	title := strings.TrimSpace(req.AccountTitle)
	acct := strings.TrimSpace(req.AccountNo)
	switch {
	case name == "" || len(name) > 80:
		return store.RechargeMethod{}, httpx.E(http.StatusUnprocessableEntity, "invalid_name", "Name must be 1–80 characters.")
	case title == "" || len(title) > maxAccountField:
		return store.RechargeMethod{}, httpx.E(http.StatusUnprocessableEntity, "invalid_account_title", "Enter the account holder's name.")
	case acct == "" || len(acct) > maxAccountField:
		return store.RechargeMethod{}, httpx.E(http.StatusUnprocessableEntity, "invalid_account_no", "Enter the account number.")
	case len(req.Title) > 120 || len(req.Instructions) > 2000:
		return store.RechargeMethod{}, httpx.E(http.StatusUnprocessableEntity, "too_long", "One of the fields is too long.")
	case req.CountryID < 0 || req.CountryID > 32767:
		return store.RechargeMethod{}, httpx.E(http.StatusUnprocessableEntity, "invalid_country", "Unknown country.")
	}
	status := int16(1)
	if req.Status == 0 {
		status = 0
	}
	return store.RechargeMethod{
		ID: id, Name: name, Title: strings.TrimSpace(req.Title), AccountTitle: title, AccountNo: acct,
		Instructions: strings.TrimSpace(req.Instructions), CountryID: int16(req.CountryID),
		Status: status, SortOrder: req.SortOrder,
	}, nil
}

func (h *handlers) adminRechargeMethodCreate(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	var req rechargeMethodReq
	req.Status = 1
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
	out, err := h.store.UpsertRechargeMethod(r.Context(), m)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, "Payment method created.", rechargeMethodView(out))
}

func (h *handlers) adminRechargeMethodUpdate(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	cur, err := h.store.GetRechargeMethod(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Payment method not found."))
		return
	}
	req := rechargeMethodReq{
		Name: cur.Name, Title: cur.Title, AccountTitle: cur.AccountTitle, AccountNo: cur.AccountNo,
		Instructions: cur.Instructions, CountryID: int(cur.CountryID), Status: int(cur.Status), SortOrder: cur.SortOrder,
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
	out, err := h.store.UpsertRechargeMethod(r.Context(), m)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", rechargeMethodView(out))
}

func (h *handlers) adminRechargeMethodDelete(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	deleted, err := h.store.DeleteRechargeMethod(r.Context(), id)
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
	httpx.WriteJSON(w, http.StatusOK, "This method has recharge history, so it was switched off instead of deleted.",
		map[string]any{"deleted": false})
}

// ─── console: queue ──────────────────────────────────────────────────────────

// adminRechargeStats: GET /v1/admin/recharge/stats
func (h *handlers) adminRechargeStats(w http.ResponseWriter, r *http.Request, _ principal) {
	st, err := h.store.RechargeStatsAll(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", st)
}

// adminRecharges: GET /v1/admin/recharge/requests?status=&user_id=&before_id&limit
func (h *handlers) adminRecharges(w http.ResponseWriter, r *http.Request, _ principal) {
	q := r.URL.Query()
	status := int16(-1)
	if s := q.Get("status"); s != "" && s != "all" {
		status = rechargeStatusCode(s)
		if status < 0 {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_status", "status must be pending, approved, rejected or all."))
			return
		}
	}
	userID, _ := strconv.ParseInt(strings.TrimSpace(q.Get("user_id")), 10, 64)
	before, _ := strconv.ParseInt(q.Get("before_id"), 10, 64)
	limit := pageOr(atoi(q.Get("limit")), 50)
	rows, err := h.store.ListRecharges(r.Context(), status, userID, before, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		items = append(items, h.rechargeView(row))
	}
	next := ""
	if len(rows) >= limit {
		next = strconv.FormatInt(rows[len(rows)-1].ID, 10)
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"items": items, "next_cursor": next})
}

// adminRechargeDecide: POST /v1/admin/recharge/requests/{id}/approve | /reject
// body {"note", "coins"} — coins (approve only) overrides the credited amount.
func (h *handlers) adminRechargeDecide(approve bool) authedHandler {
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
			Note  string `json:"note"`
			Coins int64  `json:"coins"`
		}
		_ = httpx.ReadJSON(w, r, &req, maxBody)
		note := strings.TrimSpace(req.Note)
		if len(note) > 500 {
			note = note[:500]
		}
		if !approve && note == "" {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "reason_required", "Give the user a reason for the rejection."))
			return
		}
		if req.Coins < 0 || req.Coins > 100_000_000 {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_coins", "Coins to credit is out of range."))
			return
		}
		res, bal, err := h.store.DecideRecharge(r.Context(), store.DecideRechargeInput{
			ID: id, Approve: approve, AdminID: p.UserID, Note: note, Coins: req.Coins, EntryID: h.ids(),
		})
		switch {
		case errors.Is(err, store.ErrNotFound):
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Request not found."))
			return
		case errors.Is(err, store.ErrRechargeDecided):
			httpx.WriteError(w, httpx.E(http.StatusConflict, "already_decided", "This request was already decided."))
			return
		case err != nil:
			slog.Error("recharge: decide", "id", id, "err", err)
			httpx.WriteError(w, err)
			return
		}

		// Tell the user: balance frame first (the number on screen changes),
		// then the inbox notice + push.
		if approve {
			h.profile.BalanceMoved(res.UserID, bal)
			body := strconv.FormatInt(res.CreditedCoins, 10) + " coins have been added to your balance"
			if res.PackageTitle != "" {
				body += " (" + res.PackageTitle + ")"
			}
			body += "."
			if note != "" {
				body += " " + note
			}
			h.media.NotifyModeration(r.Context(), res.UserID, noticeRechargeApproved, "Recharge approved", body)
		} else {
			h.media.NotifyModeration(r.Context(), res.UserID, noticeRechargeRejected, "Recharge rejected",
				"Your recharge of "+res.Currency+" "+formatMinor(res.PriceMinor)+" via "+res.MethodName+" was not approved: "+note)
		}
		msg := "Rejected; the user has been told why."
		if approve {
			msg = "Approved; " + strconv.FormatInt(res.CreditedCoins, 10) + " coins credited."
		}
		httpx.WriteJSON(w, http.StatusOK, msg, h.rechargeView(res))
	}
}

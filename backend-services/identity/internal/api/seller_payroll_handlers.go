package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

const maxPayrollMsg = 1000

func sellerPayrollStatusName(s int16) string {
	switch s {
	case store.SellerPayrollApproved:
		return "approved"
	case store.SellerPayrollRejected:
		return "rejected"
	default:
		return "pending"
	}
}

func sellerPayrollStatusCode(s string) int16 {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "pending":
		return store.SellerPayrollPending
	case "approved":
		return store.SellerPayrollApproved
	case "rejected":
		return store.SellerPayrollRejected
	default:
		return 0
	}
}

func (h *handlers) sellerPayrollView(q store.SellerPayrollRequest) map[string]any {
	out := map[string]any{
		"id": strconv.FormatInt(q.ID, 10), "seller_id": strconv.FormatInt(q.SellerID, 10),
		"user_id": strconv.FormatInt(q.UserID, 10), "diamonds": q.Diamonds,
		"channel": q.Channel, "extra_method_name": q.ExtraMethodName, "extra_account_no": q.ExtraAccountNo,
		"note": q.Note, "status": sellerPayrollStatusName(q.Status), "decision_note": q.DecisionNote,
		"created_at_ms": q.CreatedAt.UnixMilli(),
		"username":      q.Username, "full_name": q.FullName, "avatar_url": q.AvatarURL,
		"seller_username": q.SellerUsername, "seller_name": q.SellerName, "seller_avatar": q.SellerAvatar,
	}
	if q.ScreenshotKey != "" {
		out["screenshot_url"] = h.mediaURL(q.ScreenshotKey)
	}
	if q.PaymentScreenshotKey != "" {
		out["payment_screenshot_url"] = h.mediaURL(q.PaymentScreenshotKey)
	}
	if q.DecidedAt != nil {
		out["decided_at_ms"] = q.DecidedAt.UnixMilli()
	}
	return out
}

func (h *handlers) sellerPayrollMessageView(m store.SellerPayrollMessage) map[string]any {
	out := map[string]any{
		"id": strconv.FormatInt(m.ID, 10), "sender_id": strconv.FormatInt(m.SenderID, 10),
		"sender": m.Sender, "system": m.SenderID == 0, "body": m.Body,
		"created_at_ms": m.CreatedAt.UnixMilli(),
	}
	if m.ScreenshotKey != "" {
		out["screenshot_url"] = h.mediaURL(m.ScreenshotKey)
	}
	return out
}

func sellerPayrollShotOK(key string) bool {
	key = strings.TrimSpace(key)
	return key == "" || (len(key) <= 300 && strings.HasPrefix(key, sellerMediaPrefix+"/"))
}

func sellerPayrollErr(err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return httpx.E(http.StatusNotFound, "not_found", "That request was not found.")
	case errors.Is(err, store.ErrSellerPayrollPending):
		return httpx.E(http.StatusConflict, "already_pending",
			"You already have a pending withdraw with this seller.")
	case errors.Is(err, store.ErrSellerPayrollDecided):
		return httpx.E(http.StatusConflict, "already_decided", "That request was already decided.")
	case errors.Is(err, store.ErrInsufficientFunds):
		return httpx.E(http.StatusBadRequest, "insufficient_diamonds",
			"You do not have enough diamonds for this withdraw.")
	default:
		return err
	}
}

func (h *handlers) sellerPayrollAccess(q store.SellerPayrollRequest, p principal) bool {
	if p.UserID == q.UserID || p.UserID == q.SellerID {
		return true
	}
	return p.Grants.CanSlug(permSellersManage, store.ScopeGlobal, 0) ||
		p.Grants.CanSlug(permSellersView, store.ScopeGlobal, 0)
}

func (h *handlers) payrollSystemNote(r *http.Request, id int64, body string) {
	_, _ = h.store.AddSellerPayrollMessage(r.Context(), store.SellerPayrollMessage{
		ID: h.ids(), RequestID: id, SenderID: 0, Body: body,
	})
}

// sellerPayrollCreate: POST /v1/sellers/{id}/payroll
// {"diamonds","channel","extra_method_name","extra_account_no","note","screenshot_key","client_id"}
func (h *handlers) sellerPayrollCreate(w http.ResponseWriter, r *http.Request, p principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	var req struct {
		Diamonds        int64  `json:"diamonds"`
		Channel         string `json:"channel"`
		ExtraMethodName string `json:"extra_method_name"`
		ExtraAccountNo  string `json:"extra_account_no"`
		Note            string `json:"note"`
		ScreenshotKey   string `json:"screenshot_key"`
		ClientID        string `json:"client_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ch := strings.ToLower(strings.TrimSpace(req.Channel))
	method := strings.TrimSpace(req.ExtraMethodName)
	acct := strings.TrimSpace(req.ExtraAccountNo)
	note := strings.TrimSpace(req.Note)
	shot := strings.TrimSpace(req.ScreenshotKey)
	idem := strings.TrimSpace(req.ClientID)
	switch {
	case ch != "bank" && ch != "binance" && ch != "other":
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_channel",
			"Pick Bank, Binance, or Other."))
		return
	case method == "" || len(method) > maxAccountField:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_method_name",
			"Enter the payment method name."))
		return
	case acct == "" || len(acct) > maxAccountField:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_account_no",
			"Enter the account number."))
		return
	case req.Diamonds <= 0:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_amount",
			"Enter how many diamonds to withdraw."))
		return
	case len(note) > maxSellerNote:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "note_too_long",
			"Keep the note under 300 characters."))
		return
	case !sellerPayrollShotOK(shot):
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_screenshot",
			"Upload the screenshot again."))
		return
	case idem == "" || len(idem) > 64:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_client_id",
			"client_id is required."))
		return
	}

	pol := h.withdrawPolicy()
	now := time.Now().UTC()
	if !windowOpen(now.Day(), pol.DayFrom, pol.DayTo) {
		msg := pol.ClosedMessage
		if msg == "" {
			msg = "Withdrawals are closed right now."
		}
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "window_closed", msg))
		return
	}
	if req.Diamonds < pol.MinDiamonds || (pol.MaxDiamonds > 0 && req.Diamonds > pol.MaxDiamonds) {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "amount_out_of_range",
			fmt.Sprintf("Withdraw between %d and %d diamonds.", pol.MinDiamonds, pol.MaxDiamonds)))
		return
	}

	ctx := r.Context()
	sellerID, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	cfg := h.sellerCfg()
	if !cfg.Enabled {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "sellers_off", "Coin sellers are not enabled."))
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
	viewerCountry, cerr := h.store.UserCountry(ctx, p.UserID)
	if cerr != nil && !errors.Is(cerr, store.ErrNotFound) {
		httpx.WriteError(w, cerr)
		return
	}
	if !ok || sellerID == p.UserID || !prof.SellerPayrollForCountry(viewerCountry) {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "seller_unavailable",
			"That seller is not taking withdraws in your country."))
		return
	}

	out, _, _, err := h.store.CreateSellerPayroll(ctx, store.CreateSellerPayrollInput{
		ID: h.ids(), HoldEntryID: h.ids(), SellerID: sellerID, UserID: p.UserID,
		Diamonds: req.Diamonds, Channel: ch, ExtraMethodName: method, ExtraAccountNo: acct,
		Note: note, ScreenshotKey: shot, IdemKey: "u" + strconv.FormatInt(p.UserID, 10) + ":" + idem,
	})
	if err != nil {
		httpx.WriteError(w, sellerPayrollErr(err))
		return
	}
	h.payrollSystemNote(r, out.ID, fmt.Sprintf(
		"Withdraw request: %d diamonds via %s · %s · %s", out.Diamonds, out.Channel, out.ExtraMethodName, out.ExtraAccountNo))
	h.media.NotifyModeration(ctx, sellerID, "seller", "New withdraw request",
		fmt.Sprintf("@%s asked to withdraw %d diamonds.", out.Username, out.Diamonds))
	httpx.WriteJSON(w, http.StatusCreated, "Request sent.", h.sellerPayrollView(out))
}

func (h *handlers) writeSellerPayrollList(w http.ResponseWriter, r *http.Request, f store.SellerPayrollFilter) {
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	f.BeforeID = before
	f.Limit = pageOr(atoi(r.URL.Query().Get("limit")), 50)
	if st := sellerPayrollStatusCode(r.URL.Query().Get("status")); st > 0 {
		f.Status = st
	}
	f.Q = r.URL.Query().Get("q")
	rows, err := h.store.ListSellerPayroll(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, q := range rows {
		out = append(out, h.sellerPayrollView(q))
	}
	next := ""
	if n := len(rows); n > 0 && n >= f.Limit {
		next = strconv.FormatInt(rows[n-1].ID, 10)
	}
	httpx.WriteList(w, "OK", out, next)
}

// mySellerPayroll: GET /v1/me/seller-payroll
func (h *handlers) mySellerPayroll(w http.ResponseWriter, r *http.Request, p principal) {
	h.writeSellerPayrollList(w, r, store.SellerPayrollFilter{UserID: p.UserID})
}

// sellerPayrollInbox: GET /v1/seller/payroll
func (h *handlers) sellerPayrollInbox(w http.ResponseWriter, r *http.Request, p principal) {
	if _, _, err := h.requireSeller(r.Context(), p); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.writeSellerPayrollList(w, r, store.SellerPayrollFilter{SellerID: p.UserID})
}

// adminSellerPayroll: GET /v1/admin/sellers/payroll
func (h *handlers) adminSellerPayroll(w http.ResponseWriter, r *http.Request, _ principal) {
	stats, err := h.store.SellerPayrollStats(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	f := store.SellerPayrollFilter{
		BeforeID: before, Limit: pageOr(atoi(r.URL.Query().Get("limit")), 50),
		Q: r.URL.Query().Get("q"), Status: sellerPayrollStatusCode(r.URL.Query().Get("status")),
	}
	if sid, _ := strconv.ParseInt(r.URL.Query().Get("seller_id"), 10, 64); sid > 0 {
		f.SellerID = sid
	}
	rows, err := h.store.ListSellerPayroll(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, q := range rows {
		out = append(out, h.sellerPayrollView(q))
	}
	next := ""
	if n := len(rows); n > 0 && n >= f.Limit {
		next = strconv.FormatInt(rows[n-1].ID, 10)
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"items": out, "next_cursor": next, "stats": stats,
	})
}

// sellerPayrollGet: GET /v1/seller-payroll/{id}
func (h *handlers) sellerPayrollGet(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	q, err := h.store.GetSellerPayroll(ctx, id)
	if err != nil {
		httpx.WriteError(w, sellerPayrollErr(err))
		return
	}
	if !h.sellerPayrollAccess(q, p) {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "forbidden", "You cannot view that request."))
		return
	}
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	msgs, err := h.store.ListSellerPayrollMessages(ctx, q.ID, after, 100)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	mv := make([]map[string]any, 0, len(msgs))
	for _, m := range msgs {
		mv = append(mv, h.sellerPayrollMessageView(m))
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"request": h.sellerPayrollView(q), "messages": mv,
	})
}

// sellerPayrollMessage: POST /v1/seller-payroll/{id}/messages {"body","screenshot_key","as_system"}
func (h *handlers) sellerPayrollMessage(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		Body          string `json:"body"`
		ScreenshotKey string `json:"screenshot_key"`
		AsSystem      bool   `json:"as_system"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	body := strings.TrimSpace(req.Body)
	shot := strings.TrimSpace(req.ScreenshotKey)
	if (body == "" && shot == "") || len(body) > maxPayrollMsg {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_body",
			"Write a message (up to 1000 characters) or attach a screenshot."))
		return
	}
	if !sellerPayrollShotOK(shot) {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_screenshot",
			"Upload the screenshot again."))
		return
	}
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	q, err := h.store.GetSellerPayroll(ctx, id)
	if err != nil {
		httpx.WriteError(w, sellerPayrollErr(err))
		return
	}
	if !h.sellerPayrollAccess(q, p) {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "forbidden", "You cannot write in that request."))
		return
	}
	sender := p.UserID
	if req.AsSystem && p.Grants.CanSlug(permSellersManage, store.ScopeGlobal, 0) {
		sender = 0
	}
	m, err := h.store.AddSellerPayrollMessage(ctx, store.SellerPayrollMessage{
		ID: h.ids(), RequestID: q.ID, SenderID: sender, Body: body, ScreenshotKey: shot,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	notify := q.SellerID
	if p.UserID == q.SellerID || sender == 0 {
		notify = q.UserID
	}
	if notify != p.UserID {
		h.media.NotifyModeration(ctx, notify, "seller", "Withdraw reply",
			fmt.Sprintf("New reply on withdraw of %d diamonds.", q.Diamonds))
	}
	httpx.WriteJSON(w, http.StatusCreated, "Sent.", h.sellerPayrollMessageView(m))
}

// sellerPayrollDecide approves (payment screenshot required) or rejects
// (refunds diamonds) one pending request addressed to the caller.
func (h *handlers) sellerPayrollDecide(approve bool) authedHandler {
	return func(w http.ResponseWriter, r *http.Request, p principal) {
		var req struct {
			Note          string `json:"note"`
			ScreenshotKey string `json:"screenshot_key"`
		}
		if r.ContentLength > 0 {
			if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
				httpx.WriteError(w, err)
				return
			}
		}
		if h.ids == nil {
			httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
			return
		}
		if _, _, err := h.requireSeller(r.Context(), p); err != nil {
			httpx.WriteError(w, err)
			return
		}
		id, err := pathBigID(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		ctx := r.Context()
		q, err := h.store.GetSellerPayroll(ctx, id)
		if err != nil {
			httpx.WriteError(w, sellerPayrollErr(err))
			return
		}
		if q.SellerID != p.UserID {
			httpx.WriteError(w, httpx.E(http.StatusForbidden, "forbidden",
				"That request is not addressed to you."))
			return
		}
		if q.Status != store.SellerPayrollPending {
			httpx.WriteError(w, httpx.E(http.StatusConflict, "already_decided",
				"That request was already decided."))
			return
		}
		note := strings.TrimSpace(req.Note)
		if len(note) > maxSellerNote {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "note_too_long",
				"Keep the note under 300 characters."))
			return
		}
		if !approve {
			out, err := h.store.RejectSellerPayroll(ctx, id, p.UserID, h.ids(), note)
			if err != nil {
				httpx.WriteError(w, sellerPayrollErr(err))
				return
			}
			h.payrollSystemNote(r, out.ID, "Seller declined this withdraw. Diamonds returned.")
			h.media.NotifyModeration(ctx, q.UserID, "seller", "Withdraw declined",
				fmt.Sprintf("@%s declined your withdraw of %d diamonds. They were returned.",
					q.SellerUsername, q.Diamonds))
			httpx.WriteJSON(w, http.StatusOK, "Rejected.", h.sellerPayrollView(out))
			return
		}
		shot := strings.TrimSpace(req.ScreenshotKey)
		if shot == "" || !sellerPayrollShotOK(shot) {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "missing_screenshot",
				"Attach a screenshot of the payment to approve."))
			return
		}
		cfg := h.sellerCfg()
		coins, diamonds, beans, cur := payrollCredit(q.Diamonds, cfg.DebitCurrency, cfg.CreditCurrency, h.exchangeCfg().Rules)
		out, bal, err := h.store.ApproveSellerPayroll(ctx, id, p.UserID, h.ids(), shot, note, coins, diamonds, beans)
		if err != nil {
			httpx.WriteError(w, sellerPayrollErr(err))
			return
		}
		if coins != 0 || diamonds != 0 || beans != 0 {
			h.profile.BalanceMoved(p.UserID, bal)
		}
		paid := "Seller marked this as paid."
		if n := coins + diamonds + beans; n > 0 && cur != "" {
			paid = fmt.Sprintf("Seller marked this as paid. %d %s added to the seller balance.", n, cur)
		}
		h.payrollSystemNote(r, out.ID, paid)
		h.media.NotifyModeration(ctx, q.UserID, "seller", "Withdraw paid",
			fmt.Sprintf("@%s paid your withdraw of %d diamonds.", q.SellerUsername, q.Diamonds))
		httpx.WriteJSON(w, http.StatusOK, "Approved.", h.sellerPayrollView(out))
	}
}

package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

func (h *handlers) adminUsersList(w http.ResponseWriter, r *http.Request, _ principal) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 40
	}
	var afterAt *time.Time
	var afterID int64
	if raw := strings.TrimSpace(r.URL.Query().Get("after_at")); raw != "" {
		t, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			t, err = time.Parse(time.RFC3339, raw)
		}
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_cursor", "after_at must be RFC3339."))
			return
		}
		afterAt = &t
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("after_id")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_cursor", "after_id must be an integer."))
			return
		}
		afterID = id
	}
	list, err := h.store.ListAdminUsers(r.Context(), q, afterAt, afterID, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	next := ""
	if len(list) >= limit {
		last := list[len(list)-1]
		next = last.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + strconv.FormatInt(last.ID, 10)
	}
	payload := map[string]any{"items": list}
	if next != "" {
		payload["next_cursor"] = next
	}
	// First page of the directory also carries the platform user total for Overview.
	if afterAt == nil && afterID == 0 && q == "" {
		if total, err := h.store.CountUsers(r.Context()); err == nil {
			payload["total"] = total
		}
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", payload)
}

func (h *handlers) adminUserGet(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	detail, err := h.store.GetAdminUserDetail(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "user_not_found", "No such account."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	if detail.CountryID != 0 {
		if c, ok := h.svc.RefData().CountryByID(detail.CountryID); ok {
			detail.CountryISO2, detail.Country = c.ISO2, c.Name
		}
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", detail)
}

// adminUserSetPassword: POST /v1/admin/users/{id}/password — set or replace
// the account's login password. Plaintext never leaves the request body.
func (h *handlers) adminUserSetPassword(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		NewPassword     string `json:"new_password"`
		ConfirmPassword string `json:"confirm_password"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ok, err := h.svc.AdminSetPassword(r.Context(), p.UserID, id, req.NewPassword, req.ConfirmPassword, httpx.ClientIP(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Password saved. Their other sessions were signed out.",
		map[string]bool{"password_updated": ok, "password_login_active": true})
}

// adminUserSetUsername sets a target account's @handle with no change-window
// limit (admins can correct a handle anytime). Format and uniqueness rules are
// the same as the user-facing rename.
func (h *handlers) adminUserSetUsername(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Username string `json:"username"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := h.profile.AdminRename(r.Context(), id, req.Username)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Username updated.", map[string]any{"profile": view})
}

// adminUserSetCountry: POST /v1/admin/users/{id}/country — sets a target
// account's region from the search/accounts page. Writes the same
// country+country_id pair the self-service path does (see
// [store.Store.SetUserCountry]); 0 clears it.
func (h *handlers) adminUserSetCountry(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		CountryID int16 `json:"country_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	iso2 := ""
	countryName := ""
	if req.CountryID != 0 {
		c, ok := h.svc.RefData().CountryByID(req.CountryID)
		if !ok {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_country", "That country is not recognized."))
			return
		}
		iso2, countryName = c.ISO2, c.Name
	}
	view, err := h.profile.AdminSetCountry(r.Context(), id, req.CountryID, iso2)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Country updated.", map[string]any{
		"profile": view, "country_id": req.CountryID, "country": countryName, "iso2": iso2,
	})
}

// ─── gift categories ─────────────────────────────────────────────────────────

func (h *handlers) giftCategoriesList(w http.ResponseWriter, r *http.Request, _ principal) {
	var status *int16
	if raw := strings.TrimSpace(r.URL.Query().Get("status")); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 16)
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_status", "status must be 0 or 1."))
			return
		}
		s := int16(n)
		status = &s
	}
	list, err := h.store.ListGiftCategories(r.Context(), status)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", list, "")
}

func (h *handlers) giftCategoryCreate(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	var req struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Status      int16  `json:"status"`
		SortOrder   int    `json:"sort_order"`
		Lucky       bool   `json:"lucky"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	c, err := h.store.CreateGiftCategory(r.Context(), h.ids(), strings.TrimSpace(req.Title), req.Description, req.Status, req.SortOrder, req.Lucky)
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_category", err.Error()))
		return
	}
	h.giftCatalogChanged()
	httpx.WriteJSON(w, http.StatusCreated, "Category created.", c)
}

// giftCatalogChanged drops the app-facing catalog cache after an admin write.
func (h *handlers) giftCatalogChanged() {
	if h.live != nil {
		h.live.InvalidateGiftCatalog()
	}
}

func (h *handlers) giftCategoryUpdate(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Status      int16  `json:"status"`
		SortOrder   int    `json:"sort_order"`
		Lucky       bool   `json:"lucky"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	c, err := h.store.UpdateGiftCategory(r.Context(), id, req.Title, req.Description, req.Status, req.SortOrder, req.Lucky)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Category not found."))
			return
		}
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_category", err.Error()))
		return
	}
	h.giftCatalogChanged()
	httpx.WriteJSON(w, http.StatusOK, "Category updated.", c)
}

// ─── gifts ───────────────────────────────────────────────────────────────────

func (h *handlers) giftsList(w http.ResponseWriter, r *http.Request, _ principal) {
	f := store.GiftListFilter{
		Q:     r.URL.Query().Get("q"),
		Sort:  r.URL.Query().Get("sort"),
		Limit: atoi(r.URL.Query().Get("limit")),
	}
	if raw := r.URL.Query().Get("category_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_id", "category_id invalid."))
			return
		}
		f.CategoryID = id
	}
	if raw := r.URL.Query().Get("status"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 16)
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_status", "status must be 0 or 1."))
			return
		}
		s := int16(n)
		f.Status = &s
	}
	if raw := r.URL.Query().Get("after_at"); raw != "" {
		t, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			t, err = time.Parse(time.RFC3339, raw)
		}
		if err == nil {
			f.AfterAt = &t
		}
	}
	if raw := r.URL.Query().Get("after_id"); raw != "" {
		id, _ := strconv.ParseInt(raw, 10, 64)
		f.AfterID = id
	}
	if raw := r.URL.Query().Get("after_price"); raw != "" {
		p, err := strconv.ParseInt(raw, 10, 64)
		if err == nil {
			f.AfterPrice = &p
		}
	}
	f.AfterTitle = r.URL.Query().Get("after_title")

	list, err := h.store.ListGifts(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	next := ""
	page := f.Limit
	if page <= 0 || page > 100 {
		page = 40
	}
	if len(list) >= page {
		last := list[len(list)-1]
		switch f.Sort {
		case "price_asc", "price_desc":
			next = "price|" + strconv.FormatInt(last.CoinPrice, 10) + "|" + strconv.FormatInt(last.ID, 10)
		case "title":
			next = "title|" + last.Title + "|" + strconv.FormatInt(last.ID, 10)
		default:
			next = "newest|" + last.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + strconv.FormatInt(last.ID, 10)
		}
	}
	httpx.WriteList(w, "OK", list, next)
}

func (h *handlers) giftGet(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	g, err := h.store.GetGift(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Gift not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", g)
}

func (h *handlers) giftCreate(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	var req giftForm
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	catID, err := strconv.ParseInt(req.CategoryID, 10, 64)
	if err != nil || catID < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_category", "Pick a gift category."))
		return
	}
	if _, err := h.store.GetGiftCategory(r.Context(), catID); err != nil {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_category", "That category does not exist."))
		return
	}
	if err := req.validate(); err != nil {
		httpx.WriteError(w, err)
		return
	}
	g, err := h.store.CreateGift(r.Context(), req.gift(h.ids(), catID))
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_gift", err.Error()))
		return
	}
	h.giftCatalogChanged()
	httpx.WriteJSON(w, http.StatusCreated, "Gift created.", g)
}

// giftForm is the admin's create / update body.
type giftForm struct {
	CategoryID    string `json:"category_id"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	CoinPrice     int64  `json:"coin_price"`
	Status        int16  `json:"status"`
	SortOrder     int    `json:"sort_order"`
	ListingKey    string `json:"listing_key"`
	AnimationKey  string `json:"animation_key"`
	AnimationMime string `json:"animation_mime"`
	SoundKey      string `json:"sound_key"`
	SoundMime     string `json:"sound_mime"`
	DurationMs    int    `json:"duration_ms"`
}

func (f giftForm) validate() error {
	if f.CoinPrice < 0 {
		return httpx.E(http.StatusBadRequest, "invalid_price", "Coin amount cannot be negative.")
	}
	if f.DurationMs < 0 || f.DurationMs > 60_000 {
		return httpx.E(http.StatusBadRequest, "invalid_duration", "Show time must be between 0 and 60 seconds.")
	}
	return nil
}

func (f giftForm) gift(id, catID int64) store.Gift {
	return store.Gift{
		ID: id, CategoryID: catID, Title: f.Title, Description: f.Description,
		CoinPrice: f.CoinPrice, ListingKey: f.ListingKey, AnimationKey: f.AnimationKey,
		AnimationMime: f.AnimationMime, SoundKey: f.SoundKey, SoundMime: f.SoundMime,
		DurationMs: f.DurationMs, Status: f.Status, SortOrder: f.SortOrder,
	}
}

func (h *handlers) giftUpdate(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req giftForm
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	catID, err := strconv.ParseInt(req.CategoryID, 10, 64)
	if err != nil || catID < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_category", "Pick a gift category."))
		return
	}
	if err := req.validate(); err != nil {
		httpx.WriteError(w, err)
		return
	}
	g, err := h.store.UpdateGift(r.Context(), req.gift(id, catID))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Gift not found."))
			return
		}
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_gift", err.Error()))
		return
	}
	h.giftCatalogChanged()
	httpx.WriteJSON(w, http.StatusOK, "Gift updated.", g)
}

// adminLiveGifts is the operator's ledger: every gift sent, filterable by
// room, sender or receiver. Query: room_id, sender_id, receiver_id, before_id, limit.
func (h *handlers) adminLiveGifts(w http.ResponseWriter, r *http.Request, _ principal) {
	q := r.URL.Query()
	f := store.LiveGiftFilter{Limit: atoi(q.Get("limit"))}
	f.RoomID, _ = strconv.ParseInt(q.Get("room_id"), 10, 64)
	f.SenderID, _ = strconv.ParseInt(q.Get("sender_id"), 10, 64)
	f.ReceiverID, _ = strconv.ParseInt(q.Get("receiver_id"), 10, 64)
	f.BeforeID, _ = strconv.ParseInt(q.Get("before_id"), 10, 64)
	// user_id: either side.
	if uid, _ := strconv.ParseInt(q.Get("user_id"), 10, 64); uid > 0 && f.SenderID == 0 && f.ReceiverID == 0 {
		if q.Get("dir") == "sent" {
			f.SenderID = uid
		} else {
			f.ReceiverID = uid
		}
	}
	list, err := h.live.AdminGifts(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	next := ""
	if page := f.Limit; (page <= 0 && len(list) >= 50) || (page > 0 && len(list) >= page) {
		next = list[len(list)-1].ID
	}
	httpx.WriteList(w, "OK", list, next)
}

// adminLiveGiftTotals is the revenue header: platform cut, gross coins,
// gift count, and the split policy in force.
func (h *handlers) adminLiveGiftTotals(w http.ResponseWriter, r *http.Request, _ principal) {
	t, err := h.live.PlatformGiftTotals(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", t)
}

func (h *handlers) giftDelete(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	existing, err := h.store.GetGift(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Gift not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	if err := h.store.DeleteGift(r.Context(), id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.gifts != nil {
		_ = h.gifts.Drop(r.Context(), existing.ListingKey)
		_ = h.gifts.Drop(r.Context(), existing.AnimationKey)
		_ = h.gifts.Drop(r.Context(), existing.SoundKey)
	}
	h.giftCatalogChanged()
	httpx.WriteJSON(w, http.StatusOK, "Gift deleted.", map[string]bool{"deleted": true})
}

func (h *handlers) giftUpload(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.gifts == nil || h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "storage_unavailable",
			"Gift file storage is not available on this server."))
		return
	}
	kind := strings.TrimSpace(r.URL.Query().Get("kind"))
	if kind == "" {
		kind = "listing"
	}
	mime := r.Header.Get("Content-Type")
	ext := r.URL.Query().Get("ext")
	// A 40 MB SVGA over a slow office link takes longer than the server's
	// default write window; give this request its own.
	rc := http.NewResponseController(w)
	deadline := time.Now().Add(3 * time.Minute)
	_ = rc.SetReadDeadline(deadline)
	_ = rc.SetWriteDeadline(deadline)
	body := http.MaxBytesReader(w, r.Body, h.gifts.MaxBytes()+1024)
	defer body.Close()
	key, outMime, err := h.gifts.Put(r.Context(), h.ids(), kind, mime, ext, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Uploaded.", map[string]any{
		"key": key, "mime": outMime, "kind": kind,
	})
}

func pathBigID(r *http.Request) (int64, error) {
	raw := r.PathValue("id")
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 1 {
		return 0, httpx.E(http.StatusBadRequest, "invalid_id", "Invalid id.")
	}
	return n, nil
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

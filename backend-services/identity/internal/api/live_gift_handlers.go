package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/broadcast"
	"xani.dev/identity/internal/live"
	"xani.dev/pkg/httpx"
)

// giftCatalog: the sheet's read — active categories with their gifts,
// absolute media URLs, cached server-side.
func (h *handlers) giftCatalog(w http.ResponseWriter, r *http.Request, _ principal) {
	cat, err := h.live.GiftCatalog(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", cat)
}

// stickerCatalog: the chat sticker tray (active categories + stickers,
// absolute image URLs). A cache read on the service.
func (h *handlers) stickerCatalog(w http.ResponseWriter, r *http.Request, _ principal) {
	cat, err := h.live.StickerCatalog(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", cat)
}

// liveSendGift: body {"gift_id","receiver_id","count","combo","client_id"}.
// Reply: {"gift": <frame>, "balance": <sender wallet>}. 409 insufficient_funds.
func (h *handlers) liveSendGift(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		GiftID     string `json:"gift_id"`
		ReceiverID string `json:"receiver_id"`
		// ReceiverIDs is the sheet's multi-select: every id receives its own
		// copy of the gift; the sender pays for each. Overrides receiver_id.
		ReceiverIDs []string `json:"receiver_ids"`
		Count       int      `json:"count"`
		Combo       int      `json:"combo"`
		ClientID    string   `json:"client_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	giftID, _ := strconv.ParseInt(strings.TrimSpace(req.GiftID), 10, 64)
	receiver, _ := strconv.ParseInt(strings.TrimSpace(req.ReceiverID), 10, 64)
	receivers := make([]int64, 0, len(req.ReceiverIDs))
	for _, raw := range req.ReceiverIDs {
		if v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil {
			receivers = append(receivers, v)
		}
	}
	res, err := h.live.SendGift(r.Context(), p.UserID, id, broadcast.SendGiftInput{
		GiftID: giftID, ReceiverID: receiver, ReceiverIDs: receivers, Count: req.Count, Combo: req.Combo, ClientID: req.ClientID,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Sent.", res)
}

// liveStream is the room's Server-Sent Events channel: gifts (and the end
// notice) land here for everyone inside, one publish per event however large
// the room. Opened on join, closed on leave.
func (h *handlers) liveStream(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	sub, err := h.live.SubscribeRoom(p.UserID, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	defer sub.Close()

	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_ = rc.Flush()

	// First frame: the room as it is, so a reconnect resyncs the gift total.
	if view, err := h.live.Get(id); err == nil {
		if !writeEvent(w, rc, live.Event{Kind: "live_room", Rev: time.Now().UnixMilli(), Data: view}) {
			return
		}
	}

	heartbeat := time.NewTicker(streamHeartbeat)
	defer heartbeat.Stop()
	lifetime := time.NewTimer(streamLifetime)
	defer lifetime.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-sub.Done():
			return
		case <-lifetime.C:
			writeRaw(w, rc, "event: bye\ndata: {\"reason\":\"rotate\"}\n\n")
			return
		case <-heartbeat.C:
			if !writeRaw(w, rc, ": ping\n\n") {
				return
			}
		case ev := <-sub.Events():
			if !writeEvent(w, rc, ev) {
				return
			}
			if sub.Dropped() > 0 {
				if !writeRaw(w, rc, "event: resync\ndata: {}\n\n") {
					return
				}
			}
		}
	}
}

// liveGifts: the room's recent gifts, newest first. Query: before_id, limit.
func (h *handlers) liveGifts(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	before, _ := strconv.ParseInt(r.URL.Query().Get("before_id"), 10, 64)
	limit := atoi(r.URL.Query().Get("limit"))
	list, err := h.live.RoomGifts(r.Context(), p.UserID, id, before, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	next := ""
	if len(list) > 0 && len(list) >= pageOr(limit, 50) {
		next = list[len(list)-1].ID
	}
	httpx.WriteList(w, "OK", list, next)
}

// myGifts: the signed-in account's statement. Query: dir=received|sent,
// before_id, limit. Reply: {"items":[…],"totals":{…},"next_cursor"}.
func (h *handlers) myGifts(w http.ResponseWriter, r *http.Request, p principal) {
	received := r.URL.Query().Get("dir") != "sent"
	before, _ := strconv.ParseInt(r.URL.Query().Get("before_id"), 10, 64)
	limit := atoi(r.URL.Query().Get("limit"))
	list, totals, err := h.live.UserGifts(r.Context(), p.UserID, received, before, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	next := ""
	if len(list) > 0 && len(list) >= pageOr(limit, 50) {
		next = list[len(list)-1].ID
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"items": list, "totals": totals, "next_cursor": next,
	})
}

func pageOr(limit, def int) int {
	if limit <= 0 || limit > 100 {
		return def
	}
	return limit
}

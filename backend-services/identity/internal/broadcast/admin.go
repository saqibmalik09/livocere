package broadcast

import (
	"context"
	"net/http"
	"sort"

	"xani.dev/pkg/httpx"
)

// Console views over the live set. Everything here reads the warm in-memory
// rooms (the same data every listing card is built from), so a console
// refresh never touches Postgres beyond the roster's name lookups, and the
// moderator sees exactly what viewers see.

// AdminRoomKind filters the console listing.
const (
	AdminKindAll   = ""
	AdminKindAudio = "audio"
	AdminKindVideo = "video"
	AdminKindPk    = "pk"
)

// AdminRoom is one open broadcast as the console lists it.
type AdminRoom struct {
	RoomView
	UniqueViewers int    `json:"unique_viewers"`
	TotalJoins    int64  `json:"total_joins"`
	GiftCount     int64  `json:"gift_count"`
	SFUSeats      int64  `json:"sfu_seats"`
	HostSeenMs    int64  `json:"host_seen_ms"`
	Hidden        bool   `json:"hidden"`
	Category      string `json:"category"` // audio | video | pk
}

// AdminRooms is the console listing with per-category totals.
type AdminRooms struct {
	Items  []AdminRoom      `json:"items"`
	Counts AdminRoomCounts  `json:"counts"`
	Total  AdminRoomTotals  `json:"totals"`
}

// AdminRoomCounts is how many rooms sit in each category right now.
type AdminRoomCounts struct {
	Audio int `json:"audio"`
	Video int `json:"video"`
	Pk    int `json:"pk"`
	All   int `json:"all"`
}

// AdminRoomTotals sums the live audience and gifting across the listing.
type AdminRoomTotals struct {
	Viewers   int64 `json:"viewers"`
	GiftCoins int64 `json:"gift_coins"`
}

// categoryOf places a room: a video room in a PK battle is "pk".
func categoryOf(r *room) string {
	if r.kind == "audio" {
		return AdminKindAudio
	}
	if r.pk.Load() != nil {
		return AdminKindPk
	}
	return AdminKindVideo
}

// Rooms lists every open room (private and friends rooms included — the
// console is not an audience) of the given category, busiest first.
func (s *Service) AdminRooms(kind string, limit int) AdminRooms {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	s.mu.RLock()
	rooms := make([]*room, 0, len(s.open))
	for _, r := range s.open {
		rooms = append(rooms, r)
	}
	s.mu.RUnlock()

	out := AdminRooms{Items: make([]AdminRoom, 0, len(rooms))}
	for _, r := range rooms {
		if r.ended.Load() {
			continue
		}
		cat := categoryOf(r)
		out.Counts.All++
		switch cat {
		case AdminKindAudio:
			out.Counts.Audio++
		case AdminKindVideo:
			out.Counts.Video++
		case AdminKindPk:
			out.Counts.Pk++
		}
		if kind != AdminKindAll && cat != kind {
			continue
		}
		item := s.adminRoom(r, cat)
		out.Total.Viewers += item.Viewers
		out.Total.GiftCoins += item.GiftCoins
		out.Items = append(out.Items, item)
	}
	sort.Slice(out.Items, func(i, j int) bool {
		// An admin-pinned broadcast leads the console, then busiest, then newest.
		if out.Items[i].Pinned != out.Items[j].Pinned {
			return out.Items[i].Pinned
		}
		if out.Items[i].Viewers != out.Items[j].Viewers {
			return out.Items[i].Viewers > out.Items[j].Viewers
		}
		return out.Items[i].StartedAtMs > out.Items[j].StartedAtMs
	})
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
	}
	return out
}

func (s *Service) adminRoom(r *room, cat string) AdminRoom {
	st := r.stats()
	return AdminRoom{
		RoomView: s.view(r), UniqueViewers: st.UniqueViewers,
		TotalJoins: r.joins.Load(), GiftCount: r.giftCount.Load(), SFUSeats: r.sfuSeats.Load(),
		HostSeenMs: r.hostSeen.Load(), Hidden: r.hidden.Load(), Category: cat,
	}
}

// AdminRoom returns one open room for the console detail header.
func (s *Service) AdminRoom(roomID int64) (AdminRoom, error) {
	r := s.get(roomID)
	if r == nil || r.ended.Load() {
		return AdminRoom{}, errGone()
	}
	return s.adminRoom(r, categoryOf(r)), nil
}

// AdminPeople is the room roster for the console: same page shape viewers
// get, without the "must be inside" door.
func (s *Service) AdminPeople(ctx context.Context, roomID int64, cursor int64, limit int) (People, error) {
	r := s.get(roomID)
	if r == nil {
		return People{}, errGone()
	}
	return s.people(ctx, r, cursor, limit)
}

// AdminEnd closes a room on behalf of a moderator. The host and everyone
// inside get the usual live_ended frame with reason "admin_ended".
func (s *Service) AdminEnd(roomID int64, reason string) (Summary, error) {
	r := s.get(roomID)
	if r == nil {
		return Summary{}, httpx.E(http.StatusNotFound, "not_live", "That broadcast is not live.")
	}
	reason = firstNonEmpty(reason, "admin_ended")
	if len(reason) > 40 {
		reason = reason[:40]
	}
	return s.close(r, reason), nil
}

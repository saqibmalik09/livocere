package broadcast

import (
	"context"
	"log/slog"
	"time"
)

// SetPinned is the console pin toggle. Admin-only: the HTTP handler is guarded
// by admin.manage_live, the same permission that opens the live console, so
// there is no separate auth path here. Idempotent — pinning an already-pinned
// room, or clearing an unpinned one, succeeds and changes nothing.
//
// A pin surfaces the broadcast first in the live directory (app discovery) and
// in the console listing; it lives on the room, survives a restart, and clears
// on its own when the broadcast ends. The directory upsert below pushes the new
// state to every Live-tab watcher so the listing is never stale behind a
// pull-to-refresh.
func (s *Service) SetPinned(roomID int64, on bool) error {
	r := s.get(roomID)
	if r == nil || r.ended.Load() {
		return errGone()
	}
	if r.pinned.Load() == on {
		return nil // already in the asked state — safe no-op
	}
	r.pinned.Store(on)
	s.persistPinned(r)
	if !r.ended.Load() {
		s.directory("upsert", s.view(r))
	}
	return nil
}

// persistPinned writes the flag off the caller's path: a DB blip never blocks
// the pin the console already saw — a restart restores the previous state at
// worst (the row is the source of truth on reload).
func (s *Service) persistPinned(r *room) {
	if s.st == nil || r == nil {
		return
	}
	go func() {
		wctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := s.st.SetLiveRoomPinned(wctx, r.id, r.pinned.Load()); err != nil {
			slog.Warn("live: pin write", "room", r.id, "err", err)
		}
	}()
}

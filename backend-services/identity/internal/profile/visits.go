package profile

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// VisitsWindow is how far back "Recent profile visits" looks. A month is what
// the screen promises, and it is also what keeps the list read an index range
// instead of a growing scan on an account that has been around for years.
const VisitsWindow = 30 * 24 * time.Hour

// VisitorView is one row of the visits screen: who came by and when. No
// follower counts — this list is about the person, not a ranking.
type VisitorView struct {
	Person PersonView `json:"person"`
	// At is the last time they opened the profile.
	At time.Time `json:"at"`
	// Visits is how many times in total they have opened it.
	Visits int32 `json:"visits"`
}

// ViewsEvent is the realtime payload behind [live.KindProfileViews].
type ViewsEvent struct {
	ProfileViews int64 `json:"profile_views"`
}

// Visit records that viewerID opened ownerID's profile.
//
// The visit is a side effect of a read, so it must never be able to fail the
// read: a broken counter is logged and swallowed. When the counter does move,
// the owner's cached view is patched in place (no re-read) and the new number
// is published on their topic, which is what makes the header climb while they
// are watching it.
func (s *Service) Visit(ctx context.Context, viewerID, ownerID int64) {
	if viewerID == ownerID || viewerID <= 0 || ownerID <= 0 {
		return
	}
	views, counted, err := s.store.RecordVisit(ctx, ownerID, viewerID)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) && !errors.Is(err, context.Canceled) {
			slog.Warn("profile visit", "owner", ownerID, "err", err)
		}
		return
	}
	if !counted {
		return
	}
	if v, ok := s.cache.get(ownerID); ok {
		v.ProfileViews = views
		s.cache.put(ownerID, v)
	}
	s.hub.Publish(ownerID, live.Event{
		Kind: live.KindProfileViews,
		Rev:  views,
		Data: ViewsEvent{ProfileViews: views},
	})
}

// Visitors pages the owner's recent profile visits, latest first.
func (s *Service) Visitors(ctx context.Context, userID int64, cursor string, limit int) ([]VisitorView, string, error) {
	edges, next, err := s.store.ListVisitors(ctx, userID, time.Now().Add(-VisitsWindow), cursor, limit)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, "", httpx.E(http.StatusBadRequest, "invalid_cursor", "That cursor is not valid.")
		}
		return nil, "", err
	}
	people := make([]store.Author, len(edges))
	for i, e := range edges {
		people[i] = e.Author
	}
	// The viewer here is the owner: the rows carry "do I follow this person",
	// so the list can offer Follow without a second read.
	views, err := s.people(ctx, userID, people)
	if err != nil {
		return nil, "", err
	}
	out := make([]VisitorView, 0, len(edges))
	for i, e := range edges {
		out = append(out, VisitorView{Person: views[i], At: e.LastAt, Visits: e.Visits})
	}
	return out, next, nil
}

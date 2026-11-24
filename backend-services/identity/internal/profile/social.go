package profile

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"xani.dev/identity/internal/levels"
	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// PersonView is another account as a list row or a public profile header shows
// it: what a follower list, a search result and a post's author all share.
type PersonView struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	AvatarURL string `json:"avatar_url,omitempty"`
	Verified  bool   `json:"verified"`
	// FaceVerified: passed face verification (only filled on the single
	// profile read — list rows skip it so lists stay at two probes).
	FaceVerified bool  `json:"face_verified,omitempty"`
	Followers    int32 `json:"followers"`
	// Following is true when the caller follows this person.
	Following bool `json:"following"`
	// FollowsYou is true when this person follows the caller (mutual hint).
	FollowsYou bool `json:"follows_you"`
	// Bio / Status are only filled on the public profile read.
	Bio    string `json:"bio,omitempty"`
	Status string `json:"status,omitempty"`
	// FollowingCount is only filled on the public profile read.
	FollowingCount int32 `json:"following_count,omitempty"`
	// FrameURL/FrameMime: the avatar frame this person is wearing (key or
	// absolute; the client resolves keys the same way it does avatar_url).
	FrameURL  string `json:"frame_url,omitempty"`
	FrameMime string `json:"frame_mime,omitempty"`
	// BadgeURL/BadgeMime: the badge worn next to the name, same contract.
	BadgeURL  string `json:"badge_url,omitempty"`
	BadgeMime string `json:"badge_mime,omitempty"`
	// SenderLevel / ReceiverLevel: gifting rungs reached (nil: none yet).
	SenderLevel   *levels.View `json:"sender_level,omitempty"`
	ReceiverLevel *levels.View `json:"receiver_level,omitempty"`
	// SentCoins / ReceivedCoins: lifetime gifting totals (coins gifted out,
	// coins received as gifts). Already on the Author row the levels read
	// from, so a follower list shows them at zero extra query cost.
	SentCoins     int64 `json:"sent_coins"`
	ReceivedCoins int64 `json:"received_coins"`
	// RoleTitles: live membership titles (Host, Agency, …), newest first.
	// Filled only on the single-profile read, never on list rows.
	RoleTitles []string `json:"role_titles,omitempty"`
	// LiveRoomID / LiveKind / LiveTitle: the host's open room when the
	// caller may see it (profile, search, followers/following). Empty when
	// they are not live, the host is away, the room is private, the caller
	// is the host, or the caller may not see a friends-only room. Stamped
	// by the API layer from in-memory HostLive — never a DB probe per row.
	LiveRoomID string `json:"live_room_id,omitempty"`
	LiveKind   string `json:"live_kind,omitempty"`
	LiveTitle  string `json:"live_title,omitempty"`
	// Country: ISO-3166 alpha-2 for the flag next to the name. Empty = none.
	Country string `json:"country,omitempty"`
	// Gender: "" | male | female | prefer_not. Empty / prefer_not draw nothing.
	Gender string `json:"gender,omitempty"`
}

// FollowView is the ack for a follow toggle: the caller's and the target's
// counters after the change, so both screens snap to truth with no re-read.
type FollowView struct {
	UserID      string `json:"user_id"`
	Following   bool   `json:"following"`
	Followers   int32  `json:"followers"`    // the target's follower count
	MyFollowing int32  `json:"my_following"` // the caller's following count
}

// Follow sets or clears "viewer follows target". Both profiles' cached views
// are dropped and re-published so every device of either account moves its
// counter at once.
func (s *Service) Follow(ctx context.Context, viewerID, targetID int64, on bool) (FollowView, error) {
	counts, err := s.store.SetFollow(ctx, viewerID, targetID, on)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrSelfFollow):
			return FollowView{}, httpx.E(http.StatusUnprocessableEntity, "self_follow", "You cannot follow yourself.")
		case errors.Is(err, store.ErrNotFound):
			return FollowView{}, httpx.E(http.StatusNotFound, "not_found", "That account is not available.")
		}
		return FollowView{}, err
	}
	s.cache.drop(viewerID)
	s.cache.drop(targetID)
	// Re-read (cheap, indexed) and publish so the counters on both accounts'
	// screens move without a refresh.
	for _, id := range []int64{viewerID, targetID} {
		if v, err := s.Me(ctx, id); err == nil {
			s.hub.Publish(id, live.Event{Kind: live.KindProfile, Rev: v.Rev, Data: v})
		}
	}
	return FollowView{
		UserID: strconv.FormatInt(targetID, 10), Following: on,
		Followers: counts.FolloweeFollowers, MyFollowing: counts.FollowerFollowing,
	}, nil
}

// Search finds people by @username, email or name. Answers within the typing
// cadence: three index probes, no scan.
func (s *Service) Search(ctx context.Context, viewerID int64, q string, limit int) ([]PersonView, error) {
	q = strings.TrimSpace(q)
	if len(q) < 2 && !strings.ContainsRune(q, '@') {
		return []PersonView{}, nil
	}
	people, err := s.store.SearchUsers(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	return s.people(ctx, viewerID, people)
}

// Person is another account's public header, with the viewer's relation to it.
func (s *Service) Person(ctx context.Context, viewerID, id int64) (PersonView, error) {
	p, err := s.store.GetProfile(ctx, id)
	if err != nil {
		return PersonView{}, mapStoreErr(err)
	}
	flags, err := s.store.FollowingFlags(ctx, viewerID, []int64{id})
	if err != nil {
		return PersonView{}, err
	}
	back, err := s.store.FollowingFlags(ctx, id, []int64{viewerID})
	if err != nil {
		return PersonView{}, err
	}
	worn, err := s.store.ActiveItems(ctx, []int64{id})
	if err != nil {
		return PersonView{}, err
	}
	frame := worn[id]["frame"]
	badge := worn[id]["badge"]
	out := PersonView{
		ID: strconv.FormatInt(p.UserID, 10), Username: p.Username, FullName: p.FullName,
		AvatarURL: p.AvatarURL, Verified: p.EmailVerified, Followers: p.FollowerCount,
		Following: flags[id], FollowsYou: back[viewerID],
		Bio: p.Bio, Status: p.Status, FollowingCount: p.FollowingCount,
		FrameURL: frame.AssetKey, FrameMime: frame.AssetMime,
		BadgeURL: badge.AssetKey, BadgeMime: badge.AssetMime,
		Country: strings.ToUpper(strings.TrimSpace(p.Country)),
		Gender:  genderName(p.Gender),
	}
	if s.levels != nil {
		totals, err := s.store.GiftTotalsByIDs(ctx, []int64{id})
		if err != nil {
			return PersonView{}, err
		}
		t := totals[id]
		out.SentCoins, out.ReceivedCoins = t.SentCoins, t.ReceivedCoins
		out.SenderLevel, out.ReceiverLevel = s.levels.Sender(ctx, t.SentCoins), s.levels.Receiver(ctx, t.ReceivedCoins)
	}
	if st, err := s.store.FaceStatus(ctx, id); err == nil {
		out.FaceVerified = st == store.FaceVerifiedS
	}
	if titles, err := s.store.UserLiveRoleTitles(ctx, id); err == nil {
		out.RoleTitles = titles
	}
	return out, nil
}

// Followers pages who follows userID; Following pages who userID follows.
func (s *Service) Followers(ctx context.Context, viewerID, userID int64, cursor string, limit int) ([]PersonView, string, error) {
	edges, next, err := s.store.ListFollowers(ctx, userID, cursor, limit)
	return s.edges(ctx, viewerID, edges, next, err)
}

func (s *Service) Following(ctx context.Context, viewerID, userID int64, cursor string, limit int) ([]PersonView, string, error) {
	edges, next, err := s.store.ListFollowing(ctx, userID, cursor, limit)
	return s.edges(ctx, viewerID, edges, next, err)
}

// Blocked is the caller's own blocked list; nobody else can read it.
func (s *Service) Blocked(ctx context.Context, userID int64, cursor string, limit int) ([]PersonView, string, error) {
	edges, next, err := s.store.ListBlocked(ctx, userID, cursor, limit)
	return s.edges(ctx, userID, edges, next, err)
}

// LiveBlocked is who the caller, as a host, keeps out of their lives.
func (s *Service) LiveBlocked(ctx context.Context, hostID int64, cursor string, limit int) ([]PersonView, string, error) {
	edges, next, err := s.store.ListLiveBans(ctx, hostID, cursor, limit)
	return s.edges(ctx, hostID, edges, next, err)
}

func (s *Service) edges(ctx context.Context, viewerID int64, edges []store.FollowEdge, next string, err error) ([]PersonView, string, error) {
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
	views, err := s.people(ctx, viewerID, people)
	return views, next, err
}

// people stitches the viewer's relation onto a list in two probes.
func (s *Service) people(ctx context.Context, viewerID int64, list []store.Author) ([]PersonView, error) {
	ids := make([]int64, len(list))
	for i, a := range list {
		ids[i] = a.ID
	}
	following, err := s.store.FollowingFlags(ctx, viewerID, ids)
	if err != nil {
		return nil, err
	}
	followsYou, err := s.store.FollowersOf(ctx, viewerID, ids)
	if err != nil {
		return nil, err
	}
	out := make([]PersonView, 0, len(list))
	for _, a := range list {
		v := PersonView{
			ID: strconv.FormatInt(a.ID, 10), Username: a.Username, FullName: a.FullName,
			AvatarURL: a.AvatarURL, Verified: a.Verified, Followers: a.FollowerCount,
			Following: following[a.ID], FollowsYou: followsYou[a.ID], Status: a.Status,
			FrameURL: a.FrameKey, FrameMime: a.FrameMime,
			BadgeURL: a.BadgeKey, BadgeMime: a.BadgeMime,
			SentCoins: a.SentCoins, ReceivedCoins: a.ReceivedCoins,
		}
		if s.levels != nil {
			v.SenderLevel, v.ReceiverLevel = s.levels.Sender(ctx, a.SentCoins), s.levels.Receiver(ctx, a.ReceivedCoins)
		}
		out = append(out, v)
	}
	return out, nil
}

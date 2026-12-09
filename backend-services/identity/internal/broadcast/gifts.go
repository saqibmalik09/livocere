package broadcast

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"

	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// KindGift is one gift landing in a room, on the room stream: every device
// inside renders the same animation from this one frame, no read needed.
const KindGift = "live_gift"

const (
	// giftCatalogTTL bounds how stale the app's gift sheet can be after an
	// admin edit; the admin write also drops the cache, so this is the floor
	// for a second process.
	giftCatalogTTL = 30 * time.Second
	maxGiftCount   = 1_000
	maxCombo       = 9_999
	maxClientID    = 64
	// maxGiftReceivers bounds one multi-select send: the sheet caps at the
	// same number, and the whole tap is at most this many ledger rows.
	maxGiftReceivers = 20
)

// Wallets is the profile service's balance surface: after a gift moves
// coins, the sender's and receiver's open streams learn the new numbers.
type Wallets interface {
	BalanceMoved(userID int64, b store.Balance)
}

// Policy is the dashboard-editable gift split (settings.Cache satisfies it).
type Policy interface {
	Int(key string, def int) int
	String(key, def string) string
	Bool(key string, def bool) bool
}

const (
	// KeyReceiverBps is the receiver's share of a gift in basis points.
	KeyReceiverBps = "gifts.receiver_bps"
	// KeyPlatformUserID is the account the platform cut is booked to. Empty
	// or 0 falls back to the first superadmin (roles are data, not code).
	KeyPlatformUserID = "gifts.platform_user_id"
	// RolePlatformOwner is the role slug that owns the cut by default.
	RolePlatformOwner = "administrator"

	// Welcome / game-win toast frame keys (same strings as settings.Key*).
	// Kept here so the room path does not import the settings package.
	KeyWelcomeBannerKey    = "live.welcome_banner_key"
	KeyWelcomeBannerActive = "live.welcome_banner_active"
	KeyGameWinBannerKey    = "live.game_win_banner_key"
	KeyGameWinBannerActive = "live.game_win_banner_active"
	KeyGameWinShowImage    = "live.game_win_show_image"
	KeyGameWinShowName     = "live.game_win_show_name"
	// SVGA sprite keys the win frame composites the winner's photo and the
	// game's picture into. Empty = the app uses the artwork's own naming.
	KeyGameWinAvatarKey = "live.game_win_avatar_key"
	KeyGameWinGameKey   = "live.game_win_game_key"

	// Normal-gift room strip frame + the sprite keys it composites the gift's
	// listing picture and the two faces into (same strings as settings.Key*).
	KeyGiftSendBannerKey    = "live.gift_send_banner_key"
	KeyGiftSendBannerActive = "live.gift_send_banner_active"
	KeyGiftSendGiftKey      = "live.gift_send_gift_key"
	KeyGiftSendReceiverKey  = "live.gift_send_receiver_key"
	KeyGiftSendSenderKey    = "live.gift_send_sender_key"
	// Lucky-win sound (same strings as settings.Key*). Empty / inactive
	// means the room keeps whatever the gift itself plays.
	KeyLuckyWinSoundKey    = "live.lucky_win_sound_key"
	KeyLuckyWinSoundActive = "live.lucky_win_sound_active"

	defaultReceiverBps = 9_000
	platformIDTTL      = 5 * time.Minute
)

// GiftView is a catalog item as the sheet renders it — absolute URLs, price,
// and how long the room holds it on screen.
type GiftView struct {
	ID            string `json:"id"`
	CategoryID    string `json:"category_id"`
	Title         string `json:"title"`
	CoinPrice     int64  `json:"coin_price"`
	ListingURL    string `json:"listing_url,omitempty"`
	AnimationURL  string `json:"animation_url,omitempty"`
	AnimationMime string `json:"animation_mime,omitempty"`
	SoundURL      string `json:"sound_url,omitempty"`
	SoundMime     string `json:"sound_mime,omitempty"`
	DurationMs    int    `json:"duration_ms"`
	// Lucky: the sheet keeps this gift selected and every tap sends again.
	Lucky bool `json:"lucky"`
}

// GiftCategoryView is one tab of the sheet.
type GiftCategoryView struct {
	ID    string     `json:"id"`
	Title string     `json:"title"`
	Lucky bool       `json:"lucky"`
	Gifts []GiftView `json:"gifts"`
}

// GiftCatalogView is the whole sheet in one read.
type GiftCatalogView struct {
	Categories []GiftCategoryView `json:"categories"`
	// Rev changes when the catalog does; clients cache by it.
	Rev int64 `json:"rev"`
}

// GiftEvent is one gift landing: the frame on the room stream and the
// sender's reply. It carries everything the overlay needs.
type GiftEvent struct {
	ID     string `json:"id"`
	RoomID string `json:"room_id"`
	// ClientID echoes the sender's idempotency key so their optimistic
	// preview settles instead of playing twice.
	ClientID string   `json:"client_id,omitempty"`
	Gift     GiftView `json:"gift"`
	Sender   Person   `json:"sender"`
	Receiver Person   `json:"receiver"`
	// Receivers lists everyone a multi-select send landed on (present only
	// when there is more than one). Receiver stays the first of them, so a
	// client that knows nothing about multi-send still renders one sane
	// banner — and the room plays ONE animation for the whole bundle.
	Receivers  []Person `json:"receivers,omitempty"`
	Count      int      `json:"count"`
	Combo      int      `json:"combo"`
	TotalCoins int64    `json:"total_coins"`
	// ReceiverDiamonds is what landed in the receiver's wallet.
	ReceiverDiamonds int64 `json:"receiver_diamonds"`
	// ReceiverTodayDiamonds is the receiver's business-day total after this
	// gift; ReceiverLiveCoins their seat total in this live; CashbackCoins
	// what the sender got back (engine path; zero on the legacy split).
	ReceiverTodayDiamonds int64 `json:"receiver_today_diamonds,omitempty"`
	ReceiverLiveCoins     int64 `json:"receiver_live_coins,omitempty"`
	CashbackCoins         int64 `json:"cashback_coins,omitempty"`
	// RandomWinCoins is what the random-reward draw paid the sender on this
	// gift, so the whole room can celebrate it and not only the sender.
	// Zero (and omitted) on every gift that did not win, which is almost all
	// of them; always zero on the legacy split, which has no draw.
	RandomWinCoins int64 `json:"random_win_coins,omitempty"`
	// RandomWinBanner is the absolute URL of the admin-styled toast frame
	// for this win (empty → clients keep the plain strip). Same image for
	// every device in the room; omitted when the policy has no active banner.
	RandomWinBanner string `json:"random_win_banner,omitempty"`
	// RandomWinSound is the absolute URL of the dashboard's lucky-win
	// sound. Omitted when Settings has no file, when it is not active, or
	// on every gift that did not win. Clients that do not know this field
	// keep the gift's own sound they always had.
	RandomWinSound string `json:"random_win_sound,omitempty"`
	// GiftSendBanner is the absolute URL of the dashboard's normal-gift room
	// strip (an SVGA the device composites three pictures into). Omitted when
	// no frame is configured, when it is not active, and on every gift that
	// also won the random draw — a lucky win keeps its own strip. Clients
	// that do not know this field keep the plain gift banner they always had.
	GiftSendBanner string `json:"gift_send_banner,omitempty"`
	// GiftSendGiftKey / GiftSendReceiverKey / GiftSendSenderKey are sprite
	// image keys inside that frame: where the gift's listing picture, the
	// receiver's photo and the sender's photo are drawn. Only meaningful
	// alongside GiftSendBanner, so they ride with it; empty lets the app
	// match the artwork's own naming.
	GiftSendGiftKey     string `json:"gift_send_gift_key,omitempty"`
	GiftSendReceiverKey string `json:"gift_send_receiver_key,omitempty"`
	GiftSendSenderKey   string `json:"gift_send_sender_key,omitempty"`
	// RoomCoins is the room's running coin total after this gift.
	RoomCoins int64 `json:"room_coins"`
	// RoomDiamonds is the room's running credited-diamonds total after this
	// gift — what the 💎 pill shows. Coins are the spend; this is the earn.
	RoomDiamonds int64 `json:"room_diamonds"`
	AtMs         int64 `json:"at_ms"`
}

// WalletView is the sender's balance after the debit.
type WalletView struct {
	Coins    int64 `json:"coins"`
	Diamonds int64 `json:"diamonds"`
	Beans    int64 `json:"beans"`
	Rev      int64 `json:"rev"`
}

// SendGiftResult is the sender's reply.
type SendGiftResult struct {
	Gift    GiftEvent  `json:"gift"`
	Balance WalletView `json:"balance"`
	// Replayed: this client_id was already sent; nothing moved.
	Replayed bool `json:"replayed,omitempty"`
}

// SendGiftInput is the sender's form.
type SendGiftInput struct {
	GiftID     int64
	ReceiverID int64 // 0 = the host
	// ReceiverIDs is the sheet's multi-select: every id gets its own copy of
	// the gift (its own ledger row, its own split) and the sender pays
	// price × Count × len(ReceiverIDs). Empty falls back to ReceiverID.
	ReceiverIDs []int64
	Count       int // ≥1; a multi-send bundle
	Combo       int // position in the sender's streak (lucky gifts)
	ClientID    string
}

// GiftRecord is one ledger row as the app / admin lists it.
type GiftRecord struct {
	ID         string `json:"id"`
	RoomID     string `json:"room_id"`
	Sender     Person `json:"sender"`
	Receiver   Person `json:"receiver"`
	GiftID     string `json:"gift_id"`
	GiftTitle  string `json:"gift_title"`
	ListingURL string `json:"listing_url,omitempty"`
	UnitCoins  int64  `json:"unit_coins"`
	Count      int    `json:"count"`
	TotalCoins int64  `json:"total_coins"`
	// ReceiverDiamonds / PlatformDiamonds is the split of TotalCoins.
	ReceiverDiamonds int64  `json:"receiver_diamonds"`
	PlatformDiamonds int64  `json:"platform_diamonds"`
	Combo            int    `json:"combo"`
	AtMs             int64  `json:"at_ms"`
	At               string `json:"at"`
}

// GiftTotals heads a statement.
type GiftTotals struct {
	ReceivedCoins    int64 `json:"received_coins"`
	ReceivedDiamonds int64 `json:"received_diamonds"`
	ReceivedCount    int64 `json:"received_count"`
	SentCoins        int64 `json:"sent_coins"`
	SentCount        int64 `json:"sent_count"`
}

// PlatformTotals is the operator's take across every gift.
type PlatformTotals struct {
	Diamonds    int64  `json:"diamonds"`
	Coins       int64  `json:"coins"`
	Gifts       int64  `json:"gifts"`
	ReceiverBps int    `json:"receiver_bps"`
	PlatformID  string `json:"platform_user_id,omitempty"`
}

// PlatformGiftTotals is the admin dashboard's revenue header.
func (s *Service) PlatformGiftTotals(ctx context.Context) (PlatformTotals, error) {
	t, err := s.st.PlatformGiftTotals(ctx)
	if err != nil {
		return PlatformTotals{}, mapErr(err)
	}
	bps, id := s.split(ctx)
	out := PlatformTotals{Diamonds: t.Diamonds, Coins: t.Coins, Gifts: t.Gifts, ReceiverBps: bps}
	if id > 0 {
		out.PlatformID = id64(id)
	}
	return out, nil
}

// giftCatalog is the in-memory copy of the active catalog.
type giftCatalog struct {
	view    GiftCatalogView
	byID    map[int64]GiftView
	fetched time.Time
}

type giftState struct {
	mu     sync.RWMutex
	cat    *giftCatalog
	flight singleflight.Group
	tries  *httpx.RateLimiter

	// platform is the resolved cut owner: id + when it was resolved. Read
	// lock-free on every send; refreshed off the path once per platformIDTTL.
	platform   atomic.Int64
	platformAt atomic.Int64 // unix ms
}

// split is the receiver's share and the platform account for this send.
// Policy reads are in-memory (settings cache); the role lookup is at most one
// query per platformIDTTL per process, singleflighted, never on a hot path
// while a cached answer exists.
func (s *Service) split(ctx context.Context) (bps int, platformID int64) {
	bps = defaultReceiverBps
	if s.policy != nil {
		if v := s.policy.Int(KeyReceiverBps, defaultReceiverBps); v > 0 && v <= 10_000 {
			bps = v
		}
		if v := strings.TrimSpace(s.policy.String(KeyPlatformUserID, "")); v != "" {
			if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
				return bps, id
			}
		}
		if id := s.policy.Int(KeyPlatformUserID, 0); id > 0 {
			return bps, int64(id)
		}
	}
	now := time.Now().UnixMilli()
	if id := s.gifts.platform.Load(); id > 0 && now-s.gifts.platformAt.Load() < platformIDTTL.Milliseconds() {
		return bps, id
	}
	v, err, _ := s.gifts.flight.Do("platform", func() (any, error) {
		id, err := s.st.FirstUserWithRole(ctx, RolePlatformOwner)
		if err != nil {
			return int64(0), err
		}
		s.gifts.platform.Store(id)
		s.gifts.platformAt.Store(time.Now().UnixMilli())
		return id, nil
	})
	if err != nil {
		// Keep the last known owner rather than dropping the cut on the
		// floor; the gift row still records platform_diamonds either way.
		return bps, s.gifts.platform.Load()
	}
	return bps, v.(int64)
}

// PlatformAccount is the account store purchases (frames, VIP…) are booked
// to — the same resolution as the gift cut (settings override, then the first
// superadmin), on the same cache, so "the administrator" is one account
// everywhere money lands.
func (s *Service) PlatformAccount(ctx context.Context) int64 {
	_, id := s.split(ctx)
	return id
}

func newGiftState() *giftState {
	return &giftState{
		// Ten a second sustained, thirty in a burst, per sender: a lucky combo
		// is fast; a script is not faster.
		tries: httpx.NewRateLimiter(600, 30, 200_000),
	}
}

// ─── catalog ─────────────────────────────────────────────────────────────────

// GiftCatalog is the sheet's read: cached, singleflighted, absolute URLs.
func (s *Service) GiftCatalog(ctx context.Context) (GiftCatalogView, error) {
	c, err := s.catalog(ctx)
	if err != nil {
		return GiftCatalogView{}, mapErr(err)
	}
	return c.view, nil
}

// InvalidateGiftCatalog drops the cache after an admin write.
func (s *Service) InvalidateGiftCatalog() {
	s.gifts.mu.Lock()
	s.gifts.cat = nil
	s.gifts.mu.Unlock()
	if s.gifting != nil {
		s.gifting.Invalidate()
	}
}

func (s *Service) catalog(ctx context.Context) (*giftCatalog, error) {
	s.gifts.mu.RLock()
	c := s.gifts.cat
	s.gifts.mu.RUnlock()
	if c != nil && time.Since(c.fetched) < giftCatalogTTL {
		return c, nil
	}
	v, err, _ := s.gifts.flight.Do("catalog", func() (any, error) {
		cats, gifts, err := s.st.ActiveGiftCatalog(ctx)
		if err != nil {
			// Serve the stale copy over an error wall: the sheet must open.
			if c != nil {
				return c, nil
			}
			return nil, err
		}
		fresh := s.buildCatalog(cats, gifts)
		s.gifts.mu.Lock()
		s.gifts.cat = fresh
		s.gifts.mu.Unlock()
		return fresh, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*giftCatalog), nil
}

func (s *Service) buildCatalog(cats []store.GiftCategory, gifts []store.Gift) *giftCatalog {
	lucky := make(map[int64]bool, len(cats))
	byCat := make(map[int64][]GiftView, len(cats))
	byID := make(map[int64]GiftView, len(gifts))
	var rev int64
	for _, c := range cats {
		lucky[c.ID] = c.Lucky
		if t := c.UpdatedAt.UnixMilli(); t > rev {
			rev = t
		}
	}
	for _, g := range gifts {
		v := s.giftView(g, lucky[g.CategoryID])
		byCat[g.CategoryID] = append(byCat[g.CategoryID], v)
		byID[g.ID] = v
		if t := g.UpdatedAt.UnixMilli(); t > rev {
			rev = t
		}
	}
	out := make([]GiftCategoryView, 0, len(cats))
	for _, c := range cats {
		items := byCat[c.ID]
		if len(items) == 0 {
			continue // an empty tab is noise on a phone
		}
		out = append(out, GiftCategoryView{ID: id64(c.ID), Title: c.Title, Lucky: c.Lucky, Gifts: items})
	}
	return &giftCatalog{view: GiftCatalogView{Categories: out, Rev: rev}, byID: byID, fetched: time.Now()}
}

func (s *Service) giftView(g store.Gift, lucky bool) GiftView {
	return GiftView{
		ID: id64(g.ID), CategoryID: id64(g.CategoryID), Title: g.Title, CoinPrice: g.CoinPrice,
		ListingURL: s.mediaURL(g.ListingKey), AnimationURL: s.mediaURL(g.AnimationKey), AnimationMime: g.AnimationMime,
		SoundURL: s.mediaURL(g.SoundKey), SoundMime: g.SoundMime, DurationMs: g.DurationMs, Lucky: lucky,
	}
}

func (s *Service) mediaURL(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	if strings.HasPrefix(key, "http://") || strings.HasPrefix(key, "https://") {
		return key
	}
	if s.mediaBase == "" {
		return key
	}
	return s.mediaBase + "/" + strings.TrimLeft(key, "/")
}

// GiftListingURL is the catalog picture of a gift, from the warm cache only
// (a retired gift draws no picture rather than costing a read per row).
func (s *Service) GiftListingURL(ctx context.Context, id int64) string {
	c, err := s.catalog(ctx)
	if err != nil {
		return ""
	}
	if g, ok := c.byID[id]; ok {
		return g.ListingURL
	}
	return ""
}

// giftByID answers from the cache, falling back to one read for a gift that
// was just activated (the cache is at most giftCatalogTTL behind).
func (s *Service) giftByID(ctx context.Context, id int64) (GiftView, bool) {
	c, err := s.catalog(ctx)
	if err == nil {
		if g, ok := c.byID[id]; ok {
			return g, true
		}
	}
	g, err := s.st.GetGift(ctx, id)
	if err != nil || g.Status != store.GiftStatusActive {
		return GiftView{}, false
	}
	cat, err := s.st.GetGiftCategory(ctx, g.CategoryID)
	if err != nil || cat.Status != store.GiftStatusActive {
		return GiftView{}, false
	}
	return s.giftView(g, cat.Lucky), true
}

// ─── send ────────────────────────────────────────────────────────────────────

// SendGift moves the coins and lands the gift in the room. The reply is the
// sender's settled frame and balance; everyone inside receives the same frame
// on the room stream. Idempotent on ClientID.
func (s *Service) SendGift(ctx context.Context, sender, roomID int64, in SendGiftInput) (SendGiftResult, error) {
	r := s.get(roomID)
	if r == nil {
		return SendGiftResult{}, errGone()
	}
	if sender != r.host && !r.isInside(sender) {
		return SendGiftResult{}, httpx.E(http.StatusForbidden, "not_in_room", "Join the live to send gifts.")
	}
	if in.GiftID <= 0 {
		return SendGiftResult{}, httpx.E(http.StatusBadRequest, "invalid_gift", "Pick a gift.")
	}
	// One tap may land on several people (the sheet's multi-select): each
	// receiver gets their own copy — their own ledger row, their own split —
	// and the sender pays for every one of them. A single id is the same list
	// with one entry, so the rules below hold for both.
	receivers := make([]int64, 0, len(in.ReceiverIDs)+1)
	seenRecv := make(map[int64]struct{}, len(in.ReceiverIDs)+1)
	addRecv := func(id int64) {
		if id <= 0 {
			id = r.host
		}
		if _, ok := seenRecv[id]; ok {
			return
		}
		seenRecv[id] = struct{}{}
		receivers = append(receivers, id)
	}
	for _, id := range in.ReceiverIDs {
		addRecv(id)
	}
	if len(receivers) == 0 {
		addRecv(in.ReceiverID)
	}
	if len(receivers) > maxGiftReceivers {
		return SendGiftResult{}, httpx.E(http.StatusBadRequest, "invalid_receivers",
			fmt.Sprintf("Send to up to %d people at once.", maxGiftReceivers))
	}
	// Sending to yourself is allowed: the coins convert into diamonds at the
	// same split as any other gift, and the room sees the animation. During a
	// PK the opponent host is a receiver too: their coins score on their half.
	for _, receiver := range receivers {
		if receiver != sender && receiver != r.host && !r.isInside(receiver) && !pkHostOf(r, receiver) {
			return SendGiftResult{}, httpx.E(http.StatusBadRequest, "receiver_left", "Someone you picked is no longer in the live.")
		}
	}
	count := in.Count
	if count <= 0 {
		count = 1
	}
	if count > maxGiftCount {
		return SendGiftResult{}, httpx.E(http.StatusBadRequest, "invalid_count", "Send up to 1000 at once.")
	}
	combo := in.Combo
	if combo <= 0 {
		combo = 1
	}
	if combo > maxCombo {
		combo = maxCombo
	}
	clientID := strings.TrimSpace(in.ClientID)
	if len(clientID) > maxClientID {
		clientID = clientID[:maxClientID]
	}
	if clientID == "" {
		clientID = id64(s.ids()) // no replay protection, still unique
	}
	if !s.gifts.tries.Allow(id64(sender)) {
		return SendGiftResult{}, httpx.E(http.StatusTooManyRequests, "too_fast", "Slow down a moment.")
	}
	for _, receiver := range receivers {
		if receiver != r.host && receiver != sender {
			// The door already checked the host; a viewer-to-viewer gift
			// checks the pair once here. The list is bounded by
			// maxGiftReceivers, so this is at most a handful of point reads.
			blocked, err := s.st.Blocked(ctx, receiver, sender)
			if err != nil {
				return SendGiftResult{}, mapErr(err)
			}
			if blocked {
				return SendGiftResult{}, httpx.E(http.StatusForbidden, "blocked", "You cannot send gifts to this account.")
			}
		}
	}
	if s.gifting != nil {
		if len(receivers) > 1 {
			return s.sendEngineMulti(ctx, r, roomID, sender, receivers, in.GiftID, count, combo, clientID)
		}
		return s.sendEngine(ctx, r, roomID, sender, receivers[0], in.GiftID, count, combo, clientID)
	}

	gift, ok := s.giftByID(ctx, in.GiftID)
	if !ok {
		return SendGiftResult{}, httpx.E(http.StatusNotFound, "gift_unavailable", "That gift is not available right now.")
	}
	if len(receivers) > 1 {
		return s.sendLegacyMulti(ctx, r, roomID, sender, receivers, gift, count, combo, clientID)
	}
	receiver := receivers[0]

	// Sender and receiver briefs before the money moves: the frame must be
	// complete the instant the transaction commits.
	people, err := s.peopleBriefs(ctx, r, []int64{sender, receiver})
	if err != nil {
		return SendGiftResult{}, mapErr(err)
	}
	from, to := people[sender], people[receiver]
	from.Role, to.Role = r.roleOf(sender), r.roleOf(receiver)

	giftID, _ := strconv.ParseInt(gift.ID, 10, 64)
	idem := id64(roomID) + ":" + id64(sender) + ":" + clientID
	bps, platformID := s.split(ctx)
	gin := store.SendGiftInput{
		ID: s.ids(), EntryIDs: [3]int64{s.ids(), s.ids(), s.ids()},
		RoomID: roomID, SenderID: sender, ReceiverID: receiver,
		GiftID: giftID, GiftTitle: gift.Title, UnitCoins: gift.CoinPrice,
		Count: count, Combo: combo, IdemKey: idem,
		ReceiverBps: bps, PlatformID: platformID,
	}
	if s.rewards != nil {
		// Business-calendar day + dirty marker ride the gift transaction.
		gin.RewardDay, gin.RewardDirtyMask, gin.RewardDebounce = s.rewards.GiftTx(time.Now())
	}
	res, err := s.st.SendGift(ctx, gin)
	if err != nil {
		if errors.Is(err, store.ErrInsufficientFunds) {
			return SendGiftResult{}, httpx.E(http.StatusConflict, "insufficient_funds",
				"You do not have enough coins for this gift.")
		}
		slog.Error("live: send gift", "room", roomID, "sender", sender, "err", err)
		return SendGiftResult{}, mapErr(err)
	}

	if res.Applied {
		// The gift may have lifted either side a rung: the banner carries the
		// new picture, and the room's cached briefs follow.
		s.levelsMoved(ctx, r, res.Totals)
		if t, ok := res.Totals[sender]; ok {
			from.SenderLevel, from.ReceiverLevel = s.levelsOf(ctx, t.SentCoins, t.ReceivedCoins)
		}
		if t, ok := res.Totals[receiver]; ok {
			to.SenderLevel, to.ReceiverLevel = s.levelsOf(ctx, t.SentCoins, t.ReceivedCoins)
		}
	}

	bal := WalletView{Coins: res.Sender.Coins, Diamonds: res.Sender.Diamonds, Beans: res.Sender.Beans, Rev: res.Sender.Rev}
	ev := GiftEvent{
		ID: id64(res.Gift.ID), RoomID: id64(roomID), ClientID: clientID, Gift: gift,
		Sender: from, Receiver: to, Count: res.Gift.Count, Combo: res.Gift.Combo,
		TotalCoins: res.Gift.TotalCoins, ReceiverDiamonds: res.Gift.ReceiverDiamonds,
		AtMs: res.Gift.CreatedAt.UnixMilli(),
	}
	if !res.Applied {
		ev.RoomCoins = r.giftCoins.Load()
		ev.RoomDiamonds = r.giftDiamonds.Load()
		return SendGiftResult{Gift: ev, Balance: bal, Replayed: true}, nil
	}

	ev.RoomCoins = r.giftCoins.Add(res.Gift.TotalCoins)
	ev.RoomDiamonds = r.giftDiamonds.Add(res.Gift.ReceiverDiamonds)
	r.giftCount.Add(1)
	r.dirty.Store(true)
	// The receiver's seat box counts along (coalesced with everything else
	// moving on the stage; a combo is one frame, not fifty).
	s.stageCoins(r, receiver, res.Gift.TotalCoins, res.Gift.ReceiverDiamonds)
	s.pkCoins(r, receiver, res.Gift.TotalCoins, res.Gift.ReceiverDiamonds)
	s.pkSent(r, sender, res.Gift.TotalCoins)

	// One publish for the whole room (and the PK partner room while a fight
	// is on). Non-blocking; a wedged socket sheds, it never holds the reply.
	s.publishGift(r, &ev)

	// Balances: the sender's is in hand; the receiver's is one read, off the
	// sender's path. Both streams learn the new numbers without a refresh.
	if s.wallets != nil {
		s.wallets.BalanceMoved(sender, res.Sender)
		go func() {
			rctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if b, err := s.st.GetBalance(rctx, receiver); err == nil {
				s.wallets.BalanceMoved(receiver, b)
			}
		}()
	}
	return SendGiftResult{Gift: ev, Balance: bal}, nil
}

// requireCoins is the multi-send door: the whole bundle is priced up front so
// a sender who cannot cover it is told the exact gap before anything moves.
// The per-receiver transaction still enforces the balance — this check only
// turns "three landed, two bounced" into one clean refusal.
func (s *Service) requireCoins(ctx context.Context, sender, required int64, people int) error {
	bal, err := s.st.GetBalance(ctx, sender)
	if err != nil {
		return nil // the ledger inside each send stays the judge
	}
	if bal.Coins >= required {
		return nil
	}
	return httpx.E(http.StatusConflict, "insufficient_funds",
		fmt.Sprintf("Sending to %d people needs %d coins; you have %d.", people, required, bal.Coins))
}

// sendLegacyMulti is one tap landing the same gift on several people: one
// priced check at the door, then one ledger transaction per receiver — each
// idempotent on clientID+receiver, so a retried request re-lands exactly the
// copies that had not committed and never double-charges — and ONE room frame
// at the end. The room plays a single animation however many people were
// picked, while every receiver's split lands on their own wallet.
func (s *Service) sendLegacyMulti(ctx context.Context, r *room, roomID, sender int64, receivers []int64, gift GiftView, count, combo int, clientID string) (SendGiftResult, error) {
	required := gift.CoinPrice * int64(count) * int64(len(receivers))
	if err := s.requireCoins(ctx, sender, required, len(receivers)); err != nil {
		return SendGiftResult{}, err
	}

	people, err := s.peopleBriefs(ctx, r, append([]int64{sender}, receivers...))
	if err != nil {
		return SendGiftResult{}, mapErr(err)
	}
	from := people[sender]
	from.Role = r.roleOf(sender)

	giftID, _ := strconv.ParseInt(gift.ID, 10, 64)
	bps, platformID := s.split(ctx)
	baseIdem := id64(roomID) + ":" + id64(sender) + ":" + clientID

	ev := GiftEvent{RoomID: id64(roomID), ClientID: clientID, Gift: gift, Sender: from, Count: count, Combo: combo}
	var senderBal store.Balance
	applied := 0
	for _, receiver := range receivers {
		to := people[receiver]
		to.Role = r.roleOf(receiver)
		gin := store.SendGiftInput{
			ID: s.ids(), EntryIDs: [3]int64{s.ids(), s.ids(), s.ids()},
			RoomID: roomID, SenderID: sender, ReceiverID: receiver,
			GiftID: giftID, GiftTitle: gift.Title, UnitCoins: gift.CoinPrice,
			Count: count, Combo: combo, IdemKey: baseIdem + ":" + id64(receiver),
			ReceiverBps: bps, PlatformID: platformID,
		}
		if s.rewards != nil {
			gin.RewardDay, gin.RewardDirtyMask, gin.RewardDebounce = s.rewards.GiftTx(time.Now())
		}
		res, err := s.st.SendGift(ctx, gin)
		if err != nil {
			if len(ev.Receivers) > 0 {
				// Part of the bundle has committed: report what landed rather
				// than pretending nothing did. The receivers list is the truth.
				slog.Error("live: multi gift stopped short", "room", roomID, "sender", sender, "receiver", receiver, "err", err)
				break
			}
			if errors.Is(err, store.ErrInsufficientFunds) {
				return SendGiftResult{}, httpx.E(http.StatusConflict, "insufficient_funds",
					"You do not have enough coins for this gift.")
			}
			slog.Error("live: send gift (multi)", "room", roomID, "sender", sender, "receiver", receiver, "err", err)
			return SendGiftResult{}, mapErr(err)
		}
		senderBal = res.Sender
		if ev.ID == "" {
			ev.ID, ev.AtMs = id64(res.Gift.ID), res.Gift.CreatedAt.UnixMilli()
		}
		if res.Applied {
			applied++
			s.levelsMoved(ctx, r, res.Totals)
			if t, ok := res.Totals[sender]; ok {
				from.SenderLevel, from.ReceiverLevel = s.levelsOf(ctx, t.SentCoins, t.ReceivedCoins)
				ev.Sender = from
			}
			if t, ok := res.Totals[receiver]; ok {
				to.SenderLevel, to.ReceiverLevel = s.levelsOf(ctx, t.SentCoins, t.ReceivedCoins)
			}
			ev.RoomCoins = r.giftCoins.Add(res.Gift.TotalCoins)
			ev.RoomDiamonds = r.giftDiamonds.Add(res.Gift.ReceiverDiamonds)
			r.giftCount.Add(1)
			s.stageCoins(r, receiver, res.Gift.TotalCoins, res.Gift.ReceiverDiamonds)
			s.pkCoins(r, receiver, res.Gift.TotalCoins, res.Gift.ReceiverDiamonds)
			s.pkSent(r, sender, res.Gift.TotalCoins)
		}
		ev.TotalCoins += res.Gift.TotalCoins
		ev.ReceiverDiamonds += res.Gift.ReceiverDiamonds
		ev.Receivers = append(ev.Receivers, to)
	}
	ev.Receiver = ev.Receivers[0]
	if ev.AtMs == 0 {
		ev.AtMs = time.Now().UnixMilli()
	}
	bal := WalletView{Coins: senderBal.Coins, Diamonds: senderBal.Diamonds, Beans: senderBal.Beans, Rev: senderBal.Rev}
	if applied == 0 {
		// Every copy was a replay of an earlier request: nothing moved now.
		ev.RoomCoins = r.giftCoins.Load()
		ev.RoomDiamonds = r.giftDiamonds.Load()
		return SendGiftResult{Gift: ev, Balance: bal, Replayed: true}, nil
	}
	r.dirty.Store(true)

	// ONE publish for the whole bundle: the room plays one animation, the
	// banner names everyone, and each receiver's wallet already moved above.
	s.publishGift(r, &ev)

	if s.wallets != nil {
		s.wallets.BalanceMoved(sender, senderBal)
		landed := make([]int64, 0, len(ev.Receivers))
		for _, p := range ev.Receivers {
			if id, err := strconv.ParseInt(p.ID, 10, 64); err == nil && id != sender {
				landed = append(landed, id)
			}
		}
		go func() {
			rctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			for _, id := range landed {
				if b, err := s.st.GetBalance(rctx, id); err == nil {
					s.wallets.BalanceMoved(id, b)
				}
			}
		}()
	}
	return SendGiftResult{Gift: ev, Balance: bal}, nil
}

// publishGift puts the gift frame on the sender's room stream and, during a
// PK, on the partner room too — both hosts and every viewer who accepted the
// fight must see the same animation. The partner copy rewrites RoomID and
// carries that room's own coin totals so each side's pill stays honest.
// A system chat line ("gift") rides along so the comment list names who sent
// what to whom; the device localises the verb from Event.
//
// ev is taken by pointer only so the dashboard's gift strip is attached once,
// here, and the caller returns the very same frame to the sender: their reply
// and everyone else's stream frame must describe one gift the same way.
func (s *Service) publishGift(r *room, ev *GiftEvent) {
	if r == nil || s.hub == nil || ev == nil {
		return
	}
	s.attachGiftBanner(ev)
	s.attachLuckyWinSound(ev)
	s.hub.PublishRoom(r.id, live.Event{Kind: KindGift, Rev: ev.AtMs, Data: *ev})
	s.giftChatLine(r, *ev)

	b := r.pk.Load()
	if b == nil {
		return
	}
	otherID := b.left
	if r.id == b.left {
		otherID = b.right
	}
	if otherID == 0 || otherID == r.id {
		return
	}
	other := s.get(otherID)
	if other == nil || other.ended.Load() || other.pk.Load() != b {
		return
	}
	mirror := *ev
	mirror.RoomID = id64(other.id)
	// This gift landed in r's ledger; the partner room's totals are unchanged.
	// Send their current counters so clients never adopt the other side's pill.
	mirror.RoomCoins = other.giftCoins.Load()
	mirror.RoomDiamonds = other.giftDiamonds.Load()
	s.hub.PublishRoom(other.id, live.Event{Kind: KindGift, Rev: ev.AtMs, Data: mirror})
	s.giftChatLine(other, mirror)
}

// giftSendBannerURL is the absolute URL of the styled normal-gift room strip
// when the dashboard has uploaded a frame and flipped Active on; empty
// otherwise. Policy reads are in-memory, so this costs no query per gift.
func (s *Service) giftSendBannerURL() string {
	if s.policy == nil || !s.policy.Bool(KeyGiftSendBannerActive, false) {
		return ""
	}
	return s.mediaURL(s.policy.String(KeyGiftSendBannerKey, ""))
}

// attachGiftBanner puts the dashboard's gift strip, and the sprite slots the
// three pictures are composited into, on the frame every device in the room
// reads. A gift that also won the random draw is a lucky win and keeps the
// lucky strip, so it never carries this one. Everything is optional: a device
// that reads none of these fields behaves exactly as it did before.
func (s *Service) attachGiftBanner(ev *GiftEvent) {
	if ev == nil || ev.RandomWinCoins > 0 {
		return
	}
	banner := s.giftSendBannerURL()
	if banner == "" {
		return
	}
	ev.GiftSendBanner = banner
	ev.GiftSendGiftKey = strings.TrimSpace(s.policy.String(KeyGiftSendGiftKey, ""))
	ev.GiftSendReceiverKey = strings.TrimSpace(s.policy.String(KeyGiftSendReceiverKey, ""))
	ev.GiftSendSenderKey = strings.TrimSpace(s.policy.String(KeyGiftSendSenderKey, ""))
}

// attachLuckyWinSound puts the dashboard's lucky-win audio on a frame that
// actually paid a random-reward win. Off, missing, or a gift that did not
// win leaves RandomWinSound empty so old apps and non-wins stay silent.
func (s *Service) attachLuckyWinSound(ev *GiftEvent) {
	if ev == nil || ev.RandomWinCoins <= 0 || s.policy == nil {
		return
	}
	if !s.policy.Bool(KeyLuckyWinSoundActive, false) {
		return
	}
	ev.RandomWinSound = s.mediaURL(s.policy.String(KeyLuckyWinSoundKey, ""))
}

// giftChatLine announces one gift on the room's chat stream. Text is the gift
// title; To is who received it; Event "gift" lets the device word the line.
// PublishRoom (not per-user fanout) so every seat in a stadium live sees it
// the same way they see the animation — including the PK partner room.
func (s *Service) giftChatLine(r *room, ev GiftEvent) {
	if r == nil || s.hub == nil {
		return
	}
	targets := ev.Receivers
	if len(targets) == 0 {
		targets = []Person{ev.Receiver}
	}
	now := ev.AtMs
	if now == 0 {
		now = time.Now().UnixMilli()
	}
	title := strings.TrimSpace(ev.Gift.Title)
	for i := range targets {
		to := targets[i]
		if to.ID == "" {
			continue
		}
		recv := to
		line := ChatLine{
			ID: id64(s.ids()), RoomID: id64(r.id),
			User: ev.Sender, To: &recv, Text: title, Event: "gift", AtMs: now,
		}
		s.hub.PublishRoom(r.id, live.Event{Kind: KindChat, Rev: now, Data: line})
	}
}

// SubscribeRoom opens the room stream for someone inside. nil at the cap.
func (s *Service) SubscribeRoom(user, roomID int64) (*live.Sub, error) {
	r := s.get(roomID)
	if r == nil {
		return nil, errGone()
	}
	if user != r.host && !r.isInside(user) {
		return nil, httpx.E(http.StatusForbidden, "not_in_room", "Join the live first.")
	}
	sub := s.hub.SubscribeRoom(roomID)
	if sub == nil {
		return nil, httpx.E(http.StatusServiceUnavailable, "stream_unavailable",
			"Live updates are busy. The app will keep working.")
	}
	return sub, nil
}

// ─── records ─────────────────────────────────────────────────────────────────

// RoomGifts is the recent ledger of one room, newest first, for people inside
// (the host's earnings strip; a viewer's "top gifts").
func (s *Service) RoomGifts(ctx context.Context, user, roomID, beforeID int64, limit int) ([]GiftRecord, error) {
	r := s.get(roomID)
	if r != nil && user != r.host && !r.isInside(user) {
		return nil, httpx.E(http.StatusForbidden, "not_in_room", "Join the live first.")
	}
	if r == nil {
		// Ended room: only its host may read the ledger back.
		host, err := s.st.LiveRoomHost(ctx, roomID)
		if err != nil || host != user {
			return nil, httpx.E(http.StatusForbidden, "not_host", "Only the host can see this live's gifts.")
		}
	}
	rows, err := s.st.ListLiveGifts(ctx, store.LiveGiftFilter{RoomID: roomID, BeforeID: beforeID, Limit: limit})
	if err != nil {
		return nil, mapErr(err)
	}
	return s.records(ctx, rows)
}

// UserGifts is one account's statement: received or sent, newest first.
func (s *Service) UserGifts(ctx context.Context, user int64, received bool, beforeID int64, limit int) ([]GiftRecord, GiftTotals, error) {
	f := store.LiveGiftFilter{BeforeID: beforeID, Limit: limit}
	if received {
		f.ReceiverID = user
	} else {
		f.SenderID = user
	}
	rows, err := s.st.ListLiveGifts(ctx, f)
	if err != nil {
		return nil, GiftTotals{}, mapErr(err)
	}
	t, err := s.st.UserGiftTotals(ctx, user)
	if err != nil {
		return nil, GiftTotals{}, mapErr(err)
	}
	recs, err := s.records(ctx, rows)
	if err != nil {
		return nil, GiftTotals{}, err
	}
	return recs, GiftTotals{
		ReceivedCoins: t.ReceivedCoins, ReceivedDiamonds: t.ReceivedDiamonds, ReceivedCount: t.ReceivedCount,
		SentCoins: t.SentCoins, SentCount: t.SentCount,
	}, nil
}

// AdminGifts is the operator's view of the ledger with any filter.
func (s *Service) AdminGifts(ctx context.Context, f store.LiveGiftFilter) ([]GiftRecord, error) {
	rows, err := s.st.ListLiveGifts(ctx, f)
	if err != nil {
		return nil, mapErr(err)
	}
	return s.records(ctx, rows)
}

func (s *Service) records(ctx context.Context, rows []store.LiveGift) ([]GiftRecord, error) {
	if len(rows) == 0 {
		return []GiftRecord{}, nil
	}
	ids := make([]int64, 0, len(rows)*2)
	seen := make(map[int64]struct{}, len(rows)*2)
	for _, g := range rows {
		for _, id := range [2]int64{g.SenderID, g.ReceiverID} {
			if _, ok := seen[id]; !ok {
				seen[id] = struct{}{}
				ids = append(ids, id)
			}
		}
	}
	authors, err := s.st.AuthorsByIDs(ctx, ids)
	if err != nil {
		return nil, mapErr(err)
	}
	person := func(id int64) Person { return s.personFrom(ctx, id, authors[id]) }
	cat, _ := s.catalog(ctx)
	out := make([]GiftRecord, 0, len(rows))
	for _, g := range rows {
		rec := GiftRecord{
			ID: id64(g.ID), RoomID: id64(g.RoomID), Sender: person(g.SenderID), Receiver: person(g.ReceiverID),
			GiftID: id64(g.GiftID), GiftTitle: g.GiftTitle, UnitCoins: g.UnitCoins, Count: g.Count,
			TotalCoins: g.TotalCoins, ReceiverDiamonds: g.ReceiverDiamonds, PlatformDiamonds: g.PlatformDiamonds,
			Combo: g.Combo, AtMs: g.CreatedAt.UnixMilli(),
			At: g.CreatedAt.UTC().Format(time.RFC3339),
		}
		if cat != nil {
			if v, ok := cat.byID[g.GiftID]; ok {
				rec.ListingURL = v.ListingURL
			}
		}
		out = append(out, rec)
	}
	return out, nil
}

func (r *room) roleOf(user int64) string {
	if user == r.host {
		return "host"
	}
	r.pmu.Lock()
	defer r.pmu.Unlock()
	if _, ok := r.guests[user]; ok {
		return "guest"
	}
	return "viewer"
}

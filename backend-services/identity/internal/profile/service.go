// Package profile serves the profile screen.
//
// Three rules shape everything here:
//
//  1. A read is a cache read. Opening Profile, or re-opening it after an edit,
//     costs no query.
//  2. A write answers with the new state from the same statement that wrote it,
//     so the client never has to read back and never shows a spinner.
//  3. Every write publishes on [live.Hub], so a save on one device lands on the
//     user's other devices without polling.
//
// Business rules (field limits, the username change window, reserved names)
// live in this package only; handlers translate JSON and nothing else.
package profile

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"

	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Field limits, matched by the clients so the UI never offers an edit the
// server will reject.
const (
	MaxFullName = 40
	MaxBio      = 150
	MaxStatus   = 60
	MaxLocation = 60
	MaxRef      = 80
)

const (
	cacheTTL     = 90 * time.Second
	cacheEntries = 100_000
	// readTimeout bounds the shared (singleflight) read so one leaving client
	// cannot hang the callers that joined its query.
	readTimeout = 3 * time.Second
)

// usernameRe is the product rule: letters, digits, dot, underscore, 3–24.
var usernameRe = regexp.MustCompile(`^[a-z0-9._]{3,24}$`)

// reserved names can never be taken by an account; they are routes, support
// identities and brand surfaces.
var reserved = map[string]struct{}{
	"admin": {}, "administrator": {}, "support": {}, "help": {}, "root": {},
	"xani": {}, "official": {}, "staff": {}, "team": {}, "api": {}, "www": {},
	"me": {}, "you": {}, "live": {}, "shop": {}, "system": {}, "security": {},
}

// UsernameWindow is how long an account must wait between username changes.
// Override with PROFILE_USERNAME_WINDOW (Go duration) to test the lock without
// a code change.
var UsernameWindow = loadUsernameWindow()

func loadUsernameWindow() time.Duration {
	if v := strings.TrimSpace(os.Getenv("PROFILE_USERNAME_WINDOW")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d >= 0 {
			return d
		}
		slog.Warn("PROFILE_USERNAME_WINDOW invalid; using 30 days", "value", v)
	}
	return 30 * 24 * time.Hour
}

// Avatars is the picture pipeline this package drives. It is an interface so
// profile keeps owning the profile row and the live event while knowing
// nothing about ffmpeg or object storage.
type Avatars interface {
	// Put stores the picture for userID at rev and returns its storage key.
	Put(ctx context.Context, userID int64, rev int32, mime string, body io.Reader) (string, error)
	// Drop removes a picture the row no longer points at.
	Drop(ctx context.Context, key string) error
}

// Deps are the collaborators the service needs.
type Deps struct {
	Store *store.Store
	Hub   *live.Hub
	IDs   func() int64 // snowflake source for ledger entry ids
	// Avatars is nil when this process has no media tooling; avatar uploads
	// then answer 503 instead of panicking.
	Avatars Avatars
}

// Service is the profile use case layer.
type Service struct {
	store   *store.Store
	hub     *live.Hub
	ids     func() int64
	avatars Avatars
	cache   *cache
	flight  singleflight.Group
}

// New builds the service.
func New(d Deps) *Service {
	return &Service{
		store:   d.Store,
		hub:     d.Hub,
		ids:     d.IDs,
		avatars: d.Avatars,
		cache:   newCache(cacheTTL, cacheEntries),
	}
}

// ─── wire types ──────────────────────────────────────────────────────────────

// BalanceView is the wallet as the client renders it. Numbers are integers;
// formatting ("12.4K") is a UI decision, never a server one.
type BalanceView struct {
	Coins    int64 `json:"coins"`
	Diamonds int64 `json:"diamonds"`
	Beans    int64 `json:"beans"`
	Rev      int64 `json:"rev"`
}

// View is the whole profile screen in one object.
type View struct {
	ID            string `json:"id"` // int64 as string: JS loses precision past 2^53
	Username      string `json:"username"`
	FullName      string `json:"full_name"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	AvatarURL     string `json:"avatar_url"`
	Bio           string `json:"bio"`
	Status        string `json:"status"`
	Location      string `json:"location"`
	Birthday      string `json:"birthday,omitempty"`
	Gender        string `json:"gender"` // "" | male | female | prefer_not
	// Rev increases on every profile write. Clients apply an event only when its
	// rev is newer than what they already show, which makes out-of-order
	// delivery and optimistic UI safe.
	Rev int64 `json:"rev"`
	// UsernameCooldownDays is 0 when the username can be changed now.
	UsernameCooldownDays int         `json:"username_cooldown_days"`
	Balance              BalanceView `json:"balance"`
	CreatedAt            time.Time   `json:"created_at"`
	// Followers / Following are counters off the user row; they move with each
	// follow toggle and are pushed on the stream so the screen never re-reads.
	Followers int32 `json:"followers"`
	Following int32 `json:"following"`
	// ProfileViews is how many people have opened this profile. Only the owner
	// is ever told this number; it moves on the stream as visitors arrive.
	ProfileViews int64 `json:"profile_views"`
}

// Availability answers the username field while the user is still typing.
type Availability struct {
	Username string `json:"username"`
	// Available is true only when the name could be taken right now.
	Available bool `json:"available"`
	// Reason is the stable machine string the client branches on:
	// ok | invalid | reserved | taken | current | cooldown
	Reason       string `json:"reason"`
	CooldownDays int    `json:"cooldown_days"`
}

// UpdateInput is a partial profile write: a nil field was not sent and is left
// alone, so two devices editing different fields cannot clobber each other.
type UpdateInput struct {
	FullName *string
	Bio      *string
	Status   *string
	Location *string
	Gender   *string
}

// EntryInput is one wallet movement. Ref is the idempotency key: the same ref
// twice moves the balance once, which is what makes a retried purchase safe.
type EntryInput struct {
	UserID   int64
	Kind     int16
	Coins    int64
	Diamonds int64
	Beans    int64
	Ref      string
}

// ─── reads ───────────────────────────────────────────────────────────────────

// Me returns the caller's profile, from cache when warm.
//
// Concurrent misses for the same account collapse into one query (singleflight):
// a cold cache under a follow spike cannot turn into a query storm. The shared
// query runs on a detached context so the first client to walk away does not
// cancel the read the others are waiting on.
func (s *Service) Me(ctx context.Context, userID int64) (View, error) {
	if v, ok := s.cache.get(userID); ok {
		return v, nil
	}
	key := strconv.FormatInt(userID, 10)
	shared, err, _ := s.flight.Do(key, func() (any, error) {
		readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), readTimeout)
		defer cancel()
		p, err := s.store.GetProfile(readCtx, userID)
		if err != nil {
			return View{}, mapStoreErr(err)
		}
		v := viewOf(p)
		s.cache.put(userID, v)
		return v, nil
	})
	if err != nil {
		return View{}, err
	}
	return shared.(View), nil
}

// CheckUsername answers the live availability check the edit screen fires while
// typing. It is shape check → reserved list → one unique-index probe, in that
// order, so most keystrokes never reach the database.
func (s *Service) CheckUsername(ctx context.Context, userID int64, raw string) (Availability, error) {
	name := normalizeUsername(raw)
	out := Availability{Username: name}

	if !usernameRe.MatchString(name) {
		out.Reason = "invalid"
		return out, nil
	}
	if _, bad := reserved[name]; bad {
		out.Reason = "reserved"
		return out, nil
	}

	current, err := s.Me(ctx, userID)
	if err != nil {
		return Availability{}, err
	}
	if name == current.Username {
		out.Reason = "current"
		return out, nil
	}
	if days := current.UsernameCooldownDays; days > 0 {
		out.Reason = "cooldown"
		out.CooldownDays = days
		return out, nil
	}

	taken, err := s.store.UsernameTakenByOther(ctx, name, userID)
	if err != nil {
		return Availability{}, httpx.E(http.StatusInternalServerError, "internal",
			"Could not check that username. Try again.")
	}
	if taken {
		out.Reason = "taken"
		return out, nil
	}
	out.Available = true
	out.Reason = "ok"
	return out, nil
}

// ─── writes ──────────────────────────────────────────────────────────────────

// Update applies a partial profile write and returns the new state.
func (s *Service) Update(ctx context.Context, userID int64, in UpdateInput) (View, error) {
	patch, err := patchOf(in)
	if err != nil {
		return View{}, err
	}
	if patch.Empty() {
		return s.Me(ctx, userID)
	}
	p, err := s.store.UpdateProfile(ctx, userID, patch)
	if err != nil {
		return View{}, mapStoreErr(err)
	}
	return s.commit(userID, viewOf(p)), nil
}

// SetStatus writes "what's on your mind" alone.
//
// It is separate from [Service.Update] because it is typed into: it touches one
// column, and it patches the cached view instead of re-reading the row, so the
// round trip stays a single tiny UPDATE.
func (s *Service) SetStatus(ctx context.Context, userID int64, raw string) (View, error) {
	status := oneLine(raw, MaxStatus)
	rev, err := s.store.SetStatus(ctx, userID, status)
	if err != nil {
		return View{}, mapStoreErr(err)
	}
	if v, ok := s.cache.get(userID); ok {
		v.Status = status
		v.Rev = rev
		return s.commit(userID, v), nil
	}
	p, err := s.store.GetProfile(ctx, userID)
	if err != nil {
		return View{}, mapStoreErr(err)
	}
	return s.commit(userID, viewOf(p)), nil
}

// SetAvatar stores a new profile picture and returns the profile as it now
// reads, so the client renders the new face from the response it already has.
//
// Order matters: claim the folder, store the bytes, then point the row at
// them. A failure anywhere before the last step leaves the old picture intact
// — the user sees an error, never a broken avatar. The previous object is
// deleted only after the row moved, and a failure to delete is a leak, not an
// error the user should see.
func (s *Service) SetAvatar(ctx context.Context, userID int64, mime string, body io.Reader) (View, error) {
	if s.avatars == nil {
		return View{}, httpx.E(http.StatusServiceUnavailable, "avatars_unavailable",
			"Profile pictures are unavailable right now. Try again.")
	}
	rev, err := s.store.NextAvatarRev(ctx, userID)
	if err != nil {
		return View{}, mapStoreErr(err)
	}
	key, err := s.avatars.Put(ctx, userID, rev, mime, body)
	if err != nil {
		return View{}, err
	}
	p, previous, err := s.store.SetAvatar(ctx, userID, key)
	if err != nil {
		// The row still points at the old picture, so the new object is
		// unreferenced: drop it rather than leave it paid for.
		s.dropAvatar(key)
		return View{}, mapStoreErr(err)
	}
	if previous != "" && previous != key {
		s.dropAvatar(previous)
	}
	return s.commit(userID, viewOf(p)), nil
}

// dropAvatar cleans up an unreferenced picture on its own budget: the user's
// request is already answered, so it must not be cancelled with their context
// and must not be waited on.
func (s *Service) dropAvatar(key string) {
	avatars := s.avatars
	go func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(context.Background()), 20*time.Second)
		defer cancel()
		if err := avatars.Drop(ctx, key); err != nil {
			slog.Warn("avatar cleanup failed", "key", key, "err", err)
		}
	}()
}

// Rename changes the username, once per [UsernameWindow].
//
// The window is enforced inside the UPDATE, so two devices racing cannot both
// win; the pre-checks here exist to return a precise message, not to guard the
// invariant.
func (s *Service) Rename(ctx context.Context, userID int64, raw string) (View, error) {
	name := normalizeUsername(raw)
	if !usernameRe.MatchString(name) {
		return View{}, httpx.E(http.StatusUnprocessableEntity, "invalid_username",
			"Usernames are 3–24 characters: letters, numbers, dot or underscore.")
	}
	if _, bad := reserved[name]; bad {
		return View{}, httpx.E(http.StatusConflict, "reserved_username",
			"That username is not available.")
	}

	current, err := s.Me(ctx, userID)
	if err != nil {
		return View{}, err
	}
	if name == current.Username {
		return current, nil // no-op must not burn the change window
	}
	if days := current.UsernameCooldownDays; days > 0 {
		return View{}, cooldownErr(days)
	}

	if _, err := s.store.ChangeUsername(ctx, userID, name, UsernameWindow); err != nil {
		if constraint, ok := store.UniqueViolation(err); ok && strings.Contains(constraint, "username") {
			return View{}, httpx.E(http.StatusConflict, "duplicate_username",
				"That username is taken.")
		}
		if errors.Is(err, store.ErrCooldown) {
			// Lost the race, or the cached view was stale. Re-read to report the
			// real number of days.
			s.cache.drop(userID)
			fresh, readErr := s.Me(ctx, userID)
			if readErr == nil {
				return View{}, cooldownErr(fresh.UsernameCooldownDays)
			}
			return View{}, cooldownErr(0)
		}
		return View{}, mapStoreErr(err)
	}

	s.cache.drop(userID)
	p, err := s.store.GetProfile(ctx, userID)
	if err != nil {
		return View{}, mapStoreErr(err)
	}
	return s.commit(userID, viewOf(p)), nil
}

// Move applies one wallet movement and returns the new balance.
//
// Idempotent on Ref: a retried purchase, a re-delivered gift or a double tap
// moves the balance exactly once. The ledger row is the record; the balance is
// its projection.
func (s *Service) Move(ctx context.Context, in EntryInput) (BalanceView, error) {
	ref := strings.TrimSpace(in.Ref)
	if ref == "" || len(ref) > MaxRef {
		return BalanceView{}, httpx.E(http.StatusUnprocessableEntity, "missing_idempotency_key",
			"Every wallet movement needs a unique reference.")
	}
	if in.Kind < store.WalletTopup || in.Kind > store.WalletGameWin {
		return BalanceView{}, httpx.E(http.StatusUnprocessableEntity, "invalid_kind",
			"That is not a wallet movement type.")
	}
	if in.Coins == 0 && in.Diamonds == 0 && in.Beans == 0 {
		return BalanceView{}, httpx.E(http.StatusUnprocessableEntity, "empty_movement",
			"A wallet movement has to move something.")
	}

	balance, applied, err := s.store.ApplyEntry(ctx, store.WalletEntry{
		ID: s.ids(), UserID: in.UserID, Kind: in.Kind,
		Coins: in.Coins, Diamonds: in.Diamonds, Beans: in.Beans, Ref: ref,
	})
	if err != nil {
		if store.CheckViolation(err) {
			return BalanceView{}, httpx.E(http.StatusConflict, "insufficient_funds",
				"That balance is not high enough.")
		}
		return BalanceView{}, mapStoreErr(err)
	}

	out := BalanceView{
		Coins: balance.Coins, Diamonds: balance.Diamonds,
		Beans: balance.Beans, Rev: balance.Rev,
	}
	if !applied {
		return out, nil // replay: nothing moved, so nothing to broadcast
	}

	// Patch the cached profile so the next read carries the new balance, and push
	// it to every open stream — the balance on screen updates without a refresh.
	if v, ok := s.cache.get(in.UserID); ok {
		v.Balance = out
		s.cache.put(in.UserID, v)
	}
	s.hub.Publish(in.UserID, live.Event{Kind: live.KindWallet, Rev: out.Rev, Data: out})
	return out, nil
}

// BalanceMoved is the hook for money that moved outside this service (a live
// gift's transaction): patch the cached view and push the wallet frame, so the
// number on every open screen is the ledger's number, now.
func (s *Service) BalanceMoved(userID int64, b store.Balance) {
	out := BalanceView{Coins: b.Coins, Diamonds: b.Diamonds, Beans: b.Beans, Rev: b.Rev}
	if v, ok := s.cache.get(userID); ok {
		v.Balance = out
		s.cache.put(userID, v)
	}
	s.hub.Publish(userID, live.Event{Kind: live.KindWallet, Rev: out.Rev, Data: out})
}

// Subscribe opens a realtime stream for one account, or nil at the connection
// cap.
func (s *Service) Subscribe(userID int64) *live.Sub { return s.hub.Subscribe(userID) }

// commit caches the new view and broadcasts it. Publishing after the cache put
// means a device that reacts by reading cannot read something older than the
// event it just received.
func (s *Service) commit(userID int64, v View) View {
	s.cache.put(userID, v)
	s.hub.Publish(userID, live.Event{Kind: live.KindProfile, Rev: v.Rev, Data: v})
	return v
}

// ─── mapping and validation ──────────────────────────────────────────────────

func viewOf(p store.Profile) View {
	return View{
		ID:            strconv.FormatInt(p.UserID, 10),
		Username:      p.Username,
		FullName:      p.FullName,
		Email:         p.Email,
		EmailVerified: p.EmailVerified,
		AvatarURL:     p.AvatarURL,
		Bio:           p.Bio,
		Status:        p.Status,
		Location:      p.Location,
		Birthday:      p.Birthday,
		Gender:        genderName(p.Gender),
		Rev:           p.Rev,

		UsernameCooldownDays: cooldownDays(p.UsernameChangedAt),
		Balance: BalanceView{
			Coins: p.Coins, Diamonds: p.Diamonds, Beans: p.Beans, Rev: p.WalletRev,
		},
		CreatedAt:    p.CreatedAt,
		Followers:    p.FollowerCount,
		Following:    p.FollowingCount,
		ProfileViews: p.ProfileViews,
	}
}

func cooldownDays(changedAt time.Time) int {
	if changedAt.IsZero() || UsernameWindow <= 0 {
		return 0
	}
	left := time.Until(changedAt.Add(UsernameWindow))
	if left <= 0 {
		return 0
	}
	days := int(left / (24 * time.Hour))
	if left%(24*time.Hour) > 0 {
		days++ // a partial day still blocks the change
	}
	return days
}

func patchOf(in UpdateInput) (store.ProfilePatch, error) {
	var patch store.ProfilePatch
	if in.FullName != nil {
		name := oneLine(*in.FullName, MaxFullName)
		if name == "" {
			return patch, httpx.E(http.StatusUnprocessableEntity, "invalid_name",
				"Your name cannot be empty.")
		}
		patch.FullName = &name
	}
	if in.Bio != nil {
		bio := multiLine(*in.Bio, MaxBio)
		patch.Bio = &bio
	}
	if in.Status != nil {
		status := oneLine(*in.Status, MaxStatus)
		patch.Status = &status
	}
	if in.Location != nil {
		location := oneLine(*in.Location, MaxLocation)
		patch.Location = &location
	}
	if in.Gender != nil {
		code, ok := genderCode(*in.Gender)
		if !ok {
			return patch, httpx.E(http.StatusUnprocessableEntity, "invalid_gender",
				"That is not a gender option.")
		}
		patch.Gender = &code
	}
	return patch, nil
}

func normalizeUsername(raw string) string {
	return strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "@")))
}

func genderName(code int16) string {
	switch code {
	case store.GenderMale:
		return "male"
	case store.GenderFemale:
		return "female"
	case store.GenderPreferNot:
		return "prefer_not"
	default:
		return ""
	}
}

func genderCode(name string) (int16, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "male":
		return store.GenderMale, true
	case "female":
		return store.GenderFemale, true
	case "prefer_not", "prefer_not_to_say", "unspecified":
		return store.GenderPreferNot, true
	case "":
		return store.GenderUnset, true
	default:
		return 0, false
	}
}

// oneLine trims, flattens whitespace and cuts to a rune budget. Display fields
// are stored clean so no reader has to sanitize them again.
func oneLine(raw string, max int) string {
	var b strings.Builder
	space := false
	for _, r := range raw {
		switch {
		case r == '\n' || r == '\r' || r == '\t' || r == ' ':
			space = true
		case r < 0x20 || r == 0x7f:
			// control characters are dropped outright
		default:
			if space && b.Len() > 0 {
				b.WriteRune(' ')
			}
			space = false
			b.WriteRune(r)
		}
	}
	return cut(strings.TrimSpace(b.String()), max)
}

// multiLine keeps paragraph breaks (a bio has them) but nothing else exotic.
func multiLine(raw string, max int) string {
	cleaned := strings.ReplaceAll(raw, "\r\n", "\n")
	var b strings.Builder
	for _, r := range cleaned {
		if r == '\n' || r >= 0x20 && r != 0x7f {
			b.WriteRune(r)
		}
	}
	return cut(strings.Trim(b.String(), " \n"), max)
}

func cut(v string, max int) string {
	runes := []rune(v)
	if len(runes) <= max {
		return v
	}
	return strings.TrimSpace(string(runes[:max]))
}

func cooldownErr(days int) *httpx.Error {
	msg := "You can change your username again soon."
	if days > 0 {
		unit := "days"
		if days == 1 {
			unit = "day"
		}
		msg = "You can change your username again in " + strconv.Itoa(days) + " " + unit + "."
	}
	return httpx.E(http.StatusTooManyRequests, "username_cooldown", msg).
		WithFields(map[string]any{"cooldown_days": days})
}

func mapStoreErr(err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return httpx.E(http.StatusNotFound, "not_found", "That account no longer exists.")
	case errors.Is(err, store.ErrCooldown):
		return cooldownErr(0)
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return httpx.E(http.StatusGatewayTimeout, "timeout", "That took too long. Try again.")
	default:
		slog.Error("profile store", "err", err)
		return httpx.E(http.StatusInternalServerError, "internal",
			"Something went wrong. Please try again.")
	}
}

// Package api exposes the identity HTTP surface (versioned /v1).
//
// Handlers only translate JSON ⇄ auth.Service; no business rule lives here.
// Every response goes through httpx, so the wire shape is identical on all
// routes: { statusCode, error, message, data }.
package api

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"xani.dev/identity/internal/auth"
	"xani.dev/identity/internal/authz"
	"xani.dev/identity/internal/broadcast"
	"xani.dev/identity/internal/call"
	"xani.dev/identity/internal/chat"
	"xani.dev/identity/internal/commission"
	"xani.dev/identity/internal/contacts"
	"xani.dev/identity/internal/creator"
	"xani.dev/identity/internal/face"
	"xani.dev/identity/internal/gamerank"
	"xani.dev/identity/internal/games"
	"xani.dev/identity/internal/gifting"
	gstore "xani.dev/identity/internal/gifting/store"
	"xani.dev/identity/internal/legacyroles"
	"xani.dev/identity/internal/levels"
	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/media"
	"xani.dev/identity/internal/paidcontact"
	"xani.dev/identity/internal/pkrank"
	"xani.dev/identity/internal/profile"
	"xani.dev/identity/internal/push"
	"xani.dev/identity/internal/rewards"
	"xani.dev/identity/internal/roles"
	"xani.dev/identity/internal/salary"
	"xani.dev/identity/internal/settings"
	"xani.dev/identity/internal/store"
	"xani.dev/identity/internal/stories"
	"xani.dev/pkg/httpx"
)

const maxBody = 64 << 10 // 64 KiB — auth payloads are tiny

type handlers struct {
	svc      *auth.Service
	settings *settings.Cache
	profile  *profile.Service
	media    *media.Service
	chat     *chat.Service
	games    *games.Service
	calls    *call.Service
	live     *broadcast.Service
	stories  *stories.Service  // nil: story routes answer 503
	covers   *media.LiveCovers // nil: cover upload answers 503
	bgs      *media.LiveBgs    // nil: audio-room bg upload answers 503
	gifts    *media.GiftAssets // nil: gift uploads answer 503
	levels   *levels.Resolver  // nil: level routes answer 503
	roles    *roles.Service
	faces    *face.Service
	rewards  *rewards.Service     // nil: reward routes answer 503
	gifting  *gifting.Service     // nil: gifting routes answer 503
	creator  *creator.Service     // nil: creator-rewards routes answer 503
	comm     *commission.Service  // nil: commission routes answer 503
	salary   *salary.Service      // nil: salary routes answer 503
	grank    *gamerank.Service    // nil: game-ranking routes answer 503
	pkrank   *pkrank.Service      // nil: pk-ranking routes answer 503
	paid     *paidcontact.Service // nil: paid chat & calls routes answer 503
	gstore   *gstore.Store
	store    *store.Store
	hub      *live.Hub
	// push wakes a backgrounded/killed device for an account or device ban —
	// the hub alone only reaches a socket connected at the moment of the ban.
	// nil: kickSession falls back to the live hub only.
	push     *push.Dispatcher
	contacts *contacts.Service    // nil: find-friends routes answer 503
	legacy   *legacyroles.Service // nil: legacy import routes answer 503
	ids      func() int64
	// mediaBase is the public prefix clients put in front of relative media
	// keys; reported in /v1/config, never stored in a row.
	mediaBase string
	// webBase is the public site shared links point at, from APP_WEB_URL. The
	// dashboard can override it (app.web_url) without a redeploy.
	webBase string
	// reconnectGrace is the one "Reconnecting…" budget every call and live
	// viewer shares, so no side gives up before the other.
	reconnectGrace time.Duration
	// metricsToken guards GET /metrics (empty: the route answers 404).
	metricsToken string
}

// Deps is everything the router needs.
type Deps struct {
	Auth        *auth.Service
	Settings    *settings.Cache
	Profiles    *profile.Service
	Media       *media.Service
	Chat        *chat.Service
	Games       *games.Service
	Calls       *call.Service
	Live        *broadcast.Service
	Stories     *stories.Service
	LiveCovers  *media.LiveCovers
	LiveBgs     *media.LiveBgs
	GiftAssets  *media.GiftAssets
	Levels      *levels.Resolver
	Roles       *roles.Service
	Faces       *face.Service
	Rewards     *rewards.Service
	Gifting     *gifting.Service
	Creator     *creator.Service
	Commission  *commission.Service
	Salary      *salary.Service
	GameRank    *gamerank.Service
	PkRank      *pkrank.Service
	PaidContact *paidcontact.Service
	Store       *store.Store
	Hub         *live.Hub
	// Push is optional: nil leaves kickSession on the live hub only.
	Push           *push.Dispatcher
	Contacts       *contacts.Service
	Legacy         *legacyroles.Service
	IDs            func() int64
	MediaBase      string
	WebBase        string
	ReconnectGrace time.Duration
	// MetricsToken is the bearer a scraper presents on GET /metrics.
	MetricsToken string
}

// New builds the router with rate limits on the abuse-prone routes.
func New(d Deps) http.Handler {
	mux := http.NewServeMux()
	h := &handlers{
		svc: d.Auth, settings: d.Settings, profile: d.Profiles, media: d.Media,
		chat: d.Chat, games: d.Games, calls: d.Calls, live: d.Live, stories: d.Stories, covers: d.LiveCovers, bgs: d.LiveBgs,
		gifts: d.GiftAssets, levels: d.Levels, roles: d.Roles, faces: d.Faces, rewards: d.Rewards, store: d.Store, hub: d.Hub,
		push:     d.Push,
		contacts: d.Contacts, legacy: d.Legacy, ids: d.IDs, gifting: d.Gifting, creator: d.Creator, comm: d.Commission, salary: d.Salary, paid: d.PaidContact,
		grank:     d.GameRank,
		pkrank:    d.PkRank,
		mediaBase: d.MediaBase, webBase: strings.TrimRight(d.WebBase, "/"),
		reconnectGrace: d.ReconnectGrace, metricsToken: strings.TrimSpace(d.MetricsToken),
	}
	if d.Gifting != nil {
		h.gstore = d.Gifting.Store()
	}

	// Limits are per IP+route. Codes and password attempts are the cheapest
	// thing to brute force, so they get the tightest budget.
	signupLimit := httpx.NewRateLimiter(60, 20, 100_000)
	loginLimit := httpx.NewRateLimiter(30, 10, 100_000)
	codeLimit := httpx.NewRateLimiter(10, 5, 100_000)
	readLimit := httpx.NewRateLimiter(120, 30, 100_000)
	// The username field checks while the user types, and the status editor saves
	// while they type: these are normal traffic, not abuse, so they get their own
	// generous budget instead of eating the read budget.
	typeLimit := httpx.NewRateLimiter(600, 60, 100_000)
	// Streams rotate every ten minutes and several devices can share one NAT, so
	// this budget covers reconnects for a household, not one phone.
	streamLimit := httpx.NewRateLimiter(120, 20, 100_000)

	// Parts are many per upload and the client sends several at once; the
	// budget is per IP, so it covers a phone pushing a 10-minute video.
	partLimit := httpx.NewRateLimiter(1200, 120, 100_000)

	post := func(path string, limiter *httpx.RateLimiter, fn http.HandlerFunc) {
		mux.Handle("POST "+path, httpx.LimitMiddleware(limiter, fn))
	}
	get := func(path string, limiter *httpx.RateLimiter, fn http.HandlerFunc) {
		mux.Handle("GET "+path, httpx.LimitMiddleware(limiter, fn))
	}
	put := func(path string, limiter *httpx.RateLimiter, fn http.HandlerFunc) {
		mux.Handle("PUT "+path, httpx.LimitMiddleware(limiter, fn))
	}
	patch := func(path string, limiter *httpx.RateLimiter, fn http.HandlerFunc) {
		mux.Handle("PATCH "+path, httpx.LimitMiddleware(limiter, fn))
	}
	del := func(path string, limiter *httpx.RateLimiter, fn http.HandlerFunc) {
		mux.Handle("DELETE "+path, httpx.LimitMiddleware(limiter, fn))
	}

	// ─── public: bootstrap and reference data ──────────────────────────────
	get("/v1/config", readLimit, h.config)
	// App version gate: the build reports itself (X-App-Version) and learns
	// whether it is blocked. Public so it works before sign-in and on an
	// expired session; the device shows the block card over everything.
	get("/v1/app/version", readLimit, h.appVersionCheck)
	// Crash reports: the app posts the reason for its last death on the next
	// launch. Public for the same reason as the gate above — the crash we
	// most need is the one during startup, before a session exists. Bounded
	// by a server-computed fingerprint (one row per distinct bug, however
	// many devices report it) and the login budget.
	post("/v1/app/crash", loginLimit, h.appCrashReport)
	get("/v1/banners", readLimit, h.publicBanners)
	get("/v1/countries", readLimit, h.countries)
	get("/v1/countries/resolve", readLimit, h.resolveCountry)
	// Shared role application link: enough to paint the form without signing in.
	get("/v1/public/join/{code}/{role}", codeLimit, h.publicJoin)
	post("/v1/public/join/{code}/{role}", signupLimit, h.publicApply)
	get("/v1/public/profile/{username}", readLimit, h.publicProfile)
	get("/v1/public/live/{id}", readLimit, h.publicLive)
	// Android App Links verification — must also be reachable on the public
	// website host (nginx proxies /.well-known/assetlinks.json here).
	get("/.well-known/assetlinks.json", readLimit, h.assetLinks)
	get("/v1/public/assetlinks.json", readLimit, h.assetLinks)

	// Help centre articles + support tickets (report a problem).
	get("/v1/help/articles", readLimit, h.authed(h.helpArticlesList))
	get("/v1/help/articles/{id}", readLimit, h.authed(h.helpArticleGet))
	post("/v1/help/articles/{id}/vote", loginLimit, h.authed(h.helpArticleVote))
	put("/v1/support/tickets/media", partLimit, h.authed(h.supportTicketMedia))
	post("/v1/support/tickets", loginLimit, h.authed(h.supportTicketCreate))
	get("/v1/support/tickets", readLimit, h.authed(h.supportTicketsMine))
	get("/v1/support/tickets/{id}", readLimit, h.authed(h.supportTicketGet))
	post("/v1/support/tickets/{id}/replies", loginLimit, h.authed(h.supportTicketReply))

	// Terms & Policies articles.
	get("/v1/legal/articles", readLimit, h.authed(h.legalArticlesList))
	get("/v1/legal/articles/{id}", readLimit, h.authed(h.legalArticleGet))
	post("/v1/legal/articles/{id}/vote", loginLimit, h.authed(h.legalArticleVote))

	// ─── public: authentication ────────────────────────────────────────────
	post("/v1/auth/signup", signupLimit, h.signupEmail)
	post("/v1/auth/google", signupLimit, h.google)
	post("/v1/auth/login", loginLimit, h.login)
	post("/v1/auth/refresh", loginLimit, h.refresh)
	post("/v1/auth/logout", loginLimit, h.logout)

	// ─── public: account recovery ──────────────────────────────────────────
	post("/v1/auth/find-account", codeLimit, h.findAccount)
	post("/v1/auth/password/forgot", codeLimit, h.forgotPassword)
	post("/v1/auth/password/reset", codeLimit, h.resetPassword)

	// ─── authenticated: self service ───────────────────────────────────────
	get("/v1/auth/me", readLimit, h.authed(h.me))
	post("/v1/devices/push-token", loginLimit, h.authed(h.pushToken))
	del("/v1/devices/push-token", loginLimit, h.authed(h.pushTokenDelete))
	get("/v1/notifications/prefs", readLimit, h.authed(h.notificationPrefs))
	post("/v1/notifications/prefs", loginLimit, h.authed(h.notificationPrefsSet))
	post("/v1/auth/password/activate", loginLimit, h.authed(h.activatePassword))
	post("/v1/auth/password/change", loginLimit, h.authed(h.changePassword))
	post("/v1/auth/profile/complete", loginLimit, h.authed(h.completeSocialProfile))
	post("/v1/auth/account/deletion", loginLimit, h.authed(h.requestAccountDeletion))
	post("/v1/auth/email/verify", codeLimit, h.authed(h.verifyEmail))
	post("/v1/auth/email/resend", codeLimit, h.authed(h.resendEmailCode))

	// ─── authenticated: profile and wallet ─────────────────────────────────
	// One read for the whole screen, partial writes that answer with the new
	// state, and a stream so an edit on one device shows up on the others.
	get("/v1/profile/me", readLimit, h.authed(h.profileMe))
	get("/v1/profile/username/check", typeLimit, h.authed(h.profileUsernameCheck))
	get("/v1/profile/stream", streamLimit, h.authed(h.profileStream))
	// Who opened this profile, newest first. One row per person for the month,
	// so the list is people, not taps.
	get("/v1/profile/visits", readLimit, h.authed(h.profileVisits))
	post("/v1/profile/update", loginLimit, h.authed(h.requirePerm("account.edit_profile", h.profileUpdate)))
	post("/v1/profile/status", typeLimit, h.authed(h.requirePerm("account.edit_profile", h.profileStatus)))
	post("/v1/profile/username", codeLimit, h.authed(h.requirePerm("account.edit_profile", h.profileUsername)))
	// The picture arrives as raw image bytes on its own route, so no JSON
	// envelope (and no base64 inflation) sits between the phone and storage.
	put("/v1/profile/avatar", loginLimit, h.authed(h.requirePerm("account.edit_profile", h.profileAvatar)))
	post("/v1/wallet/movements", loginLimit, h.authed(h.requirePerm("finance.adjust_wallet", h.walletMove)))

	// ─── authenticated: media upload + posts ───────────────────────────────
	// Resumable: open a session, PUT parts (any order, in parallel, retried
	// per part), complete with the caption. The app can be killed between any
	// two of these calls and pick up where it left off.
	post("/v1/media/uploads", loginLimit, h.authed(h.mediaOpen))
	get("/v1/media/uploads/{id}", readLimit, h.authed(h.mediaStatus))
	put("/v1/media/uploads/{id}/parts/{n}", partLimit, h.authed(h.mediaPart))
	post("/v1/media/uploads/{id}/complete", loginLimit, h.authed(h.mediaComplete))
	post("/v1/media/uploads/{id}/abort", loginLimit, h.authed(h.mediaAbort))
	post("/v1/posts/text", loginLimit, h.authed(h.postText))
	get("/v1/posts/mine", readLimit, h.authed(h.postsMine))
	// The owner's own tabs, newest reaction first.
	get("/v1/posts/liked", readLimit, h.authed(h.postsLiked))
	get("/v1/posts/saved", readLimit, h.authed(h.postsSaved))
	get("/v1/posts/{id}", readLimit, h.authed(h.postGet))
	get("/v1/users/{id}/posts", readLimit, h.authed(h.postsByUser))
	// An author editing or retiring their own post. Both are scoped to the
	// caller in the query, so someone else's id matches nothing.
	// The edit is a POST to its own path rather than a PATCH on the resource:
	// Android's HttpURLConnection refuses PATCH outright.
	post("/v1/posts/{id}/edit", loginLimit, h.authed(h.postUpdate))
	del("/v1/posts/{id}", loginLimit, h.authed(h.postDelete))

	// ─── authenticated: feed + engagement ──────────────────────────────────
	// The feed head is one shared cached read; deeper pages are keyset reads.
	// Like/save are idempotent set-operations that answer with the true count.
	get("/v1/feed", readLimit, h.authed(h.feed))
	post("/v1/posts/{id}/like", typeLimit, h.authed(h.postLike))
	post("/v1/posts/{id}/save", typeLimit, h.authed(h.postSave))
	// One counted watch per viewer per post is enforced in the database, so the
	// budget here only has to stop a client looping the call, not keep the
	// number honest.
	post("/v1/posts/{id}/view", typeLimit, h.authed(h.postView))
	// One counted share per person per post, same honesty rule as views.
	post("/v1/posts/{id}/share", typeLimit, h.authed(h.postShare))
	// Gifting a post moves money, so it runs at the login budget and is
	// idempotent on the client key.
	post("/v1/posts/{id}/gift", loginLimit, h.authed(h.postGift))
	get("/v1/posts/{id}/comments", readLimit, h.authed(h.postComments))
	post("/v1/posts/{id}/comments", loginLimit, h.authed(h.postComment))
	post("/v1/posts/{id}/comments/{cid}/like", typeLimit, h.authed(h.postCommentLike))
	// A comment picture rides up first, small and synchronous; the comment
	// then references the key it got back. PUT: the app's raw-bytes uploader
	// (idempotent — re-sending just stores another copy under a new key).
	put("/v1/comments/image", loginLimit, h.authed(h.commentImage))
	get("/v1/posts/{id}/stream", streamLimit, h.authed(h.postStream))

	// ─── authenticated: people + follow graph ──────────────────────────────
	// Search answers per keystroke (index probes only). Follow is an idempotent
	// set-operation that answers with both accounts' counters.
	get("/v1/users/search", typeLimit, h.authed(h.userSearch))
	get("/v1/users/{id}", readLimit, h.authed(h.userGet))
	post("/v1/users/{id}/follow", typeLimit, h.authed(h.userFollow))
	get("/v1/users/{id}/followers", readLimit, h.authed(h.userFollowers))
	get("/v1/users/{id}/following", readLimit, h.authed(h.userFollowing))
	post("/v1/users/{id}/block", loginLimit, h.authed(h.userBlock))
	get("/v1/me/blocked", readLimit, h.authed(h.myBlocked))
	get("/v1/me/live-blocked", readLimit, h.authed(h.myLiveBlocked))
	post("/v1/me/live-blocked/{id}/unblock", loginLimit, h.authed(h.myLiveUnblock))
	post("/v1/users/{id}/report", loginLimit, h.authed(h.userReport))

	// ─── authenticated: chat ───────────────────────────────────────────────
	// Writes are HTTP and answer with the canonical row; delivery to the other
	// side rides the per-user stream (/v1/profile/stream) as chat_* events.
	// Sends, acks and typing run at the typing budget: they are the normal
	// cadence of a conversation, not abuse. Each message is idempotent on the
	// client's own id, so a retried send never doubles a bubble.
	// chat.use gates the whole module: the Roles screen decides which roles
	// have chat at all, and a direct deny takes it from one account.
	// Find friends: opt-in contact matching. No special role — consent is the
	// gate. Uploads are many small batches, so they use the typing budget.
	get("/v1/contacts/sync", readLimit, h.authed(h.contactsSyncGet))
	post("/v1/contacts/sync", loginLimit, h.authed(h.contactsSyncSet))
	post("/v1/contacts/gallery", loginLimit, h.authed(h.contactsGallery))
	post("/v1/contacts/upload", typeLimit, h.authed(h.contactsUpload))
	get("/v1/contacts/matches", readLimit, h.authed(h.contactsMatches))

	post("/v1/chats/direct", loginLimit, h.authed(h.requirePerm(permChatUse, h.chatOpen)))
	get("/v1/chats", readLimit, h.authed(h.requirePerm(permChatUse, h.chatInbox)))
	get("/v1/chats/{id}", readLimit, h.authed(h.requirePerm(permChatUse, h.chatGet)))
	get("/v1/chats/{id}/messages", readLimit, h.authed(h.requirePerm(permChatUse, h.chatMessages)))
	post("/v1/chats/{id}/messages", typeLimit, h.authed(h.requirePerm(permChatUse, h.chatSend)))
	put("/v1/chats/{id}/media", partLimit, h.authed(h.requirePerm(permChatUse, h.chatSendMedia)))
	post("/v1/chats/{id}/ack", typeLimit, h.authed(h.requirePerm(permChatUse, h.chatAck)))
	post("/v1/chats/{id}/typing", typeLimit, h.authed(h.requirePerm(permChatUse, h.chatTyping)))
	post("/v1/chats/{id}/settings", loginLimit, h.authed(h.requirePerm(permChatUse, h.chatSettings)))
	post("/v1/chats/{id}/clear", loginLimit, h.authed(h.requirePerm(permChatUse, h.chatClear)))
	del("/v1/chats/{id}", loginLimit, h.authed(h.requirePerm(permChatUse, h.chatDelete)))
	post("/v1/messages/{id}/react", typeLimit, h.authed(h.requirePerm(permChatUse, h.messageReact)))
	post("/v1/messages/{id}/edit", loginLimit, h.authed(h.requirePerm(permChatUse, h.messageEdit)))
	del("/v1/messages/{id}", loginLimit, h.authed(h.requirePerm(permChatUse, h.messageUnsend)))

	// ─── authenticated: calls ──────────────────────────────────────────────
	// Signalling only; media is peer-to-peer or on the SFU. Ring/accept/end
	// arrive on the other side as call_* frames on /v1/profile/stream. SDP and
	// ICE relay at the typing budget: a connecting call trickles dozens of
	// candidates in its first second, and that is a person, not abuse.
	post("/v1/calls", loginLimit, h.authed(h.callStart))
	get("/v1/calls/ice", readLimit, h.authed(h.callIce))
	get("/v1/calls/incoming", readLimit, h.authed(h.callIncoming))
	get("/v1/calls/{id}", readLimit, h.authed(h.callGet))
	post("/v1/calls/{id}/ring", typeLimit, h.authed(h.callRing))
	post("/v1/calls/{id}/accept", loginLimit, h.authed(h.callAccept))
	post("/v1/calls/{id}/reject", loginLimit, h.authed(h.callReject))
	post("/v1/calls/{id}/end", typeLimit, h.authed(h.callEnd))
	post("/v1/calls/{id}/signal", typeLimit, h.authed(h.callSignal))
	post("/v1/calls/{id}/add", loginLimit, h.authed(h.callAdd))

	// ─── authenticated: live rooms ─────────────────────────────────────────
	// Host publishes to the SFU; viewers get an SFU seat while they last and
	// the CDN manifest after. Joins are the thundering-herd route when a big
	// host goes live, so they run at the typing budget.
	// live.go_live is the Create → Go Live switch; live.view is the Live tab.
	// Room reads accept either, so a role given only Go Live can still run
	// (and watch) its own broadcast.
	put("/v1/live/cover", loginLimit, h.authed(h.requirePerm(permGoLive, h.liveCover)))
	put("/v1/live/bg", loginLimit, h.authed(h.requirePerm(permGoLive, h.liveBg)))
	post("/v1/live/rooms", loginLimit, h.authed(h.requirePerm(permGoLive, h.liveStart)))
	get("/v1/live/rooms", readLimit, h.authed(h.requirePerm(permLiveView, h.liveOpen)))
	get("/v1/live/rooms/{id}", readLimit, h.authed(h.requireAnyPerm(liveReach, h.liveGet)))
	post("/v1/live/rooms/{id}/join", typeLimit, h.authed(h.requireAnyPerm(liveReach, h.liveJoin)))
	post("/v1/live/rooms/{id}/leave", typeLimit, h.authed(h.liveLeave))
	post("/v1/live/rooms/{id}/keep-open", typeLimit, h.authed(h.liveKeepOpen))
	post("/v1/live/rooms/{id}/end", loginLimit, h.authed(h.liveEnd))
	post("/v1/live/rooms/{id}/style", typeLimit, h.authed(h.liveStyle))
	// Keepalive every 15–20 s per device in a room; budget covers a household.
	post("/v1/live/rooms/{id}/heartbeat", typeLimit, h.authed(h.liveHeartbeat))
	post("/v1/live/rooms/{id}/guest", loginLimit, h.authed(h.liveGuest))
	// The stage: co-hosts in a video room, seats in an audio room. Taps are
	// rare per device (a sit, a mute, a yes); the snapshot rides the room stream.
	get("/v1/live/rooms/{id}/stage", readLimit, h.authed(h.liveStage))
	post("/v1/live/rooms/{id}/stage/settings", typeLimit, h.authed(h.liveStageSettings))
	post("/v1/live/rooms/{id}/stage/lock", typeLimit, h.authed(h.liveStageLock))
	post("/v1/live/rooms/{id}/stage/request", typeLimit, h.authed(h.liveStageRequest))
	get("/v1/live/rooms/{id}/stage/requests", readLimit, h.authed(h.liveStageRequests))
	post("/v1/live/rooms/{id}/stage/decide", typeLimit, h.authed(h.liveStageDecide))
	post("/v1/live/rooms/{id}/stage/take", typeLimit, h.authed(h.liveStageTake))
	post("/v1/live/rooms/{id}/stage/leave", typeLimit, h.authed(h.liveStageLeave))
	post("/v1/live/rooms/{id}/stage/mute", typeLimit, h.authed(h.liveStageMute))
	post("/v1/live/rooms/{id}/stage/cam", typeLimit, h.authed(h.liveStageCam))
	// PK battles: two live video rooms, scores from gifts; one round then close.
	get("/v1/live/rooms/{id}/pk/hosts", readLimit, h.authed(h.livePkSearch))
	post("/v1/live/rooms/{id}/pk/invite", typeLimit, h.authed(h.livePkInvite))
	post("/v1/live/rooms/{id}/pk/cancel", typeLimit, h.authed(h.livePkCancel))
	post("/v1/live/pk/accept", typeLimit, h.authed(h.livePkAccept))
	post("/v1/live/pk/decline", typeLimit, h.authed(h.livePkDecline))
	post("/v1/live/rooms/{id}/pk/seat", typeLimit, h.authed(h.livePkSeat))
	post("/v1/live/rooms/{id}/pk/end", typeLimit, h.authed(h.livePkEnd))
	post("/v1/live/rooms/{id}/pk/rematch", typeLimit, h.authed(h.livePkRematch))
	// Random PK: server-paired, fixed 5 min. Only Random PK counts for the
	// ranking (see /v1/me/pk/rank and internal/pkrank).
	post("/v1/live/rooms/{id}/pk/random", typeLimit, h.authed(h.livePkRandom))
	post("/v1/live/rooms/{id}/pk/random/cancel", typeLimit, h.authed(h.livePkRandomCancel))
	post("/v1/live/rooms/{id}/chat", typeLimit, h.authed(h.liveChat))
	post("/v1/live/rooms/{id}/chat/react", typeLimit, h.authed(h.liveChatReact))
	post("/v1/live/rooms/{id}/like", typeLimit, h.authed(h.liveLike))
	get("/v1/live/rooms/{id}/people", readLimit, h.authed(h.livePeople))
	// Moderation: the host's moderators, and mute / block / kick by them.
	get("/v1/live/rooms/{id}/mods", readLimit, h.authed(h.liveMods))
	post("/v1/live/rooms/{id}/mods", typeLimit, h.authed(h.liveSetMod))
	post("/v1/live/rooms/{id}/moderate", typeLimit, h.authed(h.liveModerate))
	get("/v1/live/rooms/{id}/banned", readLimit, h.authed(h.liveBanned))
	// Stories: 24-hour status. Media is one raw PUT the device already
	// encoded; the rail is one read; a view is one primary-key insert.
	get("/v1/stories", readLimit, h.authed(h.storyRail))
	post("/v1/stories", loginLimit, h.authed(h.storyPost))
	put("/v1/stories/media", loginLimit, h.authed(h.storyMedia))
	del("/v1/stories/{id}", typeLimit, h.authed(h.storyDelete))
	post("/v1/stories/{id}/view", typeLimit, h.authed(h.storyView))
	get("/v1/stories/{id}/viewers", readLimit, h.authed(h.storyViewers))
	// The activity lane: things that happened to me ("x viewed your story").
	get("/v1/activity", readLimit, h.authed(h.activityList))
	get("/v1/notices", readLimit, h.authed(h.noticesList))
	get("/v1/notices/unread", readLimit, h.authed(h.noticesUnread))
	post("/v1/notices/seen", readLimit, h.authed(h.noticesSeen))
	// Gifts: the sheet's catalog, the send (idempotent on client_id, one
	// transaction for record + debit + credit), the room stream every device
	// inside holds for gift frames, and the ledger read-backs.
	get("/v1/gifts/catalog", readLimit, h.authed(h.giftCatalog))
	// Chat stickers: the tray the composer opens; a pick posts to /chat.
	get("/v1/stickers/catalog", readLimit, h.authed(h.stickerCatalog))
	post("/v1/live/rooms/{id}/gifts", typeLimit, h.authed(h.liveSendGift))
	get("/v1/live/rooms/{id}/gifts", readLimit, h.authed(h.liveGifts))
	get("/v1/live/rooms/{id}/stream", streamLimit, h.authed(h.requireAnyPerm(liveReach, h.liveStream)))
	get("/v1/me/gifts", readLimit, h.authed(h.myGifts))
	// Gifting engine: the category tree with every gift's lock state for this
	// sender → receiver, statements (this live / today / week / month / dates;
	// top senders or latest), summaries, the money trail of one gift, and the
	// vocabulary (every code with its English text).
	get("/v1/gifting/catalog", readLimit, h.authed(h.giftingCatalog))
	get("/v1/gifting/vocab", readLimit, h.authed(h.giftingVocab))
	get("/v1/gifting/gifts/{id}", readLimit, h.authed(h.giftingDetail))
	get("/v1/users/{id}/gifting/received", readLimit, h.authed(h.userGiftingReceived))
	get("/v1/users/{id}/gifting/sent", readLimit, h.authed(h.userGiftingSent))
	get("/v1/users/{id}/gifting/summary", readLimit, h.authed(h.userGiftingSummary))
	get("/v1/users/{id}/gifting/series", readLimit, h.authed(h.userGiftingSeries))
	get("/v1/users/{id}/gifting/peers/{peer}", readLimit, h.authed(h.userGiftingPeer))
	get("/v1/me/gifting/received", readLimit, h.authed(h.myGiftingReceived))
	get("/v1/me/gifting/sent", readLimit, h.authed(h.myGiftingSent))
	get("/v1/me/gifting/summary", readLimit, h.authed(h.myGiftingSummary))
	get("/v1/me/gifting/shares", readLimit, h.authed(h.myGiftingShares))
	// Gifting levels: both ladders for the progress screen, and the caller's
	// own record (lifetime totals, current rungs, day rows for a date range).
	get("/v1/levels/catalog", readLimit, h.authed(h.levelsCatalog))
	get("/v1/me/gifts/stats", readLimit, h.authed(h.myGiftStats))
	// Wallet statement: category totals + day rows for a date range, then
	// drill-downs (gifts by counterpart → each gift, store purchases, ledger).
	get("/v1/me/transactions", readLimit, h.authed(h.myTransactions))
	get("/v1/me/transactions/gifts", readLimit, h.authed(h.myTransactionGifts))
	get("/v1/me/transactions/gifts/{id}", readLimit, h.authed(h.myTransactionGiftsWith))
	get("/v1/me/transactions/store", readLimit, h.authed(h.myTransactionStore))
	get("/v1/me/transactions/entries", readLimit, h.authed(h.myTransactionEntries))
	// Diamond withdrawals: methods + policy + window, request (holds the
	// diamonds, idempotent on client_id), own request history.
	get("/v1/me/withdraw", readLimit, h.authed(h.myWithdrawHome))
	post("/v1/me/withdraw", loginLimit, h.authed(h.myWithdrawCreate))
	get("/v1/me/withdraw/requests", readLimit, h.authed(h.myWithdraws))
	// Coin recharge: packages + receiving accounts for this country, proof
	// upload, submit a claim, and my claims with their status.
	get("/v1/me/recharge", readLimit, h.authed(h.myRechargeHome))
	put("/v1/me/recharge/proof", partLimit, h.authed(h.myRechargeProof))
	post("/v1/me/recharge", loginLimit, h.authed(h.myRechargeCreate))
	get("/v1/me/recharge/requests", readLimit, h.authed(h.myRecharges))
	// Coin sellers, seller side: drawer gate + overview, receiver lookup,
	// the send itself (idempotent on client_id), history, team (read-only),
	// requests addressed to me with approve (sends, idempotent on the
	// request id) / reject.
	get("/v1/seller/me", readLimit, h.authed(h.sellerMe))
	get("/v1/seller/lookup", readLimit, h.authed(h.sellerLookup))
	post("/v1/seller/send", loginLimit, h.authed(h.sellerSend))
	get("/v1/seller/transfers", readLimit, h.authed(h.sellerTransfers))
	get("/v1/seller/team", readLimit, h.authed(h.sellerTeam))
	get("/v1/seller/requests", readLimit, h.authed(h.sellerRequests))
	post("/v1/seller/requests/{id}/approve", loginLimit, h.authed(h.sellerRequestDecide(true)))
	post("/v1/seller/requests/{id}/reject", loginLimit, h.authed(h.sellerRequestDecide(false)))
	get("/v1/seller/payroll", readLimit, h.authed(h.sellerPayrollInbox))
	post("/v1/seller/payroll/{id}/approve", loginLimit, h.authed(h.sellerPayrollDecide(true)))
	post("/v1/seller/payroll/{id}/reject", loginLimit, h.authed(h.sellerPayrollDecide(false)))
	// Coin sellers, user side: the browsable list (shape follows the control
	// panel), payment proof upload, a request to one seller, my requests,
	// and disputes with their chat thread.
	get("/v1/sellers", readLimit, h.authed(h.sellersPublic))
	put("/v1/sellers/proof", partLimit, h.authed(h.sellerProofUpload))
	post("/v1/sellers/{id}/request", loginLimit, h.authed(h.sellerRequestCreate))
	post("/v1/sellers/{id}/payroll", loginLimit, h.authed(h.sellerPayrollCreate))
	get("/v1/me/seller-requests", readLimit, h.authed(h.mySellerRequests))
	get("/v1/me/seller-payroll", readLimit, h.authed(h.mySellerPayroll))
	get("/v1/seller-payroll/{id}", readLimit, h.authed(h.sellerPayrollGet))
	post("/v1/seller-payroll/{id}/messages", loginLimit, h.authed(h.sellerPayrollMessage))
	post("/v1/seller-disputes", loginLimit, h.authed(h.sellerDisputeCreate))
	get("/v1/seller-disputes", readLimit, h.authed(h.mySellerDisputes))
	get("/v1/seller-disputes/{id}", readLimit, h.authed(h.sellerDisputeGet))
	post("/v1/seller-disputes/{id}/messages", loginLimit, h.authed(h.sellerDisputeMessage))
	// Transfers (user → user, role-gated by the console's rules): drawer gate
	// + my rule/limits/totals, receiver lookup (with their receive limit),
	// the send itself (idempotent on client_id), my history and disputes.
	get("/v1/transfer/me", readLimit, h.authed(h.transferMe))
	get("/v1/transfer/lookup", readLimit, h.authed(h.transferLookup))
	post("/v1/transfer/send", loginLimit, h.authed(h.transferSend))
	get("/v1/transfer/history", readLimit, h.authed(h.transferHistory))
	post("/v1/transfer-disputes", loginLimit, h.authed(h.transferDisputeCreate))
	get("/v1/transfer-disputes", readLimit, h.authed(h.myTransferDisputes))
	get("/v1/transfer-disputes/{id}", readLimit, h.authed(h.transferDisputeGet))
	post("/v1/transfer-disputes/{id}/messages", loginLimit, h.authed(h.transferDisputeMessage))
	// Exchange (user ↔ system conversion): gate + pairs/totals, the instant
	// conversion (idempotent on client_id) and my history. Separate feature
	// from transfers — different settings, mechanism and history.
	get("/v1/exchange/me", readLimit, h.authed(h.exchangeMe))
	post("/v1/exchange/convert", loginLimit, h.authed(h.exchangeConvert))
	get("/v1/exchange/history", readLimit, h.authed(h.exchangeHistory))
	// Live leaderboards (gift senders / hosts / agencies / creators / gamers).
	// Served from an in-process cache; the aggregate never runs on the hot path.
	get("/v1/leaderboard", readLimit, h.authed(h.leaderboard))
	// Creator rewards: earnings dashboard, per-post numbers, claims. Reads
	// hit projections only; claim moves money so it gets the login budget.
	get("/v1/creator/me", readLimit, h.authed(h.creatorMe))
	get("/v1/creator/posts", readLimit, h.authed(h.creatorPosts))
	get("/v1/creator/posts/{id}", readLimit, h.authed(h.creatorPostDetail))
	get("/v1/creator/rewards", readLimit, h.authed(h.creatorRewardsList))
	post("/v1/creator/claim", loginLimit, h.authed(h.creatorClaim))
	// Frames shop: browse, buy a duration package (idempotent on client_id),
	// list what you own, wear one.
	get("/v1/store/frames", readLimit, h.authed(h.framesCatalog))
	get("/v1/store/shelf", readLimit, h.authed(h.storeShelf))
	post("/v1/store/frames/purchase", typeLimit, h.authed(h.framesPurchase))
	get("/v1/me/frames", readLimit, h.authed(h.myFrames))
	post("/v1/me/frames/{id}/activate", typeLimit, h.authed(h.frameActivate))
	post("/v1/me/frames/{id}/deactivate", typeLimit, h.authed(h.frameDeactivate))

	// ─── games (Wave tenant + catalog) ─────────────────────────────────────
	// Catalog is an authenticated read so only signed-in users see playable
	// URLs. Wave calls /wave/game/* with the same access token the WebView
	// put in ?token= — those routes speak Wave's success/message/data shape.
	get("/v1/games/catalog", readLimit, h.authed(h.gamesCatalog))
	get("/wave/game/userInfo", readLimit, waveCORS(h.waveUserInfo))
	post("/wave/game/submitFlow", typeLimit, waveCORS(h.waveSubmitFlow))
	// Browsers preflight bearer POSTs; answer without hitting rate limits.
	mux.Handle("OPTIONS /wave/game/userInfo", waveCORS(func(http.ResponseWriter, *http.Request) {}))
	mux.Handle("OPTIONS /wave/game/submitFlow", waveCORS(func(http.ResponseWriter, *http.Request) {}))

	// ─── authenticated + permission gated: permission catalog + overrides ──
	get("/v1/rbac/catalog", readLimit, h.authed(h.requirePerm("admin.view_dashboard", h.rbacCatalog)))
	get("/v1/rbac/users/{id}", readLimit, h.authed(h.requireAnyPerm([]string{"admin.assign_roles", "memberships.view"}, h.userAccess)))
	get("/v1/rbac/users/{id}/permissions", readLimit, h.authed(h.requirePerm(permManagePermissions, h.adminUserPermissions)))
	post("/v1/rbac/users/{id}/permissions", loginLimit, h.authed(h.requirePerm(permManagePermissions, h.adminUserPermissionSet)))

	post("/v1/rbac/permissions", loginLimit, h.authed(h.requirePerm("admin.manage_permissions", h.createPermission)))
	patch("/v1/rbac/permissions/{id}", loginLimit, h.authed(h.requirePerm("admin.manage_permissions", h.updatePermission)))
	del("/v1/rbac/permissions/{id}", loginLimit, h.authed(h.requirePerm("admin.manage_permissions", h.deletePermission)))

	get("/v1/rbac/referral/settings", readLimit, h.authed(h.requirePerm("admin.manage_settings", h.referralSettingsGet)))
	put("/v1/rbac/referral/settings", loginLimit, h.authed(h.requirePerm("admin.manage_settings", h.referralSettingsPut)))

	// ─── role engine: definitions ───────────────────────────────────────────
	// Authorization is reach-based and decided in internal/roles; the router
	// only requires a signed-in caller. A role is addressed by id, code
	// (ROLE-000104), uid or slug/alias.
	get("/v1/roles", readLimit, h.authed(h.rolesList))
	get("/v1/roles/catalog", readLimit, h.authed(h.rolesCatalog))
	post("/v1/roles", loginLimit, h.authed(h.roleCreate))
	get("/v1/roles/{ref}", readLimit, h.authed(h.roleGet))
	patch("/v1/roles/{ref}", loginLimit, h.authed(h.roleUpdate))
	del("/v1/roles/{ref}", loginLimit, h.authed(h.roleDelete))
	put("/v1/roles/{ref}/permissions", loginLimit, h.authed(h.rolePermissionsPut))
	put("/v1/roles/{ref}/children", loginLimit, h.authed(h.roleChildrenPut))
	put("/v1/roles/{ref}/uplines", loginLimit, h.authed(h.roleUplinesPut))
	put("/v1/roles/{ref}/form", loginLimit, h.authed(h.roleFormPut))
	get("/v1/roles/{ref}/application-form", readLimit, h.authed(h.roleApplicationForm))
	post("/v1/roles/{ref}/status", loginLimit, h.authed(h.roleStatusPost))
	post("/v1/roles/{ref}/retire", loginLimit, h.authed(h.roleRetire))
	get("/v1/roles/{ref}/versions", readLimit, h.authed(h.roleVersions))
	get("/v1/roles/{ref}/members", readLimit, h.authed(h.roleMembersList))

	// ─── role engine: memberships, upline / downline, lifecycle ─────────────
	get("/v1/memberships", readLimit, h.authed(h.membershipsList))
	get("/v1/memberships/{id}", readLimit, h.authed(h.membershipGet))
	get("/v1/memberships/{id}/downline", readLimit, h.authed(h.membershipDownline))
	get("/v1/memberships/{id}/upline", readLimit, h.authed(h.membershipUpline))
	get("/v1/memberships/{id}/summary", readLimit, h.authed(h.membershipSummary))
	get("/v1/memberships/{id}/revenue", readLimit, h.authed(h.membershipRevenue))
	get("/v1/memberships/{id}/finance", readLimit, h.authed(h.membershipFinance))
	post("/v1/memberships/{id}/suspend", loginLimit, h.authed(h.membershipTransition("suspend")))
	post("/v1/memberships/{id}/reactivate", loginLimit, h.authed(h.membershipTransition("reactivate")))
	post("/v1/memberships/{id}/block", loginLimit, h.authed(h.membershipTransition("block")))
	post("/v1/memberships/{id}/unblock", loginLimit, h.authed(h.membershipTransition("unblock")))
	post("/v1/memberships/{id}/transfer/preview", loginLimit, h.authed(h.membershipTransferPreview))
	post("/v1/memberships/{id}/transfer", loginLimit, h.authed(h.membershipTransfer))
	post("/v1/memberships/{id}/revoke", loginLimit, h.authed(h.membershipRevoke))
	// Member self-service, gated by the role's policy switches (not perms):
	// leaving executes at once and informs the upline; shifting waits for the
	// new upline's consent.
	post("/v1/memberships/{id}/leave-upline", loginLimit, h.authed(h.membershipLeaveUpline))
	post("/v1/memberships/{id}/shift-upline", loginLimit, h.authed(h.membershipShiftUpline))
	post("/v1/memberships/{id}/reactivation-request", loginLimit, h.authed(h.membershipReactivationRequest))
	get("/v1/memberships/{id}/delegations", readLimit, h.authed(h.delegationsList))
	post("/v1/memberships/{id}/delegations", loginLimit, h.authed(h.delegationCreate))
	del("/v1/delegations/{id}", loginLimit, h.authed(h.delegationRevoke))

	// ─── role engine: requests (pending by default) ─────────────────────────
	post("/v1/requests/assign", loginLimit, h.authed(h.requestAssign))
	post("/v1/requests/apply", loginLimit, h.authed(h.requestApply))
	get("/v1/requests/inbox", readLimit, h.authed(h.requestsInbox))
	get("/v1/requests/inbox/count", readLimit, h.authed(h.requestsInboxCount))
	get("/v1/requests/{id}", readLimit, h.authed(h.requestGet))
	post("/v1/requests/{id}/approve", loginLimit, h.authed(h.requestDecide("approve")))
	post("/v1/requests/{id}/reject", loginLimit, h.authed(h.requestDecide("reject")))
	post("/v1/requests/{id}/cancel", loginLimit, h.authed(h.requestDecide("cancel")))

	// ─── face verification ──────────────────────────────────────────────────
	// Challenge + capture + poll for the app; list/decide/settings for the
	// console. Images live under the private o/faces/ prefix and are only
	// served through the perm-gated image route — never the CDN.
	post("/v1/face/challenge", loginLimit, h.authed(h.facesChallenge))
	post("/v1/face/verify", loginLimit, h.authed(h.facesVerify))
	get("/v1/face/status", readLimit, h.authed(h.facesStatus))
	get("/v1/face/attempts/{id}", readLimit, h.authed(h.facesAttempt))
	// faces.review is granted at platform reach on admin/administrator. Use
	// HasAny (not ScopeGlobal-only CanSlug) so membership-held platform reach
	// is enough — same pattern as other role-engine gates.
	get("/v1/admin/faces", readLimit, h.authed(h.requireFacesReview(h.adminFacesList)))
	get("/v1/admin/faces/settings", readLimit, h.authed(h.requirePerm("admin.manage_settings", h.adminFaceSettingsGet)))
	put("/v1/admin/faces/settings", loginLimit, h.authed(h.requirePerm("admin.manage_settings", h.adminFaceSettingsPut)))
	get("/v1/admin/faces/attempts", readLimit, h.authed(h.requireFacesReview(h.adminFacesAttempts)))
	get("/v1/admin/faces/{userId}", readLimit, h.authed(h.requireFacesReview(h.adminFacesDetail)))
	get("/v1/admin/faces/{userId}/image", readLimit, h.authed(h.requireFacesReview(h.adminFacesImage)))
	post("/v1/admin/faces/{userId}/approve", loginLimit, h.authed(h.requireFacesReview(h.adminFacesApprove)))
	post("/v1/admin/faces/{userId}/reject", loginLimit, h.authed(h.requireFacesReview(h.adminFacesReject)))
	// Administrator-only: mark a user face-verified without any capture.
	// `faces.verify_manual` has no explicit role grant, so only role 10
	// holds it via authz.expandPlatformAdministrator.
	post("/v1/admin/faces/{userId}/verify-manual", loginLimit, h.authed(h.requireFacesManualVerify(h.adminFacesVerifyManual)))

	// ─── role engine: referral codes + my surfaces ──────────────────────────
	post("/v1/referral/redeem", loginLimit, h.authed(h.referralRedeem))
	get("/v1/referral/codes/{code}", codeLimit, h.authed(h.referralLookup))
	get("/v1/me/memberships", readLimit, h.authed(h.myMemberships))
	get("/v1/me/workspace", readLimit, h.authed(h.myWorkspace))
	get("/v1/me/requests", readLimit, h.authed(h.myRoleRequests))
	get("/v1/me/referral-codes", readLimit, h.authed(h.myReferralCodes))
	get("/v1/users/{id}/organization", readLimit, h.authed(h.userOrganisation))
	get("/v1/users/{id}/requests", readLimit, h.authed(h.userRoleRequests))
	get("/v1/audit/roles", readLimit, h.authed(h.rolesAudit))

	// Admin: users directory
	get("/v1/admin/users", readLimit, h.authed(h.requirePerm("admin.manage_users", h.adminUsersList)))
	get("/v1/admin/users/search", readLimit, h.authed(h.requirePerm("admin.manage_users", h.adminAccountsSearch)))
	get("/v1/admin/users/{id}", readLimit, h.authed(h.requirePerm("admin.manage_users", h.adminUserGet)))
	post("/v1/admin/users/{id}/password", loginLimit, h.authed(h.requirePerm("admin.manage_users", h.adminUserSetPassword)))
	post("/v1/admin/users/{id}/username", loginLimit, h.authed(h.requirePerm("admin.manage_users", h.adminUserSetUsername)))
	post("/v1/admin/users/{id}/country", loginLimit, h.authed(h.requirePerm("admin.manage_users", h.adminUserSetCountry)))
	post("/v1/admin/users/{id}/ghost", loginLimit, h.authed(h.requirePerm("admin.manage_users", h.adminUserGhost)))
	post("/v1/admin/users/{id}/ban", loginLimit, h.authed(h.requirePerm("mod.ban_user", h.adminUserBan)))
	post("/v1/admin/users/{id}/unban", loginLimit, h.authed(h.requirePerm("mod.ban_user", h.adminUserUnban)))
	get("/v1/admin/users/{id}/restrictions", readLimit, h.authed(h.requireAnyPerm([]string{"admin.manage_users", "mod.ban_user"}, h.adminUserRestrictions)))
	get("/v1/admin/restrictions/account-bans", readLimit, h.authed(h.requirePerm("mod.ban_user", h.adminAccountBansList)))
	get("/v1/admin/restrictions/go-live-bans", readLimit, h.authed(h.requirePerm("mod.ban_user", h.adminGoLiveBansList)))
	get("/v1/admin/restrictions/join-live-bans", readLimit, h.authed(h.requirePerm("mod.ban_user", h.adminJoinLiveBansList)))
	get("/v1/admin/restrictions/post-bans", readLimit, h.authed(h.requirePerm("mod.ban_user", h.adminPostBansList)))
	get("/v1/admin/restrictions/device-bans", readLimit, h.authed(h.requirePerm("mod.ban_device", h.adminDeviceBansList)))
	get("/v1/admin/restrictions/host-blocks", readLimit, h.authed(h.requirePerm("admin.manage_users", h.adminHostBlocksList)))
	post("/v1/admin/restrictions/host-blocks/clear", loginLimit, h.authed(h.requirePerm("mod.ban_user", h.adminHostBlockClear)))
	patch("/v1/admin/users/{id}/screenshots", loginLimit, h.authed(h.requirePerm("admin.manage_users", h.adminUserScreenshots)))

	// ─── in-app moderation: capture grants, mic, warnings, block ───────────
	// Only administrator roles hold these by default; both permissions are
	// data, so any role — or one delegated account — can be given them.
	get("/v1/mod/users", readLimit, h.authed(h.requireAnyPerm([]string{"mod.app_users", "screen.capture.manage", "access.manage_features"}, h.modUserSearch)))
	get("/v1/mod/users/{id}", readLimit, h.authed(h.requireAnyPerm([]string{"mod.app_users", "screen.capture.manage"}, h.modUserGet)))
	post("/v1/mod/users/{id}/capture", loginLimit, h.authed(h.requirePerm("screen.capture.manage", h.modUserCapture)))
	post("/v1/mod/users/{id}/mic", loginLimit, h.authed(h.requirePerm("mod.app_users", h.modUserMic)))
	post("/v1/mod/users/{id}/warn", loginLimit, h.authed(h.requirePerm("mod.app_users", h.modUserWarn)))
	post("/v1/mod/users/{id}/block", loginLimit, h.authed(h.requirePerm("mod.app_users", h.modUserBlock)))
	post("/v1/mod/users/{id}/unblock", loginLimit, h.authed(h.requirePerm("mod.app_users", h.modUserUnblock)))

	// ─── feature access: who may see Live, go live, chat, capture ──────────
	// Role rows and per-account overrides for the four switches. One gate,
	// delegable like any other permission.
	get("/v1/admin/feature-access", readLimit, h.authed(h.requirePerm("access.manage_features", h.featureAccessList)))
	post("/v1/admin/feature-access/roles", loginLimit, h.authed(h.requirePerm("access.manage_features", h.featureAccessRole)))
	get("/v1/admin/feature-access/users/{id}", readLimit, h.authed(h.requirePerm("access.manage_features", h.featureAccessUser)))
	post("/v1/admin/feature-access/users/{id}", loginLimit, h.authed(h.requirePerm("access.manage_features", h.featureAccessUserSet)))
	// Find-friends directory: status and counts only, never contacts.
	get("/v1/admin/contact-sync", readLimit, h.authed(h.requirePerm("contacts.view_sync", h.contactSyncAdminList)))

	// App versions: list / create / edit / delete / toggle released builds.
	get("/v1/admin/app-versions", readLimit, h.authed(h.requirePerm("app.manage_versions", h.appVersionsList)))
	post("/v1/admin/app-versions", loginLimit, h.authed(h.requirePerm("app.manage_versions", h.appVersionCreate)))
	post("/v1/admin/app-versions/{id}", loginLimit, h.authed(h.requirePerm("app.manage_versions", h.appVersionUpdate)))
	del("/v1/admin/app-versions/{id}", loginLimit, h.authed(h.requirePerm("app.manage_versions", h.appVersionDelete)))
	// Crash reports from released builds, grouped by fingerprint. Same
	// permission as versions: whoever decides what ships is who needs to see
	// what the shipped build is doing.
	get("/v1/admin/app-crashes", readLimit, h.authed(h.requirePerm("app.manage_versions", h.appCrashesList)))
	post("/v1/admin/app-crashes/{fingerprint}/resolve", loginLimit, h.authed(h.requirePerm("app.manage_versions", h.appCrashResolve)))
	post("/v1/admin/users/{id}/wallet", loginLimit, h.authed(h.requirePerm("finance.adjust_wallet", h.adminUserWallet)))
	get("/v1/admin/users/{id}/devices", readLimit, h.authed(h.requirePerm("admin.manage_users", h.adminUserDevices)))
	get("/v1/admin/users/{id}/posts", readLimit, h.authed(h.requirePerm("admin.manage_users", h.adminUserPosts)))
	post("/v1/admin/users/{id}/posts/{pid}/restrict", loginLimit, h.authed(h.requirePerm("mod.remove_content", h.adminUserPostRestrict)))
	del("/v1/admin/users/{id}/posts/{pid}", loginLimit, h.authed(h.requirePerm("mod.remove_content", h.adminUserPostDelete)))
	get("/v1/admin/users/{id}/followers", readLimit, h.authed(h.requirePerm("admin.manage_users", h.adminUserFollowers)))
	get("/v1/admin/users/{id}/following", readLimit, h.authed(h.requirePerm("admin.manage_users", h.adminUserFollowing)))
	get("/v1/admin/devices/{id}/users", readLimit, h.authed(h.requirePerm("admin.manage_users", h.adminDeviceUsers)))
	post("/v1/admin/devices/{id}/ban", loginLimit, h.authed(h.requirePerm("mod.ban_device", h.adminDeviceBan)))
	post("/v1/admin/devices/{id}/unban", loginLimit, h.authed(h.requirePerm("mod.ban_device", h.adminDeviceUnban)))

	// Admin: gift catalog
	get("/v1/admin/gift-categories", readLimit, h.authed(h.requirePerm("finance.manage_gifts", h.giftCategoriesList)))
	post("/v1/admin/gift-categories", loginLimit, h.authed(h.requirePerm("finance.manage_gifts", h.giftCategoryCreate)))
	patch("/v1/admin/gift-categories/{id}", loginLimit, h.authed(h.requirePerm("finance.manage_gifts", h.giftCategoryUpdate)))
	get("/v1/admin/gifts", readLimit, h.authed(h.requirePerm("finance.manage_gifts", h.giftsList)))
	get("/v1/admin/gifts/{id}", readLimit, h.authed(h.requirePerm("finance.manage_gifts", h.giftGet)))
	post("/v1/admin/gifts", loginLimit, h.authed(h.requirePerm("finance.manage_gifts", h.giftCreate)))
	patch("/v1/admin/gifts/{id}", loginLimit, h.authed(h.requirePerm("finance.manage_gifts", h.giftUpdate)))
	del("/v1/admin/gifts/{id}", loginLimit, h.authed(h.requirePerm("finance.manage_gifts", h.giftDelete)))
	put("/v1/admin/gifts/upload", partLimit, h.authed(h.requirePerm("finance.manage_gifts", h.giftUpload)))
	get("/v1/admin/live-gifts", readLimit, h.authed(h.requirePerm("finance.manage_gifts", h.adminLiveGifts)))
	get("/v1/admin/live-gifts/totals", readLimit, h.authed(h.requirePerm("finance.manage_gifts", h.adminLiveGiftTotals)))

	// Admin: store nested categories
	get("/v1/admin/store-categories", readLimit, h.authed(h.requirePerm("finance.manage_store", h.storeCategoriesList)))
	post("/v1/admin/store-categories", loginLimit, h.authed(h.requirePerm("finance.manage_store", h.storeCategoryCreate)))
	patch("/v1/admin/store-categories/{id}", loginLimit, h.authed(h.requirePerm("finance.manage_store", h.storeCategoryUpdate)))
	del("/v1/admin/store-categories/{id}", loginLimit, h.authed(h.requirePerm("finance.manage_store", h.storeCategoryDelete)))

	// Admin: store items (frames, VIP, entrance effects) + asset uploads
	get("/v1/admin/store-items", readLimit, h.authed(h.requirePerm("finance.manage_store", h.storeItemsList)))
	post("/v1/admin/store-items", loginLimit, h.authed(h.requirePerm("finance.manage_store", h.storeItemCreate)))
	patch("/v1/admin/store-items/{id}", loginLimit, h.authed(h.requirePerm("finance.manage_store", h.storeItemUpdate)))
	del("/v1/admin/store-items/{id}", loginLimit, h.authed(h.requirePerm("finance.manage_store", h.storeItemDelete)))
	put("/v1/admin/store-items/upload", partLimit, h.authed(h.requirePerm("finance.manage_store", h.storeItemUpload)))

	// Admin: frames — assign to a user, and the purchases/grants log
	post("/v1/admin/users/{id}/frame", loginLimit, h.authed(h.requirePerm("finance.manage_store", h.adminAssignFrame)))
	get("/v1/admin/frame-purchases", readLimit, h.authed(h.requirePerm("finance.manage_store", h.adminFramePurchases)))
	post("/v1/admin/frame-purchases/{id}/expire", loginLimit, h.authed(h.requirePerm("finance.manage_store", h.adminFramePurchaseExpire)))
	del("/v1/admin/frame-purchases/{id}", loginLimit, h.authed(h.requirePerm("finance.manage_store", h.adminFramePurchaseRevoke)))

	get("/v1/admin/reward-rules", readLimit, h.authed(h.requirePerm("finance.manage_store", h.rewardRulesList)))
	post("/v1/admin/reward-rules", loginLimit, h.authed(h.requirePerm("finance.manage_store", h.rewardRuleCreate)))
	del("/v1/admin/reward-rules/{id}", loginLimit, h.authed(h.requirePerm("finance.manage_store", h.rewardRuleDelete)))
	get("/v1/admin/reward-rules/{id}/people", readLimit, h.authed(h.requirePerm("finance.manage_store", h.rewardPeople)))
	post("/v1/admin/reward-rules/{id}/grant", loginLimit, h.authed(h.requirePerm("finance.manage_store", h.rewardGrantEligible)))
	get("/v1/admin/reward-grants", readLimit, h.authed(h.requirePerm("finance.manage_store", h.rewardGrantsList)))

	// Promotional grants: bulk-assign frames/badges/entrances to roles for a timed window.
	get("/v1/admin/reward-promos", readLimit, h.authed(h.requirePerm("finance.manage_store", h.adminListPromos)))
	post("/v1/admin/reward-promos", loginLimit, h.authed(h.requirePerm("finance.manage_store", h.adminCreatePromo)))
	post("/v1/admin/reward-promos/{id}/grant", loginLimit, h.authed(h.requirePerm("finance.manage_store", h.adminGrantPromo)))
	post("/v1/admin/reward-promos/{id}/cancel", loginLimit, h.authed(h.requirePerm("finance.manage_store", h.adminCancelPromo)))

	get("/v1/admin/country-rates", readLimit, h.authed(h.requirePerm("finance.manage_coin_rates", h.countryRatesList)))
	put("/v1/admin/country-rates", loginLimit, h.authed(h.requirePerm("finance.manage_coin_rates", h.countryRatePut)))
	del("/v1/admin/country-rates/{id}", loginLimit, h.authed(h.requirePerm("finance.manage_coin_rates", h.countryRateDelete)))

	// Admin: sticker catalog (categories + options)
	get("/v1/admin/sticker-categories", readLimit, h.authed(h.requirePerm("finance.manage_stickers", h.stickerCategoriesList)))
	post("/v1/admin/sticker-categories", loginLimit, h.authed(h.requirePerm("finance.manage_stickers", h.stickerCategoryCreate)))
	patch("/v1/admin/sticker-categories/{id}", loginLimit, h.authed(h.requirePerm("finance.manage_stickers", h.stickerCategoryUpdate)))
	get("/v1/admin/stickers", readLimit, h.authed(h.requirePerm("finance.manage_stickers", h.stickersList)))
	get("/v1/admin/stickers/{id}", readLimit, h.authed(h.requirePerm("finance.manage_stickers", h.stickerGet)))
	post("/v1/admin/stickers", loginLimit, h.authed(h.requirePerm("finance.manage_stickers", h.stickerCreate)))
	patch("/v1/admin/stickers/{id}", loginLimit, h.authed(h.requirePerm("finance.manage_stickers", h.stickerUpdate)))
	del("/v1/admin/stickers/{id}", loginLimit, h.authed(h.requirePerm("finance.manage_stickers", h.stickerDelete)))
	put("/v1/admin/stickers/upload", partLimit, h.authed(h.requirePerm("finance.manage_stickers", h.stickerUpload)))

	// Admin: gifting levels (sender / receiver ladders) + who stands where
	get("/v1/admin/levels", readLimit, h.authed(h.requirePerm("finance.manage_levels", h.levelTiersList)))
	post("/v1/admin/levels", loginLimit, h.authed(h.requirePerm("finance.manage_levels", h.levelTierCreate)))
	patch("/v1/admin/levels/{id}", loginLimit, h.authed(h.requirePerm("finance.manage_levels", h.levelTierUpdate)))
	del("/v1/admin/levels/{id}", loginLimit, h.authed(h.requirePerm("finance.manage_levels", h.levelTierDelete)))
	put("/v1/admin/levels/upload", partLimit, h.authed(h.requirePerm("finance.manage_levels", h.levelUpload)))
	get("/v1/admin/levels/users", readLimit, h.authed(h.requirePerm("finance.manage_levels", h.levelUsers)))
	get("/v1/admin/levels/users/{id}", readLimit, h.authed(h.requirePerm("finance.manage_levels", h.levelUser)))

	// Admin: live broadcasts (audio / video / PK), rosters, end any room
	get("/v1/admin/live/rooms", readLimit, h.authed(h.requirePerm("admin.manage_live", h.adminLiveRooms)))
	get("/v1/admin/live/rooms/{id}", readLimit, h.authed(h.requirePerm("admin.manage_live", h.adminLiveRoom)))
	get("/v1/admin/live/rooms/{id}/people", readLimit, h.authed(h.requirePerm("admin.manage_live", h.adminLivePeople)))
	post("/v1/admin/live/rooms/{id}/end", loginLimit, h.authed(h.requirePerm("live.end_any", h.adminLiveEnd)))
	post("/v1/admin/live/rooms/{id}/keep-open", loginLimit, h.authed(h.requirePerm("admin.manage_live", h.adminLiveKeepOpen)))
	post("/v1/admin/live/rooms/{id}/pin", loginLimit, h.authed(h.requirePerm("admin.manage_live", h.adminLivePin)))

	// Admin: verified live time — search by username / email / phone / id,
	// a host's days and sessions, a room's proof timeline, platform days,
	// who is counting right now, reconciliation findings, rebuilds, health.
	get("/v1/admin/live-time/search", readLimit, h.authed(h.requirePerm("live.view_time", h.adminLiveTimeSearch)))
	get("/v1/admin/live-time/users/{id}", readLimit, h.authed(h.requirePerm("live.view_time", h.adminLiveTimeUser)))
	get("/v1/admin/live-time/users/{id}/sessions", readLimit, h.authed(h.requirePerm("live.view_time", h.adminLiveTimeSessions)))
	get("/v1/admin/live-time/rooms/{id}", readLimit, h.authed(h.requirePerm("live.view_time", h.adminLiveTimeRoom)))
	get("/v1/admin/live-time/days", readLimit, h.authed(h.requirePerm("live.view_time", h.adminLiveTimeDays)))
	get("/v1/admin/live-time/live", readLimit, h.authed(h.requirePerm("live.view_time", h.adminLiveTimeLive)))
	get("/v1/admin/live-time/findings", readLimit, h.authed(h.requirePerm("live.view_time", h.adminLiveTimeFindings)))
	get("/v1/admin/live-time/health", readLimit, h.authed(h.requirePerm("live.view_time", h.adminLiveTimeHealth)))
	post("/v1/admin/live-time/findings/{id}/resolve", loginLimit, h.authed(h.requirePerm("live.manage_time", h.adminLiveTimeResolve)))
	post("/v1/admin/live-time/users/{id}/rebuild", loginLimit, h.authed(h.requirePerm("live.manage_time", h.adminLiveTimeRebuildUser)))
	post("/v1/admin/live-time/rebuild", loginLimit, h.authed(h.requirePerm("live.manage_time", h.adminLiveTimeRebuildAll)))
	// Host: My Live — today / week / month / lifetime, day records, sessions.
	get("/v1/me/live-time", readLimit, h.authed(h.myLiveTime))
	get("/v1/me/live-time/days", readLimit, h.authed(h.myLiveTimeDays))
	get("/v1/me/live-time/sessions", readLimit, h.authed(h.myLiveTimeSessions))

	// ─── live rewards: My Rewards, eligibility, claims; dashboard section ──
	get("/v1/me/rewards", readLimit, h.authed(h.myRewards))
	get("/v1/me/rewards/history", readLimit, h.authed(h.myRewardHistory))
	get("/v1/me/rewards/eligibility", readLimit, h.authed(h.myRewardEligibility))
	get("/v1/me/rewards/{id}", readLimit, h.authed(h.myRewardDetail))
	post("/v1/me/rewards/claim", loginLimit, h.authed(h.myRewardClaim))
	get("/v1/admin/rewards/health", readLimit, h.authed(h.requirePerm("reward.view", h.adminRewardHealth)))
	get("/v1/admin/rewards/stats", readLimit, h.authed(h.requirePerm("reward.view", h.adminRewardStats)))
	get("/v1/admin/rewards/payouts", readLimit, h.authed(h.requirePerm("reward.view", h.adminRewardPayouts)))
	get("/v1/admin/rewards/payouts/{id}", readLimit, h.authed(h.requirePerm("reward.view", h.adminRewardDetail)))
	get("/v1/admin/rewards/search", readLimit, h.authed(h.requirePerm("reward.view", h.adminRewardSearch)))
	get("/v1/admin/rewards/roster", readLimit, h.authed(h.requirePerm("reward.view", h.adminRewardRoster)))
	get("/v1/admin/rewards/users/{id}", readLimit, h.authed(h.requirePerm("reward.view", h.adminRewardUser)))
	get("/v1/admin/rewards/users/{id}/history", readLimit, h.authed(h.requirePerm("reward.view", h.adminRewardUserHistory)))
	post("/v1/admin/rewards/users/{id}/reevaluate", loginLimit, h.authed(h.requirePerm("reward.reconcile", h.adminRewardReevaluate)))
	post("/v1/admin/rewards/users/{id}/time-reset", loginLimit, h.authed(h.requirePerm("reward.issue_manual", h.adminRewardTimeReset)))
	del("/v1/admin/rewards/time-resets/{id}", loginLimit, h.authed(h.requirePerm("reward.issue_manual", h.adminRewardTimeResetRevoke)))
	get("/v1/admin/rewards/campaigns", readLimit, h.authed(h.requirePerm("reward.view", h.adminRewardCampaigns)))
	post("/v1/admin/rewards/campaigns", loginLimit, h.authed(h.requirePerm("reward.manage_policy", h.adminRewardCampaignCreate)))
	get("/v1/admin/rewards/campaigns/{id}", readLimit, h.authed(h.requirePerm("reward.view", h.adminRewardCampaign)))
	patch("/v1/admin/rewards/campaigns/{id}", loginLimit, h.authed(h.requirePerm("reward.manage_policy", h.adminRewardCampaignUpdate)))
	post("/v1/admin/rewards/campaigns/{id}/versions", loginLimit, h.authed(h.requirePerm("reward.manage_policy", h.adminRewardVersionCreate)))
	post("/v1/admin/rewards/campaigns/{id}/versions/validate", loginLimit, h.authed(h.requirePerm("reward.manage_policy", h.adminRewardVersionValidate)))
	put("/v1/admin/rewards/versions/{id}", loginLimit, h.authed(h.requirePerm("reward.manage_policy", h.adminRewardVersionUpdate)))
	del("/v1/admin/rewards/versions/{id}", loginLimit, h.authed(h.requirePerm("reward.manage_policy", h.adminRewardVersionDelete)))
	post("/v1/admin/rewards/versions/{id}/activate", loginLimit, h.authed(h.requirePerm("reward.manage_policy", h.adminRewardVersionActivate)))
	post("/v1/admin/rewards/versions/{id}/ladder-toggles", loginLimit, h.authed(h.requirePerm("reward.manage_policy", h.adminRewardLadderToggles)))
	post("/v1/admin/rewards/manual", loginLimit, h.authed(h.requirePerm("reward.issue_manual", h.adminRewardManual)))
	post("/v1/admin/rewards/payouts/{id}/reverse", loginLimit, h.authed(h.requirePerm("reward.issue_manual", h.adminRewardReverse)))
	post("/v1/admin/rewards/payouts/reverse-preview", loginLimit, h.authed(h.requirePerm("reward.issue_manual", h.adminRewardReversePreview)))
	post("/v1/admin/rewards/payouts/reverse-bulk", loginLimit, h.authed(h.requirePerm("reward.issue_manual", h.adminRewardReverseBulk)))
	get("/v1/admin/rewards/findings", readLimit, h.authed(h.requirePerm("reward.view", h.adminRewardFindings)))
	post("/v1/admin/rewards/findings/{id}/resolve", loginLimit, h.authed(h.requirePerm("reward.resolve", h.adminRewardResolve)))
	post("/v1/admin/rewards/rebuild", loginLimit, h.authed(h.requirePerm("reward.reconcile", h.adminRewardRebuild)))
	get("/v1/admin/settings/rewards", readLimit, h.authed(h.requirePerm("admin.manage_settings", h.adminRewardSettingsGet)))
	put("/v1/admin/settings/rewards", loginLimit, h.authed(h.requirePerm("admin.manage_settings", h.adminRewardSettingsPut)))

	// ─── gifting engine: policies, catalog tree, records, health; dashboard ──
	get("/v1/admin/gifting/vocab", readLimit, h.authed(h.requirePerm(permGiftView, h.giftingVocab)))
	get("/v1/admin/gifting/policies", readLimit, h.authed(h.requirePerm(permGiftView, h.adminGiftPolicies)))
	post("/v1/admin/gifting/policies", loginLimit, h.authed(h.requirePerm(permGiftManage, h.adminGiftPolicyCreate)))
	post("/v1/admin/gifting/policies/validate", typeLimit, h.authed(h.requirePerm(permGiftView, h.adminGiftPolicyValidate)))
	get("/v1/admin/gifting/policies/{id}", readLimit, h.authed(h.requirePerm(permGiftView, h.adminGiftPolicy)))
	patch("/v1/admin/gifting/policies/{id}", loginLimit, h.authed(h.requirePerm(permGiftManage, h.adminGiftPolicyUpdate)))
	post("/v1/admin/gifting/policies/{id}/status", loginLimit, h.authed(h.requirePerm(permGiftManage, h.adminGiftPolicyStatus)))
	post("/v1/admin/gifting/policies/{id}/versions", loginLimit, h.authed(h.requirePerm(permGiftManage, h.adminGiftVersionCreate)))
	put("/v1/admin/gifting/versions/{id}", loginLimit, h.authed(h.requirePerm(permGiftManage, h.adminGiftVersionUpdate)))
	post("/v1/admin/gifting/versions/{id}/activate", loginLimit, h.authed(h.requirePerm(permGiftManage, h.adminGiftVersionActivate)))
	post("/v1/admin/gifting/simulate", typeLimit, h.authed(h.requirePerm(permGiftView, h.adminGiftSimulate)))
	get("/v1/admin/gifting/explain/{id}", readLimit, h.authed(h.requirePerm(permGiftView, h.adminGiftExplain)))
	get("/v1/admin/gifting/catalog", readLimit, h.authed(h.requirePerm(permGiftView, h.adminGiftTree)))
	put("/v1/admin/gifting/categories/{id}/parent", loginLimit, h.authed(h.requirePerm(permGiftManage, h.adminGiftCategoryParent)))
	post("/v1/admin/gifting/gifts/{id}/links", loginLimit, h.authed(h.requirePerm(permGiftManage, h.adminGiftLink)))
	del("/v1/admin/gifting/gifts/{id}/links/{cat}", loginLimit, h.authed(h.requirePerm(permGiftManage, h.adminGiftUnlink)))
	get("/v1/admin/gifting/conversion", readLimit, h.authed(h.requirePerm(permGiftView, h.adminGiftConversion)))
	post("/v1/admin/gifting/conversion", loginLimit, h.authed(h.requirePerm(permGiftManage, h.adminGiftConversionPut)))
	get("/v1/admin/gifting/records", readLimit, h.authed(h.requirePerm(permGiftView, h.adminGiftRecords)))
	get("/v1/admin/gifting/records/{id}", readLimit, h.authed(h.requirePerm(permGiftView, h.adminGiftRecord)))
	post("/v1/admin/gifting/records/{id}/repair", loginLimit, h.authed(h.requirePerm(permGiftRepair, h.adminGiftRepair)))
	get("/v1/admin/gifting/users/{id}", readLimit, h.authed(h.requirePerm(permGiftView, h.adminGiftUser)))
	get("/v1/admin/gifting/stats", readLimit, h.authed(h.requirePerm(permGiftView, h.adminGiftStats)))
	get("/v1/admin/gifting/health", readLimit, h.authed(h.requirePerm(permGiftView, h.adminGiftHealth)))
	get("/v1/admin/gifting/audit", readLimit, h.authed(h.requirePerm(permGiftView, h.adminGiftAudit)))
	get("/v1/admin/settings/gifting", readLimit, h.authed(h.requirePerm("admin.manage_settings", h.adminGiftSettingsGet)))
	put("/v1/admin/settings/gifting", loginLimit, h.authed(h.requirePerm("admin.manage_settings", h.adminGiftSettingsPut)))
	// Process counters for a scraper (bearer from METRICS_TOKEN; 404 otherwise).
	get("/metrics", readLimit, h.metrics)

	// Admin: withdrawals — payment methods, policy (min/max/window), queue by
	// country, approve / reject
	get("/v1/admin/payment-methods", readLimit, h.authed(h.requirePerm(permWithdrawals, h.adminPaymentMethods)))
	post("/v1/admin/payment-methods", loginLimit, h.authed(h.requirePerm(permWithdrawals, h.adminPaymentMethodCreate)))
	put("/v1/admin/payment-methods/upload", partLimit, h.authed(h.requirePerm(permWithdrawals, h.adminPaymentMethodUpload)))
	patch("/v1/admin/payment-methods/{id}", loginLimit, h.authed(h.requirePerm(permWithdrawals, h.adminPaymentMethodUpdate)))
	del("/v1/admin/payment-methods/{id}", loginLimit, h.authed(h.requirePerm(permWithdrawals, h.adminPaymentMethodDelete)))
	get("/v1/admin/withdrawals/settings", readLimit, h.authed(h.requirePerm(permWithdrawals, h.adminWithdrawSettingsGet)))
	put("/v1/admin/withdrawals/settings", loginLimit, h.authed(h.requirePerm(permWithdrawals, h.adminWithdrawSettingsPut)))
	get("/v1/admin/withdrawals/countries", readLimit, h.authed(h.requirePerm(permWithdrawals, h.adminWithdrawCountries)))
	get("/v1/admin/withdrawals", readLimit, h.authed(h.requirePerm(permWithdrawals, h.adminWithdraws)))

	// ─── role commission (platform-funded upline share of downline gifts) ──
	// Management: anyone with a non-user role sees downline counts + gift
	// sending/receiving. Separate from commission; no money moves here.
	get("/v1/me/team", readLimit, h.authed(h.myTeam))
	get("/v1/me/team/roles/{id}/members", readLimit, h.authed(h.myTeamMembers))
	get("/v1/me/team/members/{id}", readLimit, h.authed(h.myTeamMember))

	get("/v1/me/commission", readLimit, h.authed(h.myCommission))
	get("/v1/me/commission/hosts", readLimit, h.authed(h.myCommissionHosts))
	get("/v1/me/commission/history", readLimit, h.authed(h.myCommissionHistory))
	get("/v1/me/commission/series", readLimit, h.authed(h.myCommissionSeries))
	post("/v1/me/commission/claim", loginLimit, h.authed(h.myCommissionClaim))
	// commission.manage is the dedicated grant; withdraw/settings admins can
	// reach the same console so Money operators see it without a re-grant.
	commissionAdmin := []string{permCommission, permWithdrawals, "admin.manage_settings"}
	get("/v1/admin/commission/programs", readLimit, h.authed(h.requireAnyPerm(commissionAdmin, h.adminCommissionPrograms)))
	post("/v1/admin/commission/programs", loginLimit, h.authed(h.requireAnyPerm(commissionAdmin, h.adminCommissionProgramCreate)))
	put("/v1/admin/commission/programs/{id}", loginLimit, h.authed(h.requireAnyPerm(commissionAdmin, h.adminCommissionProgramUpdate)))
	del("/v1/admin/commission/programs/{id}", loginLimit, h.authed(h.requireAnyPerm(commissionAdmin, h.adminCommissionProgramDelete)))
	get("/v1/admin/commission/periods", readLimit, h.authed(h.requireAnyPerm(commissionAdmin, h.adminCommissionPeriods)))
	get("/v1/admin/commission/periods/{id}/hosts", readLimit, h.authed(h.requireAnyPerm(commissionAdmin, h.adminCommissionPeriodHosts)))
	get("/v1/admin/commission/programs/{id}/live", readLimit, h.authed(h.requireAnyPerm(commissionAdmin, h.adminCommissionLive)))
	get("/v1/admin/commission/programs/{id}/live/{user_id}/hosts", readLimit, h.authed(h.requireAnyPerm(commissionAdmin, h.adminCommissionLiveHosts)))

	// Target salary: fixed diamonds when a downline hits X hosts / Y amount
	// inside each team. Roles are picked from the existing list.
	get("/v1/me/salary", readLimit, h.authed(h.mySalary))
	get("/v1/me/salary/units", readLimit, h.authed(h.mySalaryUnits))
	get("/v1/me/salary/history", readLimit, h.authed(h.mySalaryHistory))
	post("/v1/me/salary/claim", loginLimit, h.authed(h.mySalaryClaim))
	salaryAdmin := []string{permSalary, permWithdrawals, "admin.manage_settings"}
	get("/v1/admin/salary/programs", readLimit, h.authed(h.requireAnyPerm(salaryAdmin, h.adminSalaryPrograms)))
	post("/v1/admin/salary/programs", loginLimit, h.authed(h.requireAnyPerm(salaryAdmin, h.adminSalaryProgramCreate)))
	put("/v1/admin/salary/programs/{id}", loginLimit, h.authed(h.requireAnyPerm(salaryAdmin, h.adminSalaryProgramUpdate)))
	del("/v1/admin/salary/programs/{id}", loginLimit, h.authed(h.requireAnyPerm(salaryAdmin, h.adminSalaryProgramDelete)))
	get("/v1/admin/salary/periods", readLimit, h.authed(h.requireAnyPerm(salaryAdmin, h.adminSalaryPeriods)))
	get("/v1/admin/salary/periods/{id}/units", readLimit, h.authed(h.requireAnyPerm(salaryAdmin, h.adminSalaryPeriodUnits)))
	get("/v1/admin/salary/programs/{id}/live", readLimit, h.authed(h.requireAnyPerm(salaryAdmin, h.adminSalaryLive)))
	get("/v1/admin/salary/programs/{id}/live/{user_id}/units", readLimit, h.authed(h.requireAnyPerm(salaryAdmin, h.adminSalaryLiveUnits)))

	// ─── game winning ranking (levels on game winnings, reward per level) ─────
	get("/v1/me/game-rank", readLimit, h.authed(h.myGameRank))
	get("/v1/me/game-rank/rewards", readLimit, h.authed(h.myGameRankRewards))
	post("/v1/me/game-rank/claim", loginLimit, h.authed(h.myGameRankClaim))
	// gamerank.manage is the dedicated grant; withdraw/settings admins reach
	// the same console, matching how the commission console is gated.
	gameRankAdmin := []string{permGameRank, permWithdrawals, "admin.manage_settings"}
	get("/v1/admin/game-rank/levels", readLimit, h.authed(h.requireAnyPerm(gameRankAdmin, h.adminGameRankLevels)))
	post("/v1/admin/game-rank/levels", loginLimit, h.authed(h.requireAnyPerm(gameRankAdmin, h.adminGameRankLevelCreate)))
	put("/v1/admin/game-rank/levels/{id}", loginLimit, h.authed(h.requireAnyPerm(gameRankAdmin, h.adminGameRankLevelUpdate)))
	del("/v1/admin/game-rank/levels/{id}", loginLimit, h.authed(h.requireAnyPerm(gameRankAdmin, h.adminGameRankLevelDelete)))
	get("/v1/admin/game-rank/progress", readLimit, h.authed(h.requireAnyPerm(gameRankAdmin, h.adminGameRankProgress)))
	get("/v1/admin/game-rank/rewards", readLimit, h.authed(h.requireAnyPerm(gameRankAdmin, h.adminGameRankRewards)))
	post("/v1/admin/game-rank/grants", loginLimit, h.authed(h.requireAnyPerm(gameRankAdmin, h.adminGameRankGrant)))

	// ─── PK winning ranking (ladder on eligible Random-PK wins) ───────────────
	get("/v1/me/pk/rank", readLimit, h.authed(h.myPkRank))
	get("/v1/me/pk/rank/rewards", readLimit, h.authed(h.myPkRankRewards))
	get("/v1/me/pk/rank/matches", readLimit, h.authed(h.myPkRankMatches))
	post("/v1/me/pk/rank/claim", loginLimit, h.authed(h.myPkRankClaim))
	get("/v1/users/{id}/pk/rank/badge", readLimit, h.authed(h.userPkRankBadge))
	pkRankAdmin := []string{permPkRank, permPkRankView, permWithdrawals, "admin.manage_settings"}
	get("/v1/admin/pk-rank/levels", readLimit, h.authed(h.requireAnyPerm(pkRankAdmin, h.adminPkRankLevels)))
	post("/v1/admin/pk-rank/levels", loginLimit, h.authed(h.requirePerm(permPkRank, h.adminPkRankLevelCreate)))
	put("/v1/admin/pk-rank/levels/{id}", loginLimit, h.authed(h.requirePerm(permPkRank, h.adminPkRankLevelUpdate)))
	del("/v1/admin/pk-rank/levels/{id}", loginLimit, h.authed(h.requirePerm(permPkRank, h.adminPkRankLevelDelete)))
	get("/v1/admin/pk-rank/progress", readLimit, h.authed(h.requireAnyPerm(pkRankAdmin, h.adminPkRankProgress)))
	get("/v1/admin/pk-rank/matches", readLimit, h.authed(h.requireAnyPerm(pkRankAdmin, h.adminPkRankMatches)))
	get("/v1/admin/pk-rank/rewards", readLimit, h.authed(h.requireAnyPerm(pkRankAdmin, h.adminPkRankRewards)))
	post("/v1/admin/pk-rank/grants", loginLimit, h.authed(h.requirePerm(permPkRank, h.adminPkRankGrant)))
	get("/v1/admin/settings/pk-rank", readLimit, h.authed(h.requireAnyPerm(pkRankAdmin, h.adminPkRankSettingsGet)))
	put("/v1/admin/settings/pk-rank", loginLimit, h.authed(h.requireAnyPerm([]string{permPkRank, "admin.manage_settings"}, h.adminPkRankSettingsPut)))

	// ─── paid chat & calls (sender pays receiver per message / call / minute) ──
	get("/v1/me/paid-contact", readLimit, h.authed(h.myPaidContact))
	put("/v1/me/paid-contact/rates", loginLimit, h.authed(h.myPaidContactRates))
	del("/v1/me/paid-contact/rates", loginLimit, h.authed(h.myPaidContactRatesClear))
	get("/v1/me/paid-contact/history", readLimit, h.authed(h.myPaidContactHistory))
	get("/v1/me/paid-contact/by-peer", readLimit, h.authed(h.myPaidContactByPeer))
	post("/v1/me/paid-contact/claim", loginLimit, h.authed(h.myPaidContactClaim))
	paidAdmin := []string{permPaidContact, permWithdrawals, "admin.manage_settings"}
	get("/v1/admin/settings/paid-contact", readLimit, h.authed(h.requireAnyPerm(paidAdmin, h.adminPaidSettingsGet)))
	put("/v1/admin/settings/paid-contact", loginLimit, h.authed(h.requireAnyPerm(paidAdmin, h.adminPaidSettingsPut)))
	get("/v1/admin/paid-contact/rates", readLimit, h.authed(h.requireAnyPerm(paidAdmin, h.adminPaidRates)))
	post("/v1/admin/paid-contact/rates", loginLimit, h.authed(h.requireAnyPerm(paidAdmin, h.adminPaidRateCreate)))
	put("/v1/admin/paid-contact/rates/{id}", loginLimit, h.authed(h.requireAnyPerm(paidAdmin, h.adminPaidRateUpdate)))
	del("/v1/admin/paid-contact/rates/{id}", loginLimit, h.authed(h.requireAnyPerm(paidAdmin, h.adminPaidRateDelete)))
	get("/v1/admin/paid-contact/charges", readLimit, h.authed(h.requireAnyPerm(paidAdmin, h.adminPaidCharges)))
	get("/v1/admin/paid-contact/user-rates", readLimit, h.authed(h.requireAnyPerm(paidAdmin, h.adminPaidUserRates)))
	post("/v1/admin/withdrawals/{id}/approve", loginLimit, h.authed(h.requirePerm(permWithdrawals, h.adminWithdrawDecide(true))))
	post("/v1/admin/withdrawals/{id}/reject", loginLimit, h.authed(h.requirePerm(permWithdrawals, h.adminWithdrawDecide(false))))

	// Admin: recharge — packages (price → coins), receiving accounts, and the
	// proof queue (approve credits coins, reject carries a reason).
	get("/v1/admin/recharge/packages", readLimit, h.authed(h.requirePerm(permRecharge, h.adminRechargePackages)))
	post("/v1/admin/recharge/packages", loginLimit, h.authed(h.requirePerm(permRecharge, h.adminRechargePackageCreate)))
	patch("/v1/admin/recharge/packages/{id}", loginLimit, h.authed(h.requirePerm(permRecharge, h.adminRechargePackageUpdate)))
	del("/v1/admin/recharge/packages/{id}", loginLimit, h.authed(h.requirePerm(permRecharge, h.adminRechargePackageDelete)))
	get("/v1/admin/recharge/methods", readLimit, h.authed(h.requirePerm(permRecharge, h.adminRechargeMethods)))
	post("/v1/admin/recharge/methods", loginLimit, h.authed(h.requirePerm(permRecharge, h.adminRechargeMethodCreate)))
	patch("/v1/admin/recharge/methods/{id}", loginLimit, h.authed(h.requirePerm(permRecharge, h.adminRechargeMethodUpdate)))
	del("/v1/admin/recharge/methods/{id}", loginLimit, h.authed(h.requirePerm(permRecharge, h.adminRechargeMethodDelete)))
	get("/v1/admin/recharge/stats", readLimit, h.authed(h.requirePerm(permRecharge, h.adminRechargeStats)))
	get("/v1/admin/recharge/requests", readLimit, h.authed(h.requirePerm(permRecharge, h.adminRecharges)))
	post("/v1/admin/recharge/requests/{id}/approve", loginLimit, h.authed(h.requirePerm(permRecharge, h.adminRechargeDecide(true))))
	post("/v1/admin/recharge/requests/{id}/reject", loginLimit, h.authed(h.requirePerm(permRecharge, h.adminRechargeDecide(false))))

	// Admin: coin sellers — the console. Reads need sellers.view (or manage);
	// writes need sellers.manage. The settings GET/PUT also answer to
	// sellers.manage so a seller admin does not need the whole settings panel.
	sellersRead := []string{permSellersManage, permSellersView}
	get("/v1/admin/sellers", readLimit, h.authed(h.requireAnyPerm(sellersRead, h.adminSellers)))
	get("/v1/admin/sellers/payroll", readLimit, h.authed(h.requireAnyPerm(sellersRead, h.adminSellerPayroll)))
	get("/v1/admin/sellers/transfers", readLimit, h.authed(h.requireAnyPerm(sellersRead, h.adminSellerTransfersAll)))
	post("/v1/admin/sellers/transfers/{id}/status", loginLimit, h.authed(h.requirePerm(permSellersManage, h.adminSellerTransferStatus)))
	get("/v1/admin/sellers/disputes", readLimit, h.authed(h.requireAnyPerm(sellersRead, h.adminSellerDisputes)))
	post("/v1/admin/sellers/disputes/{id}/resolve", loginLimit, h.authed(h.requirePerm(permSellersManage, h.adminSellerDisputeResolve)))
	get("/v1/admin/sellers/{id}", readLimit, h.authed(h.requireAnyPerm(sellersRead, h.adminSellerGet)))
	patch("/v1/admin/sellers/{id}", loginLimit, h.authed(h.requirePerm(permSellersManage, h.adminSellerPatch)))
	post("/v1/admin/sellers/{id}/topup", loginLimit, h.authed(h.requirePerm(permSellersManage, h.adminSellerTopup)))
	get("/v1/admin/sellers/{id}/topups", readLimit, h.authed(h.requireAnyPerm(sellersRead, h.adminSellerTopups)))
	get("/v1/admin/sellers/{id}/transfers", readLimit, h.authed(h.requireAnyPerm(sellersRead, h.adminSellerTransfers)))
	get("/v1/admin/sellers/{id}/team", readLimit, h.authed(h.requireAnyPerm(sellersRead, h.adminSellerTeam)))
	get("/v1/admin/settings/sellers", readLimit, h.authed(h.requireAnyPerm([]string{permSellersManage, "admin.manage_settings"}, h.adminSellerSettingsGet)))
	put("/v1/admin/settings/sellers", loginLimit, h.authed(h.requireAnyPerm([]string{permSellersManage, "admin.manage_settings"}, h.adminSellerSettingsPut)))

	// Admin: transfers — the console. Reads need transfer.view (or manage);
	// writes need transfer.manage. Settings also answer to admin.manage_settings.
	transfersRead := []string{permTransferManage, permTransferView}
	get("/v1/admin/transfers", readLimit, h.authed(h.requireAnyPerm(transfersRead, h.adminTransfers)))
	post("/v1/admin/transfers/{id}/status", loginLimit, h.authed(h.requirePerm(permTransferManage, h.adminTransferStatus)))
	get("/v1/admin/transfers/disputes", readLimit, h.authed(h.requireAnyPerm(transfersRead, h.adminTransferDisputes)))
	post("/v1/admin/transfers/disputes/{id}/resolve", loginLimit, h.authed(h.requirePerm(permTransferManage, h.adminTransferDisputeResolve)))
	get("/v1/admin/transfers/limits/{id}", readLimit, h.authed(h.requireAnyPerm(transfersRead, h.adminTransferLimitsGet)))
	put("/v1/admin/transfers/limits/{id}", loginLimit, h.authed(h.requirePerm(permTransferManage, h.adminTransferLimitsPut)))
	get("/v1/admin/settings/transfer", readLimit, h.authed(h.requireAnyPerm([]string{permTransferManage, "admin.manage_settings"}, h.adminTransferSettingsGet)))
	put("/v1/admin/settings/transfer", loginLimit, h.authed(h.requireAnyPerm([]string{permTransferManage, "admin.manage_settings"}, h.adminTransferSettingsPut)))

	// Admin: creator rewards — program settings, milestone rules, grants.
	creatorRead := []string{permCreatorManage, permCreatorView}
	get("/v1/admin/creator/overview", readLimit, h.authed(h.requireAnyPerm(creatorRead, h.adminCreatorOverview)))
	get("/v1/admin/creator/rules", readLimit, h.authed(h.requireAnyPerm(creatorRead, h.adminCreatorRules)))
	post("/v1/admin/creator/rules", loginLimit, h.authed(h.requirePerm(permCreatorManage, h.adminCreatorRuleCreate)))
	put("/v1/admin/creator/rules/{id}", loginLimit, h.authed(h.requirePerm(permCreatorManage, h.adminCreatorRuleUpdate)))
	del("/v1/admin/creator/rules/{id}", loginLimit, h.authed(h.requirePerm(permCreatorManage, h.adminCreatorRuleDelete)))
	get("/v1/admin/creator/rewards", readLimit, h.authed(h.requireAnyPerm(creatorRead, h.adminCreatorRewards)))
	get("/v1/admin/creator/users/{id}", readLimit, h.authed(h.requireAnyPerm(creatorRead, h.adminCreatorUser)))
	get("/v1/admin/creator/gifts", readLimit, h.authed(h.requireAnyPerm(creatorRead, h.adminCreatorGifts)))
	get("/v1/admin/settings/creator", readLimit, h.authed(h.requireAnyPerm([]string{permCreatorManage, "admin.manage_settings"}, h.adminCreatorSettingsGet)))
	put("/v1/admin/settings/creator", loginLimit, h.authed(h.requireAnyPerm([]string{permCreatorManage, "admin.manage_settings"}, h.adminCreatorSettingsPut)))

	// Admin: exchange — its own console section, separate from transfers.
	exchangeRead := []string{permExchangeManage, permExchangeView}
	get("/v1/admin/exchanges", readLimit, h.authed(h.requireAnyPerm(exchangeRead, h.adminExchanges)))
	get("/v1/admin/settings/exchange", readLimit, h.authed(h.requireAnyPerm([]string{permExchangeManage, "admin.manage_settings"}, h.adminExchangeSettingsGet)))
	put("/v1/admin/settings/exchange", loginLimit, h.authed(h.requireAnyPerm([]string{permExchangeManage, "admin.manage_settings"}, h.adminExchangeSettingsPut)))

	// Admin: legacy role import (previous app's role holders, matched by
	// email). Temporary console; same reach as assigning roles platform-wide.
	get("/v1/admin/legacy-roles", readLimit, h.authed(h.requireAnyPerm(legacyRolesPerms, h.adminLegacyRoles)))
	put("/v1/admin/legacy-roles/enabled", loginLimit, h.authed(h.requireAnyPerm(legacyRolesPerms, h.adminLegacyRolesEnabled)))
	put("/v1/admin/legacy-roles/map", loginLimit, h.authed(h.requireAnyPerm(legacyRolesPerms, h.adminLegacyRolesMap)))
	post("/v1/admin/legacy-roles/run", loginLimit, h.authed(h.requireAnyPerm(legacyRolesPerms, h.adminLegacyRolesRun)))
	get("/v1/admin/legacy-roles/revert", readLimit, h.authed(h.requireAnyPerm(legacyRolesPerms, h.adminLegacyRolesRevertPreview)))
	post("/v1/admin/legacy-roles/revert", loginLimit, h.authed(h.requireAnyPerm(legacyRolesPerms, h.adminLegacyRolesRevert)))
	get("/v1/admin/legacy-roles/claims", readLimit, h.authed(h.requireAnyPerm(legacyRolesPerms, h.adminLegacyRolesClaims)))
	post("/v1/admin/legacy-roles/claims/{id}/retry", loginLimit, h.authed(h.requireAnyPerm(legacyRolesPerms, h.adminLegacyRolesRetry)))
	post("/v1/admin/legacy-roles/claims/{id}/skip", loginLimit, h.authed(h.requireAnyPerm(legacyRolesPerms, h.adminLegacyRolesSkip)))
	// Old wallets (coins -> coins, beans -> diamonds): same console, own
	// switch, and the ledger permission on top since it moves balances.
	legacyBalancePerms := []string{"finance.adjust_wallet", "admin.manage_settings"}
	put("/v1/admin/legacy-roles/balances/enabled", loginLimit, h.authed(h.requireAnyPerm(legacyBalancePerms, h.adminLegacyBalancesEnabled)))
	get("/v1/admin/legacy-roles/balances", readLimit, h.authed(h.requireAnyPerm(legacyRolesPerms, h.adminLegacyBalances)))
	post("/v1/admin/legacy-roles/balances/run", loginLimit, h.authed(h.requireAnyPerm(legacyBalancePerms, h.adminLegacyBalancesRun)))
	post("/v1/admin/legacy-roles/balances/revert", loginLimit, h.authed(h.requireAnyPerm(legacyBalancePerms, h.adminLegacyBalancesRevert)))
	post("/v1/admin/legacy-roles/balances/{id}/skip", loginLimit, h.authed(h.requireAnyPerm(legacyRolesPerms, h.adminLegacyBalanceSkip)))
	post("/v1/admin/legacy-roles/balances/{id}/retry", loginLimit, h.authed(h.requireAnyPerm(legacyRolesPerms, h.adminLegacyBalanceRetry)))

	// Admin: any account's statement — the same shape the owner sees, so an
	// auditor can answer "where did these coins come from / go" per entry.
	get("/v1/admin/users/{id}/transactions", readLimit, h.authed(h.requirePerm(permLedger, h.adminUserTransactions)))
	get("/v1/admin/users/{id}/transactions/entries", readLimit, h.authed(h.requirePerm(permLedger, h.adminUserTransactionEntries)))
	get("/v1/admin/users/{id}/transactions/gifts", readLimit, h.authed(h.requirePerm(permLedger, h.adminUserTransactionGifts)))
	get("/v1/admin/users/{id}/transactions/gifts/{other}", readLimit, h.authed(h.requirePerm(permLedger, h.adminUserTransactionGiftsWith)))
	get("/v1/admin/users/{id}/transactions/store", readLimit, h.authed(h.requirePerm(permLedger, h.adminUserTransactionStore)))

	// Admin: banners (nested categories + images for splash / promo)
	get("/v1/admin/banner-categories", readLimit, h.authed(h.requirePerm("finance.manage_banners", h.bannerCategoriesList)))
	post("/v1/admin/banner-categories", loginLimit, h.authed(h.requirePerm("finance.manage_banners", h.bannerCategoryCreate)))
	patch("/v1/admin/banner-categories/{id}", loginLimit, h.authed(h.requirePerm("finance.manage_banners", h.bannerCategoryUpdate)))
	del("/v1/admin/banner-categories/{id}", loginLimit, h.authed(h.requirePerm("finance.manage_banners", h.bannerCategoryDelete)))
	put("/v1/admin/banners/upload", partLimit, h.authed(h.requirePerm("finance.manage_banners", h.bannerUpload)))

	// Admin: help centre (articles + support tickets).
	get("/v1/admin/help/articles", readLimit, h.authed(h.requirePerm("admin.manage_help", h.adminHelpArticlesList)))
	post("/v1/admin/help/articles", loginLimit, h.authed(h.requirePerm("admin.manage_help", h.adminHelpArticleCreate)))
	patch("/v1/admin/help/articles/{id}", loginLimit, h.authed(h.requirePerm("admin.manage_help", h.adminHelpArticleUpdate)))
	del("/v1/admin/help/articles/{id}", loginLimit, h.authed(h.requirePerm("admin.manage_help", h.adminHelpArticleDelete)))
	get("/v1/admin/support/tickets", readLimit, h.authed(h.requirePerm("admin.manage_help", h.adminSupportTicketsList)))
	get("/v1/admin/support/tickets/{id}", readLimit, h.authed(h.requirePerm("admin.manage_help", h.supportTicketGet)))
	patch("/v1/admin/support/tickets/{id}/status", loginLimit, h.authed(h.requirePerm("admin.manage_help", h.adminSupportTicketStatus)))
	post("/v1/admin/support/tickets/{id}/replies", loginLimit, h.authed(h.requirePerm("admin.manage_help", h.adminSupportTicketReply)))

	get("/v1/admin/legal/articles", readLimit, h.authed(h.requirePerm("admin.manage_help", h.adminLegalArticlesList)))
	post("/v1/admin/legal/articles", loginLimit, h.authed(h.requirePerm("admin.manage_help", h.adminLegalArticleCreate)))
	patch("/v1/admin/legal/articles/{id}", loginLimit, h.authed(h.requirePerm("admin.manage_help", h.adminLegalArticleUpdate)))
	del("/v1/admin/legal/articles/{id}", loginLimit, h.authed(h.requirePerm("admin.manage_help", h.adminLegalArticleDelete)))

	// App settings: branding + FCM service-account JSON (dashboard-editable).
	get("/v1/admin/settings", readLimit, h.authed(h.requirePerm("admin.manage_settings", h.adminBrandingGet)))
	put("/v1/admin/settings", loginLimit, h.authed(h.requirePerm("admin.manage_settings", h.adminBrandingPut)))
	put("/v1/admin/settings/branding/upload", partLimit, h.authed(h.requirePerm("admin.manage_settings", h.adminBrandUpload)))
	get("/v1/admin/settings/push/fcm", readLimit, h.authed(h.requirePerm("admin.manage_settings", h.adminFCMGet)))
	put("/v1/admin/settings/push/fcm", loginLimit, h.authed(h.requirePerm("admin.manage_settings", h.adminFCMPut)))
	del("/v1/admin/settings/push/fcm", loginLimit, h.authed(h.requirePerm("admin.manage_settings", h.adminFCMDelete)))
	get("/v1/admin/settings/firebase/web", readLimit, h.authed(h.requirePerm("admin.manage_settings", h.adminFirebaseWebGet)))
	put("/v1/admin/settings/firebase/web", loginLimit, h.authed(h.requirePerm("admin.manage_settings", h.adminFirebaseWebPut)))
	del("/v1/admin/settings/firebase/web", loginLimit, h.authed(h.requirePerm("admin.manage_settings", h.adminFirebaseWebDelete)))
	post("/v1/admin/settings/firebase/test", loginLimit, h.authed(h.requirePerm("admin.manage_settings", h.adminFirebaseTest)))
	// Accounting day for live time: timezone, day start, week start.
	get("/v1/admin/settings/live-time", readLimit, h.authed(h.requirePerm("admin.manage_settings", h.adminLiveTimeSettingsGet)))
	put("/v1/admin/settings/live-time", loginLimit, h.authed(h.requirePerm("admin.manage_settings", h.adminLiveTimeSettingsPut)))
	get("/v1/admin/settings/live-rooms", readLimit, h.authed(h.requirePerm("admin.manage_settings", h.adminLiveRoomSettingsGet)))
	put("/v1/admin/settings/live-rooms", loginLimit, h.authed(h.requirePerm("admin.manage_settings", h.adminLiveRoomSettingsPut)))
	get("/v1/admin/push/jobs", readLimit, h.authed(h.requirePerm("admin.send_push", h.adminPushJobsList)))
	get("/v1/admin/push/types", readLimit, h.authed(h.requirePerm("admin.send_push", h.adminPushTypes)))
	get("/v1/admin/push/stats", readLimit, h.authed(h.requirePerm("admin.send_push", h.adminPushStats)))
	post("/v1/admin/push/jobs/preview", loginLimit, h.authed(h.requirePerm("admin.send_push", h.adminPushPreview)))
	post("/v1/admin/push/jobs", loginLimit, h.authed(h.requirePerm("admin.send_push", h.adminPushCreate)))
	get("/v1/admin/push/jobs/{id}", readLimit, h.authed(h.requirePerm("admin.send_push", h.adminPushJobGet)))
	get("/v1/admin/push/jobs/{id}/recipients", readLimit, h.authed(h.requirePerm("admin.send_push", h.adminPushRecipients)))

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	// Catch-all so an unmatched path answers in the same envelope as everything
	// else. Without it the mux replies with Go's bare "404 page not found"
	// text, which the client's single decoder cannot parse — it would surface
	// as "the server sent something unexpected" instead of "wrong URL".
	mux.HandleFunc("/", h.fallback)

	return logMiddleware(mux)
}

func (h *handlers) fallback(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		httpx.WriteJSON(w, http.StatusOK, "identity service", map[string]any{
			"service": "identity",
			"health":  "/healthz",
			"config":  "/v1/config",
		})
		return
	}
	httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "That endpoint does not exist."))
}

// ─── authentication middleware ───────────────────────────────────────────────

// principal is the verified caller plus its resolved authority.
type principal struct {
	UserID   int64
	DeviceID int64
	Grants   *authz.Grants
}

type authedHandler func(w http.ResponseWriter, r *http.Request, p principal)

// authed verifies the bearer token locally (no database round trip — the
// token is signed and self-describing) and resolves the caller's permissions
// from the cached engine.
func (h *handlers) authed(next authedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := httpx.Bearer(r)
		if !ok {
			httpx.WriteError(w, httpx.E(http.StatusUnauthorized, "unauthorized", "Sign in required."))
			return
		}
		claims, err := h.svc.VerifyAccess(token)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		grants, err := h.svc.Grants().For(r.Context(), claims.UserID)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		// Session cutoff: a password change/reset stamps an instant before which
		// every access token is void, except the one device that made the change.
		// Verified at the edge from the cached grants (no extra query).
		if va := grants.SessionsValidAfter; !va.IsZero() &&
			claims.IssuedAt.Before(va) && claims.DeviceID != grants.SessionsValidExceptDevice {
			httpx.WriteError(w, httpx.E(http.StatusUnauthorized, "session_ended",
				"You were signed out because the account password changed. Please sign in again."))
			return
		}
		next(w, r, principal{UserID: claims.UserID, DeviceID: claims.DeviceID, Grants: grants})
	}
}

// requirePerm gates a handler on a global permission. Scoped checks (this
// agency, this live room) happen inside the handler, where the scope id is
// known.
func (h *handlers) requirePerm(slug string, next authedHandler) authedHandler {
	return func(w http.ResponseWriter, r *http.Request, p principal) {
		if !p.Grants.CanSlug(slug, store.ScopeGlobal, 0) {
			httpx.WriteError(w, httpx.E(http.StatusForbidden, "forbidden",
				"You do not have permission to do that."))
			return
		}
		next(w, r, p)
	}
}

// requireAnyPerm allows the request when the principal has at least one slug.
func (h *handlers) requireAnyPerm(slugs []string, next authedHandler) authedHandler {
	return func(w http.ResponseWriter, r *http.Request, p principal) {
		for _, slug := range slugs {
			if p.Grants.CanSlug(slug, store.ScopeGlobal, 0) {
				next(w, r, p)
				return
			}
		}
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "forbidden",
			"You do not have permission to do that."))
	}
}

// ─── shared DTOs ─────────────────────────────────────────────────────────────

type deviceDTO struct {
	Key      string `json:"key"`
	Platform string `json:"platform"` // android | ios | web
	Model    string `json:"model"`
}

func (d deviceDTO) toInfo() auth.DeviceInfo {
	platform := store.PlatformUnknown
	switch strings.ToLower(d.Platform) {
	case "android":
		platform = store.PlatformAndroid
	case "ios":
		platform = store.PlatformIOS
	case "web":
		platform = store.PlatformWeb
	}
	return auth.DeviceInfo{Key: d.Key, Platform: platform, Model: d.Model}
}

func logMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		slog.Info("http",
			"method", r.Method,
			"path", r.URL.Path,
			"ms", time.Since(start).Milliseconds(),
		)
	})
}

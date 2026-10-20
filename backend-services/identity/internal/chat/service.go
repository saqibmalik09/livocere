// Package chat is one-to-one messaging: conversations, messages, receipts,
// reactions, presence, disappearing messages and the safety switches (block,
// report) around them.
//
// Shape of the system:
//   - Writes are HTTP (send, ack, react …) and each answers with the canonical
//     row, so the sender's optimistic bubble is replaced by truth in one hop.
//   - Reads fan out over the per-user realtime stream ([live.Hub] user topics):
//     a message is published to every member's topic, so every device of every
//     participant repaints from one event — inbox row, thread, badge.
//   - Every message carries a per-conversation `seq`. A device that reconnects
//     asks for "after_seq = the last I saw" and gets exactly what it missed.
//   - Presence is derived from open streams, not stored per heartbeat; only the
//     last-seen timestamp is written, when the last device leaves.
package chat

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"xani.dev/identity/internal/blob"
	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/media"
	"xani.dev/identity/internal/paidcontact"
	"xani.dev/identity/internal/push"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Event kinds on the user stream.
const (
	// KindMessage is a new, edited or unsent message (full MessageView).
	KindMessage = "chat_message"
	// KindReceipt is one member's delivered/read markers moving.
	KindReceipt = "chat_receipt"
	// KindReaction is one person's reaction on one message set or cleared.
	KindReaction = "chat_reaction"
	// KindTyping is ephemeral: the other side is typing (or stopped).
	KindTyping = "chat_typing"
	// KindPresence is a peer going online / offline.
	KindPresence = "chat_presence"
	// KindConversation is a conversation's settings changing (vanish rule,
	// pin, mute …), carrying the recipient's view of it.
	KindConversation = "chat_conversation"
	// KindGone is a chat leaving the recipient's list (deleted for me).
	KindGone = "chat_gone"
)

// Limits are the message-size rules. Reported in /v1/config.
type Limits struct {
	MaxBody       int   // runes
	MaxMediaBytes int64 // one attachment
	MaxImageBytes int64
}

// DefaultLimits is the shipped configuration.
var DefaultLimits = Limits{
	MaxBody:       4000,
	MaxMediaBytes: 100 << 20,
	MaxImageBytes: 25 << 20,
}

// Deps wires the service.
type Deps struct {
	Store  *store.Store
	Blob   blob.Store
	Hub    *live.Hub
	IDs    func() int64
	Tools  media.Tools // for picture re-encoding; may be unavailable
	Work   string
	Limits Limits
	Push   *push.Dispatcher // optional
	// Paid, when set, prices and charges messages between two people inside
	// the send transaction (paid chat & calls). nil = every message is free.
	Paid *paidcontact.Service
}

// Service is the chat use-case layer.
type Service struct {
	st       *store.Store
	blob     blob.Store
	hub      *live.Hub
	ids      func() int64
	limits   Limits
	media    *attachments
	presence *presence
	push     *push.Dispatcher
	paid     *paidcontact.Service
}

// New builds the service.
func New(d Deps) *Service {
	if d.Limits.MaxBody == 0 {
		d.Limits = DefaultLimits
	}
	s := &Service{st: d.Store, blob: d.Blob, hub: d.Hub, ids: d.IDs, limits: d.Limits, push: d.Push, paid: d.Paid}
	s.media = newAttachments(d.Blob, d.Tools, d.Work, d.Limits)
	s.presence = newPresence(s)
	return s
}

// Limits exposes the active rules.
func (s *Service) Limits() Limits { return s.limits }

// Start runs the background loops (disappearing-message sweep) until ctx ends.
func (s *Service) Start(ctx context.Context) {
	go s.sweep(ctx)
}

// ─── views ───────────────────────────────────────────────────────────────────

// PeerView is the other person as the inbox row and thread header show them.
type PeerView struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	AvatarURL string `json:"avatar_url,omitempty"`
	Verified  bool   `json:"verified"`
	// Status is their "what's on your mind", shown under the name in the
	// thread so the header reads like their profile does.
	Status string `json:"status,omitempty"`
	// Online is whether any of their devices holds a stream right now.
	Online bool `json:"online"`
	// LastSeenAt is when their last device left; empty while online or never.
	LastSeenAt string `json:"last_seen_at,omitempty"`
	// Blocked is true when the caller has blocked this person.
	Blocked bool `json:"blocked"`
}

// ConversationView is one inbox row / thread header for the caller.
type ConversationView struct {
	ID      string   `json:"id"`
	Peer    PeerView `json:"peer"`
	LastSeq int64    `json:"last_seq"`
	// Unread is what the caller has not read (never negative).
	Unread int64 `json:"unread"`
	// ReadSeq / DeliveredSeq are the caller's own markers.
	ReadSeq      int64 `json:"read_seq"`
	DeliveredSeq int64 `json:"delivered_seq"`
	// Peer* are the other side's markers: what turns the caller's ticks.
	PeerReadSeq      int64  `json:"peer_read_seq"`
	PeerReadAt       string `json:"peer_read_at,omitempty"`
	PeerDeliveredSeq int64  `json:"peer_delivered_seq"`
	PeerDeliveredAt  string `json:"peer_delivered_at,omitempty"`
	Pinned           bool   `json:"pinned"`
	Muted            bool   `json:"muted"`
	Archived         bool   `json:"archived"`
	// VanishSeconds: 0 off · -1 after seen · n seconds after send.
	VanishSeconds int32        `json:"vanish_seconds"`
	Last          *MessageView `json:"last,omitempty"`
	SortAt        string       `json:"sort_at"`
	// Paid is the price card for this chat (what the caller pays the peer /
	// earns from them), present only on open/get when paid contact applies.
	Paid *paidcontact.Quote `json:"paid,omitempty"`
}

// ReactionView is one person's reaction.
type ReactionView struct {
	UserID string `json:"user_id"`
	Emoji  string `json:"emoji"`
}

// MessageView is one message on the wire.
type MessageView struct {
	ID             string `json:"id"`
	ConversationID string `json:"conversation_id"`
	Seq            int64  `json:"seq"`
	SenderID       string `json:"sender_id"`
	Kind           string `json:"kind"`
	Body           string `json:"body"`
	// MediaKey is relative; the client puts media_base_url in front.
	MediaKey   string         `json:"media_key,omitempty"`
	MediaMime  string         `json:"media_mime,omitempty"`
	MediaBytes int64          `json:"media_bytes,omitempty"`
	MediaName  string         `json:"media_name,omitempty"`
	MediaMs    int32          `json:"media_ms,omitempty"`
	ReplyTo    string         `json:"reply_to,omitempty"`
	ClientID   string         `json:"client_id"`
	CreatedAt  string         `json:"created_at"`
	Edited     bool           `json:"edited"`
	Deleted    bool           `json:"deleted"`
	ExpiresAt  string         `json:"expires_at,omitempty"`
	Reactions  []ReactionView `json:"reactions"`
}

// ReceiptView is one member's markers after an ack.
type ReceiptView struct {
	ConversationID string `json:"conversation_id"`
	UserID         string `json:"user_id"`
	DeliveredSeq   int64  `json:"delivered_seq"`
	ReadSeq        int64  `json:"read_seq"`
	At             string `json:"at"`
}

// ReactionEvent is a reaction set (Emoji non-empty) or cleared.
type ReactionEvent struct {
	ConversationID string `json:"conversation_id"`
	MessageID      string `json:"message_id"`
	UserID         string `json:"user_id"`
	Emoji          string `json:"emoji"`
}

// TypingEvent is ephemeral.
type TypingEvent struct {
	ConversationID string `json:"conversation_id"`
	UserID         string `json:"user_id"`
	Typing         bool   `json:"typing"`
}

// PresenceEvent is a peer coming or going.
type PresenceEvent struct {
	UserID     string `json:"user_id"`
	Online     bool   `json:"online"`
	LastSeenAt string `json:"last_seen_at,omitempty"`
}

var kindNames = map[int16]string{
	store.MsgText: "text", store.MsgImage: "image", store.MsgVideo: "video", store.MsgVoice: "voice",
	store.MsgContact: "contact", store.MsgLocation: "location", store.MsgDocument: "document",
	store.MsgPoll: "poll", store.MsgEvent: "event", store.MsgSystem: "system",
}

var kindCodes = func() map[string]int16 {
	m := make(map[string]int16, len(kindNames))
	for k, v := range kindNames {
		m[v] = k
	}
	return m
}()

func id64(v int64) string { return strconv.FormatInt(v, 10) }

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func stampPtr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return stamp(*t)
}

func messageView(m store.Message, reactions []store.Reaction) MessageView {
	v := MessageView{
		ID: id64(m.ID), ConversationID: id64(m.ConversationID), Seq: m.Seq, SenderID: id64(m.SenderID),
		Kind: kindNames[m.Kind], Body: m.Body,
		MediaKey: m.MediaKey, MediaMime: m.MediaMime, MediaBytes: m.MediaBytes, MediaName: m.MediaName, MediaMs: m.MediaMs,
		ClientID: m.ClientID, CreatedAt: stamp(m.CreatedAt),
		Edited: m.EditedAt != nil, Deleted: m.DeletedAt != nil, ExpiresAt: stampPtr(m.ExpiresAt),
		Reactions: make([]ReactionView, 0, len(reactions)),
	}
	if m.ReplyTo != 0 {
		v.ReplyTo = id64(m.ReplyTo)
	}
	for _, r := range reactions {
		v.Reactions = append(v.Reactions, ReactionView{UserID: id64(r.UserID), Emoji: r.Emoji})
	}
	return v
}

// ─── conversations ───────────────────────────────────────────────────────────

// Open returns the caller's chat with `other`, creating it on first contact.
// Blocked in either direction refuses: the person must not be able to open a
// door the other side closed.
func (s *Service) Open(ctx context.Context, userID, other int64) (ConversationView, error) {
	if other <= 0 || other == userID {
		return ConversationView{}, httpx.E(http.StatusUnprocessableEntity, "invalid_user", "You cannot message that account.")
	}
	if _, err := s.st.GetUserByID(ctx, other); err != nil {
		return ConversationView{}, mapErr(err)
	}
	blocked, err := s.st.Blocked(ctx, userID, other)
	if err != nil {
		return ConversationView{}, mapErr(err)
	}
	if blocked {
		return ConversationView{}, httpx.E(http.StatusForbidden, "blocked", "You cannot message this account.")
	}
	conv, _, err := s.st.DirectConversation(ctx, userID, other, s.ids())
	if err != nil {
		return ConversationView{}, mapErr(err)
	}
	views, err := s.views(ctx, userID, []store.Conversation{conv})
	if err != nil {
		return ConversationView{}, err
	}
	s.attachQuote(ctx, userID, conv, &views[0])
	return views[0], nil
}

// Get is one chat as the caller sees it.
func (s *Service) Get(ctx context.Context, userID, convID int64) (ConversationView, error) {
	conv, err := s.st.GetConversation(ctx, userID, convID)
	if err != nil {
		return ConversationView{}, mapErr(err)
	}
	views, err := s.views(ctx, userID, []store.Conversation{conv})
	if err != nil {
		return ConversationView{}, err
	}
	s.attachQuote(ctx, userID, conv, &views[0])
	return views[0], nil
}

// attachQuote adds the paid-contact price card to a thread view. Best
// effort: a pricing hiccup never hides the chat itself.
func (s *Service) attachQuote(ctx context.Context, userID int64, conv store.Conversation, v *ConversationView) {
	if s.paid == nil || conv.PeerID == 0 || !s.paid.Enabled() {
		return
	}
	q, err := s.paid.QuoteFor(ctx, userID, conv.PeerID, conv.ID)
	if err != nil {
		slog.Warn("chat: paid quote", "err", err)
		return
	}
	v.Paid = q
}

// Inbox pages the caller's chats, most recent activity first. The cursor is
// the sort_at of the last row.
func (s *Service) Inbox(ctx context.Context, userID int64, cursor string, limit int) ([]ConversationView, string, error) {
	var before time.Time
	if cursor != "" {
		t, err := time.Parse(time.RFC3339Nano, cursor)
		if err != nil {
			return nil, "", httpx.E(http.StatusBadRequest, "invalid_cursor", "That cursor is not valid.")
		}
		before = t
	}
	convs, err := s.st.ListConversations(ctx, userID, before, limit)
	if err != nil {
		return nil, "", mapErr(err)
	}
	views, err := s.views(ctx, userID, convs)
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(convs) == limit && limit > 0 {
		next = stamp(convs[len(convs)-1].SortAt)
	}
	return views, next, nil
}

// views paints a page of conversations in four batched reads: peers, their
// last-seen, my blocks, and each chat's last message.
func (s *Service) views(ctx context.Context, userID int64, convs []store.Conversation) ([]ConversationView, error) {
	if len(convs) == 0 {
		return []ConversationView{}, nil
	}
	peerIDs := make([]int64, 0, len(convs))
	convIDs := make([]int64, 0, len(convs))
	for _, c := range convs {
		convIDs = append(convIDs, c.ID)
		if c.PeerID != 0 {
			peerIDs = append(peerIDs, c.PeerID)
		}
	}
	authors, err := s.st.AuthorsByIDs(ctx, peerIDs)
	if err != nil {
		return nil, mapErr(err)
	}
	seen, err := s.st.LastSeenByIDs(ctx, peerIDs)
	if err != nil {
		return nil, mapErr(err)
	}
	blocks, err := s.st.BlocksBy(ctx, userID, peerIDs)
	if err != nil {
		return nil, mapErr(err)
	}
	lasts, err := s.st.LastMessages(ctx, userID, convIDs)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]ConversationView, 0, len(convs))
	for _, c := range convs {
		v := s.view(c, userID)
		if a, ok := authors[c.PeerID]; ok {
			v.Peer.Username, v.Peer.FullName, v.Peer.AvatarURL, v.Peer.Verified = a.Username, a.FullName, a.AvatarURL, a.Verified
			v.Peer.Status = a.Status
		}
		v.Peer.Online = s.presence.online(c.PeerID)
		if !v.Peer.Online {
			if t, ok := seen[c.PeerID]; ok {
				v.Peer.LastSeenAt = stamp(t)
			}
		}
		v.Peer.Blocked = blocks[c.PeerID]
		if m, ok := lasts[c.ID]; ok {
			mv := messageView(m, nil)
			v.Last = &mv
		}
		out = append(out, v)
	}
	return out, nil
}

func (s *Service) view(c store.Conversation, userID int64) ConversationView {
	unread := c.LastSeq - max(c.ReadSeq, c.ClearedSeq)
	if unread < 0 {
		unread = 0
	}
	return ConversationView{
		ID: id64(c.ID), Peer: PeerView{ID: id64(c.PeerID)}, LastSeq: c.LastSeq, Unread: unread,
		ReadSeq: c.ReadSeq, DeliveredSeq: c.DeliveredSeq,
		PeerReadSeq: c.PeerReadSeq, PeerReadAt: stampPtr(c.PeerReadAt),
		PeerDeliveredSeq: c.PeerDeliveredSeq, PeerDeliveredAt: stampPtr(c.PeerDeliveredAt),
		Pinned: c.Pinned, Muted: c.Muted, Archived: c.Archived, VanishSeconds: c.VanishSeconds,
		SortAt: stamp(c.SortAt),
	}
}

// SettingsInput is the per-chat switches. Nil leaves a field alone.
type SettingsInput struct {
	Pinned        *bool
	Muted         *bool
	Archived      *bool
	VanishSeconds *int32
}

// allowedVanish are the disappearing timers the UI offers.
var allowedVanish = map[int32]bool{0: true, store.VanishAfterSeen: true, 24 * 3600: true, 7 * 24 * 3600: true}

// SetSettings writes pin/mute/archive for the caller and, when present, the
// shared disappearing rule for everyone. Every affected member's devices get
// their own view of the chat.
func (s *Service) SetSettings(ctx context.Context, userID, convID int64, in SettingsInput) (ConversationView, error) {
	if in.Pinned != nil || in.Muted != nil || in.Archived != nil {
		if err := s.st.SetMemberSettings(ctx, userID, convID, store.MemberSettings{
			Pinned: in.Pinned, Muted: in.Muted, Archived: in.Archived,
		}); err != nil {
			return ConversationView{}, mapErr(err)
		}
	}
	shared := false
	if in.VanishSeconds != nil {
		if !allowedVanish[*in.VanishSeconds] {
			return ConversationView{}, httpx.E(http.StatusUnprocessableEntity, "invalid_timer", "That timer is not available.")
		}
		if err := s.st.SetVanish(ctx, userID, convID, *in.VanishSeconds); err != nil {
			return ConversationView{}, mapErr(err)
		}
		shared = true
	}
	view, err := s.Get(ctx, userID, convID)
	if err != nil {
		return ConversationView{}, err
	}
	if shared {
		s.publishConversation(ctx, convID, 0)
	} else {
		s.hub.Publish(userID, live.Event{Kind: KindConversation, Rev: time.Now().UnixMilli(), Data: view})
	}
	return view, nil
}

// Clear hides everything so far from the caller only ("clear chat").
func (s *Service) Clear(ctx context.Context, userID, convID int64) (ConversationView, error) {
	if err := s.st.ClearConversation(ctx, userID, convID, false); err != nil {
		return ConversationView{}, mapErr(err)
	}
	view, err := s.Get(ctx, userID, convID)
	if err != nil {
		return ConversationView{}, err
	}
	s.hub.Publish(userID, live.Event{Kind: KindConversation, Rev: time.Now().UnixMilli(), Data: view})
	return view, nil
}

// Delete removes the chat from the caller's list ("delete chat"). It comes
// back, empty, the next time either side writes.
func (s *Service) Delete(ctx context.Context, userID, convID int64) error {
	if err := s.st.ClearConversation(ctx, userID, convID, true); err != nil {
		return mapErr(err)
	}
	s.hub.Publish(userID, live.Event{Kind: KindGone, Rev: time.Now().UnixMilli(),
		Data: map[string]string{"conversation_id": id64(convID)}})
	return nil
}

// publishConversation sends each member their own view (skip `except`).
func (s *Service) publishConversation(ctx context.Context, convID, except int64) {
	members, err := s.st.MemberIDs(ctx, convID)
	if err != nil {
		return
	}
	for _, m := range members {
		if m == except {
			continue
		}
		if v, err := s.Get(ctx, m, convID); err == nil {
			s.hub.Publish(m, live.Event{Kind: KindConversation, Rev: time.Now().UnixMilli(), Data: v})
		}
	}
}

// ─── messages ────────────────────────────────────────────────────────────────

// SendInput is one message from the app. ClientID is the phone's own name for
// it; the same ClientID sent twice is one message.
type SendInput struct {
	Kind     string
	Body     string
	ReplyTo  int64
	ClientID string
	// Attachment fields are filled by the media path, never by JSON.
	MediaKey   string
	MediaMime  string
	MediaBytes int64
	MediaName  string
	MediaMs    int32
}

// SendResult is the ack: the canonical message plus the sender's inbox row.
type SendResult struct {
	Message      MessageView      `json:"message"`
	Conversation ConversationView `json:"conversation"`
	// Paid is what this send cost the sender (paid chat), when anything did.
	Paid *paidcontact.ChargeEvent `json:"paid,omitempty"`
}

// chargeHook prices the message for the sender inside the send transaction.
// Free (no rule, free role, group chat) costs no query beyond the cached
// role lookups; a priced message writes its charge with the message row.
func (s *Service) chargeHook(userID, convID, msgID int64, clientID string, out *paidcontact.ChargeResult) func(context.Context, store.DB, int64) error {
	if s.paid == nil || !s.paid.Enabled() {
		return nil
	}
	return func(ctx context.Context, db store.DB, peerID int64) error {
		if peerID == 0 {
			return nil
		}
		price, err := s.paid.Resolve(ctx, userID, peerID, paidcontact.ChannelMessage)
		if err != nil {
			return err
		}
		if price.Free() {
			return nil
		}
		if price.Unit == "conversation" {
			unlocked, err := s.st.PaidConversationUnlocked(ctx, db, convID, userID)
			if err != nil {
				return err
			}
			if unlocked {
				return nil
			}
		}
		res, err := s.paid.ChargeTx(ctx, db, paidcontact.ChargeInput{
			Channel: paidcontact.ChannelMessage, ConversationID: convID, MessageID: msgID,
			PayerID: userID, EarnerID: peerID, Price: price,
			IdemKey: "msg:" + id64(convID) + ":" + id64(userID) + ":" + clientID,
		})
		if err != nil {
			return err
		}
		*out = res
		return nil
	}
}

// Send appends a message and publishes it to every member.
func (s *Service) Send(ctx context.Context, userID, convID int64, in SendInput) (SendResult, error) {
	kind, ok := kindCodes[strings.ToLower(strings.TrimSpace(in.Kind))]
	if in.Kind == "" {
		kind, ok = store.MsgText, true
	}
	if !ok || kind == store.MsgSystem {
		return SendResult{}, httpx.E(http.StatusUnprocessableEntity, "invalid_kind", "That message type is not supported.")
	}
	in.ClientID = strings.TrimSpace(in.ClientID)
	if in.ClientID == "" || len(in.ClientID) > 64 {
		return SendResult{}, httpx.E(http.StatusUnprocessableEntity, "invalid_client_id", "Each message needs a client id.")
	}
	body := strings.TrimSpace(in.Body)
	if utf8.RuneCountInString(body) > s.limits.MaxBody {
		return SendResult{}, httpx.E(http.StatusUnprocessableEntity, "message_too_long",
			"Messages can be up to "+strconv.Itoa(s.limits.MaxBody)+" characters.")
	}
	if body == "" && in.MediaKey == "" {
		return SendResult{}, httpx.E(http.StatusUnprocessableEntity, "empty_message", "There is nothing to send.")
	}
	msgID := s.ids()
	var charge paidcontact.ChargeResult
	m, conv, dup, err := s.st.SendMessage(ctx, convID, store.NewMessage{
		ID: msgID, SenderID: userID, Kind: kind, Body: body,
		MediaKey: in.MediaKey, MediaMime: in.MediaMime, MediaBytes: in.MediaBytes, MediaName: in.MediaName, MediaMs: in.MediaMs,
		ReplyTo: in.ReplyTo, ClientID: in.ClientID,
		BeforeInsert: s.chargeHook(userID, convID, msgID, in.ClientID, &charge),
	})
	if err != nil {
		return SendResult{}, mapErr(err)
	}
	mv := messageView(m, nil)
	views, err := s.views(ctx, userID, []store.Conversation{conv})
	if err != nil {
		return SendResult{}, err
	}
	out := SendResult{Message: mv, Conversation: views[0]}
	if !dup {
		s.fanout(ctx, convID, live.Event{Kind: KindMessage, Rev: m.Seq, Data: mv})
		go s.pushMessage(m)
		if charge.Applied {
			s.paid.Publish(ctx, charge)
			ev := paidcontact.ChargeEventFor(charge.Charge, "paid")
			out.Paid = &ev
		}
	}
	return out, nil
}

// pushMessage wakes the other members' devices. Off the request path; the
// conversation tag makes a burst collapse into one row per chat.
func (s *Service) pushMessage(m store.Message) {
	if s.push == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	members, err := s.st.MemberIDs(ctx, m.ConversationID)
	if err != nil {
		slog.Warn("chat push: members", "err", err)
		return
	}
	to := make([]int64, 0, len(members))
	for _, id := range members {
		if id != m.SenderID {
			to = append(to, id)
		}
	}
	if len(to) == 0 {
		return
	}
	title := "New message"
	if authors, err := s.st.AuthorsByIDs(ctx, []int64{m.SenderID}); err == nil {
		if a, ok := authors[m.SenderID]; ok {
			if a.FullName != "" {
				title = a.FullName
			} else if a.Username != "" {
				title = "@" + a.Username
			}
		}
	}
	conv := strconv.FormatInt(m.ConversationID, 10)
	s.push.Notify(ctx, to, push.Note{
		Category: push.CatMessages, Title: title, Body: messagePreview(m), Dest: "conversation",
		Params: map[string]string{"conv_id": conv, "peer_id": strconv.FormatInt(m.SenderID, 10)},
		Tag:    "c" + conv,
	})
}

func messagePreview(m store.Message) string {
	switch m.Kind {
	case store.MsgImage:
		return "📷 Photo"
	case store.MsgVideo:
		return "🎥 Video"
	case store.MsgVoice:
		return "🎤 Voice message"
	case store.MsgDocument:
		return "📄 Document"
	case store.MsgContact:
		return "Contact"
	case store.MsgLocation:
		return "📍 Location"
	case store.MsgPoll:
		return "📊 Poll"
	case store.MsgEvent:
		return "Event"
	case store.MsgSystem:
		if strings.HasPrefix(m.Body, "#call\n") || strings.HasPrefix(m.Body, "#call\r\n") {
			return callMessagePreview(m.Body)
		}
		if m.Body == "" {
			return "Update"
		}
		return push.Clip(m.Body, 120)
	}
	if m.Body == "" {
		return "New message"
	}
	return push.Clip(m.Body, 120)
}

// UpsertCallMessage writes (or updates) the WhatsApp-style call row in a chat.
// client_id is stable per call so Start inserts and End edits the same bubble.
// Off the hot path: callers should invoke this from a short-lived goroutine.
func (s *Service) UpsertCallMessage(ctx context.Context, convID, callerID, callID int64, video bool, status string, durationSec int32) {
	if convID <= 0 || callerID <= 0 || callID <= 0 || status == "" {
		return
	}
	clientID := "call:" + strconv.FormatInt(callID, 10)
	body := encodeCallBody(video, status, durationSec, callID)

	existing, err := s.st.MessageByClientID(ctx, callerID, clientID)
	if err == nil {
		if existing.Body == body {
			return
		}
		m, err := s.st.EditMessage(ctx, callerID, existing.ID, body)
		if err != nil {
			slog.Warn("chat call edit", "err", err, "call_id", callID)
			return
		}
		s.fanout(ctx, convID, live.Event{Kind: KindMessage, Rev: m.Seq, Data: messageView(m, nil)})
		return
	}
	if !errors.Is(err, store.ErrNotFound) && !noRowsish(err) {
		slog.Warn("chat call lookup", "err", err, "call_id", callID)
		return
	}

	m, conv, dup, err := s.st.SendMessage(ctx, convID, store.NewMessage{
		ID: s.ids(), SenderID: callerID, Kind: store.MsgSystem, Body: body, ClientID: clientID,
	})
	if err != nil {
		slog.Warn("chat call insert", "err", err, "call_id", callID)
		return
	}
	if dup {
		// Start raced End: edit to the newer body.
		if m.Body != body {
			if edited, e := s.st.EditMessage(ctx, callerID, m.ID, body); e == nil {
				m = edited
			}
		}
	}
	_ = conv
	s.fanout(ctx, convID, live.Event{Kind: KindMessage, Rev: m.Seq, Data: messageView(m, nil)})
}

func encodeCallBody(video bool, status string, durationSec int32, callID int64) string {
	kind := "audio"
	if video {
		kind = "video"
	}
	if durationSec < 0 {
		durationSec = 0
	}
	return "#call\n" + kind + "\n" + status + "\n" + strconv.FormatInt(int64(durationSec), 10) + "\n" + strconv.FormatInt(callID, 10)
}

func callMessagePreview(body string) string {
	lines := strings.Split(body, "\n")
	if len(lines) < 3 {
		return "Call"
	}
	video := lines[1] == "video"
	status := lines[2]
	dur := int64(0)
	if len(lines) > 3 {
		dur, _ = strconv.ParseInt(strings.TrimSpace(lines[3]), 10, 64)
	}
	label := "Voice call"
	if video {
		label = "Video call"
	}
	switch status {
	case "ongoing":
		return "📞 " + label + " · Ongoing"
	case "declined":
		return "📞 Declined " + strings.ToLower(label)
	case "missed":
		return "📞 Missed " + strings.ToLower(label)
	case "cancelled":
		return "📞 Cancelled " + strings.ToLower(label)
	case "busy":
		return "📞 Busy"
	default:
		if dur > 0 {
			return "📞 " + label + " · " + formatCallDur(dur)
		}
		return "📞 " + label
	}
}

func formatCallDur(sec int64) string {
	if sec < 60 {
		return strconv.FormatInt(sec, 10) + "s"
	}
	m := sec / 60
	r := sec % 60
	pad := strconv.FormatInt(r, 10)
	if r < 10 {
		pad = "0" + pad
	}
	return strconv.FormatInt(m, 10) + ":" + pad
}

func noRowsish(err error) bool {
	return errors.Is(err, store.ErrNotFound)
}

// Messages pages a chat. before_seq walks back through history; after_seq
// (alone) is the resume read.
func (s *Service) Messages(ctx context.Context, userID, convID, beforeSeq, afterSeq int64, limit int) ([]MessageView, error) {
	rows, err := s.st.ListMessages(ctx, userID, convID, beforeSeq, afterSeq, limit)
	if err != nil {
		return nil, mapErr(err)
	}
	if len(rows) == 0 {
		// Distinguish "empty chat" from "not your chat" so the client can act.
		if _, err := s.st.GetConversation(ctx, userID, convID); err != nil {
			return nil, mapErr(err)
		}
		return []MessageView{}, nil
	}
	ids := make([]int64, len(rows))
	for i, m := range rows {
		ids[i] = m.ID
	}
	reactions, err := s.st.ReactionsByMessages(ctx, ids)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]MessageView, 0, len(rows))
	for _, m := range rows {
		out = append(out, messageView(m, reactions[m.ID]))
	}
	return out, nil
}

// Edit replaces the body of the caller's own message and tells everyone.
func (s *Service) Edit(ctx context.Context, userID, msgID int64, body string) (MessageView, error) {
	body = strings.TrimSpace(body)
	if body == "" || utf8.RuneCountInString(body) > s.limits.MaxBody {
		return MessageView{}, httpx.E(http.StatusUnprocessableEntity, "invalid_body", "That edit is not valid.")
	}
	m, err := s.st.EditMessage(ctx, userID, msgID, body)
	if err != nil {
		return MessageView{}, mapErr(err)
	}
	reactions, _ := s.st.ReactionsByMessages(ctx, []int64{m.ID})
	mv := messageView(m, reactions[m.ID])
	s.fanout(ctx, m.ConversationID, live.Event{Kind: KindMessage, Rev: m.Seq, Data: mv})
	return mv, nil
}

// Unsend removes the caller's own message for everyone.
func (s *Service) Unsend(ctx context.Context, userID, msgID int64) (MessageView, error) {
	m, err := s.st.UnsendMessage(ctx, userID, msgID)
	if err != nil {
		return MessageView{}, mapErr(err)
	}
	mv := messageView(m, nil)
	s.fanout(ctx, m.ConversationID, live.Event{Kind: KindMessage, Rev: m.Seq, Data: mv})
	return mv, nil
}

// React sets or clears (empty emoji) the caller's reaction.
func (s *Service) React(ctx context.Context, userID, msgID int64, emoji string) error {
	emoji = strings.TrimSpace(emoji)
	if utf8.RuneCountInString(emoji) > 8 {
		return httpx.E(http.StatusUnprocessableEntity, "invalid_emoji", "That reaction is not valid.")
	}
	m, err := s.st.SetMessageReaction(ctx, userID, msgID, emoji)
	if err != nil {
		return mapErr(err)
	}
	s.fanout(ctx, m.ConversationID, live.Event{Kind: KindReaction, Rev: time.Now().UnixMilli(), Data: ReactionEvent{
		ConversationID: id64(m.ConversationID), MessageID: id64(m.ID), UserID: id64(userID), Emoji: emoji,
	}})
	return nil
}

// Ack moves the caller's delivered/read markers and tells the other side, so
// their ticks change the instant the message is on screen.
func (s *Service) Ack(ctx context.Context, userID, convID, deliveredSeq, readSeq int64) (ConversationView, error) {
	if deliveredSeq < 0 || readSeq < 0 {
		return ConversationView{}, httpx.E(http.StatusUnprocessableEntity, "invalid_seq", "That sequence is not valid.")
	}
	conv, err := s.st.Ack(ctx, userID, convID, deliveredSeq, readSeq)
	if err != nil {
		return ConversationView{}, mapErr(err)
	}
	s.fanout(ctx, convID, live.Event{Kind: KindReceipt, Rev: time.Now().UnixMilli(), Data: ReceiptView{
		ConversationID: id64(convID), UserID: id64(userID),
		DeliveredSeq: conv.DeliveredSeq, ReadSeq: conv.ReadSeq, At: stamp(time.Now()),
	}})
	views, err := s.views(ctx, userID, []store.Conversation{conv})
	if err != nil {
		return ConversationView{}, err
	}
	return views[0], nil
}

// Typing is ephemeral: forwarded to the other members, never stored.
func (s *Service) Typing(ctx context.Context, userID, convID int64, on bool) error {
	members, err := s.st.MemberIDs(ctx, convID)
	if err != nil {
		return mapErr(err)
	}
	mine := false
	for _, m := range members {
		mine = mine || m == userID
	}
	if !mine {
		return httpx.E(http.StatusNotFound, "not_found", "That chat is not available.")
	}
	ev := live.Event{Kind: KindTyping, Rev: time.Now().UnixMilli(),
		Data: TypingEvent{ConversationID: id64(convID), UserID: id64(userID), Typing: on}}
	for _, m := range members {
		if m != userID {
			s.hub.Publish(m, ev)
		}
	}
	return nil
}

// fanout publishes one event to every member of a chat.
func (s *Service) fanout(ctx context.Context, convID int64, ev live.Event) {
	members, err := s.st.MemberIDs(ctx, convID)
	if err != nil {
		slog.Error("chat fanout", "err", err)
		return
	}
	for _, m := range members {
		s.hub.Publish(m, ev)
	}
}

// ─── safety ──────────────────────────────────────────────────────────────────

// Block sets or clears a block. Blocking fails their sends closed at once.
func (s *Service) Block(ctx context.Context, userID, other int64, on bool) error {
	if other <= 0 || other == userID {
		return httpx.E(http.StatusUnprocessableEntity, "invalid_user", "You cannot block that account.")
	}
	if err := s.st.SetBlock(ctx, userID, other, on); err != nil {
		return mapErr(err)
	}
	return nil
}

// Report files a report against a person, optionally about one chat/message.
func (s *Service) Report(ctx context.Context, userID, other, convID, msgID int64, reason string) error {
	if other <= 0 || other == userID {
		return httpx.E(http.StatusUnprocessableEntity, "invalid_user", "You cannot report that account.")
	}
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > 1000 {
		reason = string([]rune(reason)[:1000])
	}
	if err := s.st.Report(ctx, s.ids(), userID, other, convID, msgID, reason); err != nil {
		return mapErr(err)
	}
	return nil
}

// ─── presence hooks (called by the stream handler) ───────────────────────────

// Connected notes one more device of userID holds a stream.
func (s *Service) Connected(userID int64) { s.presence.connected(userID) }

// Online reports whether any of userID's devices holds a stream right now.
// Calls use it to say "Ringing" only when a phone can actually ring.
func (s *Service) Online(userID int64) bool { return s.presence.online(userID) }

// Disconnected notes a device left; the last one flips the person offline.
func (s *Service) Disconnected(userID int64) { s.presence.disconnected(userID) }

// ─── disappearing sweep ──────────────────────────────────────────────────────

const (
	sweepEvery = 30 * time.Second
	sweepBatch = 500
)

func (s *Service) sweep(ctx context.Context) {
	t := time.NewTicker(sweepEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			for {
				n, err := s.st.DeleteExpired(ctx, sweepBatch)
				if err != nil {
					if ctx.Err() == nil {
						slog.Error("chat sweep", "err", err)
					}
					break
				}
				if n < sweepBatch {
					break
				}
			}
		}
	}
}

// ─── errors ──────────────────────────────────────────────────────────────────

func mapErr(err error) error {
	var he *httpx.Error
	if errors.As(err, &he) {
		return err
	}
	switch {
	case errors.Is(err, store.ErrNotMember), errors.Is(err, store.ErrNotFound):
		return httpx.E(http.StatusNotFound, "not_found", "That chat is not available.")
	case errors.Is(err, store.ErrBlocked):
		return httpx.E(http.StatusForbidden, "blocked", "You cannot message this account.")
	case errors.Is(err, store.ErrNotSender):
		return httpx.E(http.StatusForbidden, "not_sender", "Only the sender can do that.")
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return httpx.E(http.StatusGatewayTimeout, "timeout", "That took too long. Try again.")
	default:
		slog.Error("chat store", "err", err)
		return httpx.E(http.StatusInternalServerError, "internal", "Something went wrong. Please try again.")
	}
}

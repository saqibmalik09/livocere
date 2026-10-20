package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ─── chat: rows ──────────────────────────────────────────────────────────────

// Message kinds. Stored as small integers; named on the wire.
const (
	MsgText     int16 = 1
	MsgImage    int16 = 2
	MsgVideo    int16 = 3
	MsgVoice    int16 = 4
	MsgContact  int16 = 5
	MsgLocation int16 = 6
	MsgDocument int16 = 7
	MsgPoll     int16 = 8
	MsgEvent    int16 = 9
	MsgSystem   int16 = 10
)

// VanishAfterSeen is the conversations.vanish_seconds value for "disappear
// once the other side has read it".
const VanishAfterSeen = -1

// ErrBlocked means a block exists in either direction between the two people.
var ErrBlocked = errors.New("store: blocked")

// ErrNotMember means the caller is not in that conversation. It is reported
// as "not found" to the client so a conversation id leaks nothing.
var ErrNotMember = errors.New("store: not a member")

// ErrNotSender means someone other than the author tried to edit or unsend.
var ErrNotSender = errors.New("store: not the sender")

// Conversation is one chat plus the caller's membership row and the other
// member's receipts — everything the inbox row and thread header need.
type Conversation struct {
	ID            int64
	Kind          int16
	LastSeq       int64
	VanishSeconds int32
	UpdatedAt     time.Time

	// Mine.
	ReadSeq      int64
	DeliveredSeq int64
	ClearedSeq   int64
	Pinned       bool
	Muted        bool
	Archived     bool
	SortAt       time.Time

	// The other person in a direct chat.
	PeerID           int64
	PeerReadSeq      int64
	PeerReadAt       *time.Time
	PeerDeliveredSeq int64
	PeerDeliveredAt  *time.Time
}

// Message is one row of messages.
type Message struct {
	ID             int64
	ConversationID int64
	Seq            int64
	SenderID       int64
	Kind           int16
	Body           string
	MediaKey       string
	MediaMime      string
	MediaBytes     int64
	MediaName      string
	MediaMs        int32
	ReplyTo        int64
	ClientID       string
	CreatedAt      time.Time
	EditedAt       *time.Time
	DeletedAt      *time.Time
	ExpiresAt      *time.Time
}

// Reaction is one person's reaction on one message.
type Reaction struct {
	MessageID int64
	UserID    int64
	Emoji     string
}

// NewMessage is what a send carries.
type NewMessage struct {
	ID         int64
	SenderID   int64
	Kind       int16
	Body       string
	MediaKey   string
	MediaMime  string
	MediaBytes int64
	MediaName  string
	MediaMs    int32
	ReplyTo    int64
	ClientID   string
	// BeforeInsert, when set, runs inside the send transaction after the
	// conversation row is locked and before the message row is written. A
	// returned error aborts the send (nothing is stored or published). Paid
	// messaging charges the sender here so the money and the message commit
	// together. peerID is the other member of a direct chat (0 in groups).
	BeforeInsert func(ctx context.Context, db DB, peerID int64) error
}

const messageCols = `id, conversation_id, seq, sender_id, kind, body, media_key, media_mime, media_bytes,
	media_name, media_ms, coalesce(reply_to, 0), client_id, created_at, edited_at, deleted_at, expires_at`

// messageColsX is messageCols with every column qualified for queries that
// join `messages x` with conversation_members — both tables have a
// conversation_id column, so unqualified names are ambiguous to Postgres.
const messageColsX = `x.id, x.conversation_id, x.seq, x.sender_id, x.kind, x.body, x.media_key, x.media_mime, x.media_bytes,
	x.media_name, x.media_ms, coalesce(x.reply_to, 0), x.client_id, x.created_at, x.edited_at, x.deleted_at, x.expires_at`

func scanMessage(row rowScanner) (Message, error) {
	var m Message
	err := row.Scan(&m.ID, &m.ConversationID, &m.Seq, &m.SenderID, &m.Kind, &m.Body, &m.MediaKey, &m.MediaMime,
		&m.MediaBytes, &m.MediaName, &m.MediaMs, &m.ReplyTo, &m.ClientID, &m.CreatedAt, &m.EditedAt, &m.DeletedAt, &m.ExpiresAt)
	return m, err
}

// conversationCols joins the chat, my membership row (m) and the peer's
// membership row (o) so one read paints an inbox row.
const conversationCols = `c.id, c.kind, c.last_seq, c.vanish_seconds, c.updated_at,
	m.read_seq, m.delivered_seq, m.cleared_seq, m.pinned, m.muted, m.archived, m.sort_at,
	coalesce(o.user_id, 0), coalesce(o.read_seq, 0), o.read_at, coalesce(o.delivered_seq, 0), o.delivered_at`

const conversationFrom = `FROM conversations c
	JOIN conversation_members m ON m.conversation_id = c.id AND m.user_id = $1
	LEFT JOIN conversation_members o ON o.conversation_id = c.id AND o.user_id <> $1`

func scanConversation(row rowScanner) (Conversation, error) {
	var c Conversation
	err := row.Scan(&c.ID, &c.Kind, &c.LastSeq, &c.VanishSeconds, &c.UpdatedAt,
		&c.ReadSeq, &c.DeliveredSeq, &c.ClearedSeq, &c.Pinned, &c.Muted, &c.Archived, &c.SortAt,
		&c.PeerID, &c.PeerReadSeq, &c.PeerReadAt, &c.PeerDeliveredSeq, &c.PeerDeliveredAt)
	return c, err
}

// ─── blocks ──────────────────────────────────────────────────────────────────

// Blocked reports whether a block exists in either direction.
func (s *Store) Blocked(ctx context.Context, a, b int64) (bool, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM user_blocks
		 WHERE (blocker_id = $1 AND blocked_id = $2) OR (blocker_id = $2 AND blocked_id = $1)`, a, b).Scan(&n)
	return n > 0, err
}

// BlocksBy answers "which of these people have I blocked" in one probe.
func (s *Store) BlocksBy(ctx context.Context, blockerID int64, ids []int64) (map[int64]bool, error) {
	out := make(map[int64]bool, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT blocked_id FROM user_blocks WHERE blocker_id = $1 AND blocked_id = ANY($2)`, blockerID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// SetBlock adds or removes a block. Idempotent.
func (s *Store) SetBlock(ctx context.Context, blockerID, blockedID int64, on bool) error {
	if on {
		_, err := s.pool.Exec(ctx,
			`INSERT INTO user_blocks (blocker_id, blocked_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, blockerID, blockedID)
		return err
	}
	_, err := s.pool.Exec(ctx,
		`DELETE FROM user_blocks WHERE blocker_id = $1 AND blocked_id = $2`, blockerID, blockedID)
	return err
}

// Report files a report. Reports are append-only evidence for moderation.
func (s *Store) Report(ctx context.Context, id, reporterID, targetID, conversationID, messageID int64, reason string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO user_reports (id, reporter_id, target_id, conversation_id, message_id, reason)
		 VALUES ($1, $2, $3, NULLIF($4::bigint, 0), NULLIF($5::bigint, 0), $6)`,
		id, reporterID, targetID, conversationID, messageID, reason)
	return err
}

// ─── conversations ───────────────────────────────────────────────────────────

// DirectConversation returns the chat between two people, creating it on
// first use. `newID` names the row if one has to be made.
//
// Concurrent first-opens from both sides race on the direct_pairs primary
// key; the loser's insert conflicts, and it re-reads the winner's id.
func (s *Store) DirectConversation(ctx context.Context, me, other, newID int64) (Conversation, bool, error) {
	if me == other {
		return Conversation{}, false, ErrNotMember
	}
	lo, hi := me, other
	if lo > hi {
		lo, hi = hi, lo
	}
	var convID int64
	err := s.pool.QueryRow(ctx,
		`SELECT conversation_id FROM direct_pairs WHERE user_lo = $1 AND user_hi = $2`, lo, hi).Scan(&convID)
	created := false
	if noRows(err) {
		tx, txErr := s.pool.BeginTx(ctx, pgx.TxOptions{})
		if txErr != nil {
			return Conversation{}, false, txErr
		}
		defer tx.Rollback(ctx)
		if _, err = tx.Exec(ctx, `INSERT INTO conversations (id) VALUES ($1)`, newID); err != nil {
			return Conversation{}, false, err
		}
		tag, insErr := tx.Exec(ctx,
			`INSERT INTO direct_pairs (user_lo, user_hi, conversation_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
			lo, hi, newID)
		if insErr != nil {
			return Conversation{}, false, insErr
		}
		if tag.RowsAffected() == 0 {
			// Lost the race: drop our conversation row and use theirs.
			_ = tx.Rollback(ctx)
			if err = s.pool.QueryRow(ctx,
				`SELECT conversation_id FROM direct_pairs WHERE user_lo = $1 AND user_hi = $2`, lo, hi).Scan(&convID); err != nil {
				return Conversation{}, false, err
			}
		} else {
			if _, err = tx.Exec(ctx,
				`INSERT INTO conversation_members (conversation_id, user_id) VALUES ($1, $2), ($1, $3)`,
				newID, me, other); err != nil {
				return Conversation{}, false, err
			}
			if err = tx.Commit(ctx); err != nil {
				return Conversation{}, false, err
			}
			convID = newID
			created = true
		}
	} else if err != nil {
		return Conversation{}, false, err
	}
	// Re-opening a chat I deleted brings it back to my list (empty, since
	// cleared_seq hides everything before).
	if _, err := s.pool.Exec(ctx,
		`UPDATE conversation_members SET hidden = false WHERE conversation_id = $1 AND user_id = $2 AND hidden`,
		convID, me); err != nil {
		return Conversation{}, false, err
	}
	conv, err := s.GetConversation(ctx, me, convID)
	return conv, created, err
}

// GetConversation loads one chat as the caller sees it. ErrNotMember when the
// caller is not in it.
func (s *Store) GetConversation(ctx context.Context, userID, convID int64) (Conversation, error) {
	c, err := scanConversation(s.pool.QueryRow(ctx,
		`SELECT `+conversationCols+` `+conversationFrom+` WHERE c.id = $2`, userID, convID))
	if noRows(err) {
		return Conversation{}, ErrNotMember
	}
	return c, err
}

// ListConversations is the inbox: the caller's chats newest-activity first,
// keyset on sort_at. Hidden (deleted-for-me) chats are skipped by the index.
func (s *Store) ListConversations(ctx context.Context, userID int64, before time.Time, limit int) ([]Conversation, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if before.IsZero() {
		before = time.Now().Add(24 * time.Hour)
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+conversationCols+` `+conversationFrom+`
		 WHERE NOT m.hidden AND m.sort_at < $2
		 ORDER BY m.sort_at DESC LIMIT $3`, userID, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Conversation
	for rows.Next() {
		c, err := scanConversation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// MemberIDs lists everyone in a chat — the fan-out list for events.
func (s *Store) MemberIDs(ctx context.Context, convID int64) ([]int64, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT user_id FROM conversation_members WHERE conversation_id = $1`, convID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// RecentPeers lists the people the caller has chatted with most recently —
// the audience for a presence change. Bounded: a person with thousands of
// chats does not fan their "online" out to thousands of phones.
func (s *Store) RecentPeers(ctx context.Context, userID int64, limit int) ([]int64, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT o.user_id FROM conversation_members m
		 JOIN conversation_members o ON o.conversation_id = m.conversation_id AND o.user_id <> m.user_id
		 WHERE m.user_id = $1
		 ORDER BY m.sort_at DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// MemberSettings is the per-person switches. Nil leaves a field alone.
type MemberSettings struct {
	Pinned   *bool
	Muted    *bool
	Archived *bool
}

// SetMemberSettings writes the caller's own switches for one chat.
func (s *Store) SetMemberSettings(ctx context.Context, userID, convID int64, in MemberSettings) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE conversation_members SET
		   pinned   = coalesce($3, pinned),
		   muted    = coalesce($4, muted),
		   archived = coalesce($5, archived)
		 WHERE conversation_id = $1 AND user_id = $2`, convID, userID, in.Pinned, in.Muted, in.Archived)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotMember
	}
	return nil
}

// SetVanish changes the disappearing rule for everyone in the chat. Only a
// member may; the caller is checked in the same statement.
func (s *Store) SetVanish(ctx context.Context, userID, convID int64, seconds int32) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE conversations c SET vanish_seconds = $3, updated_at = now()
		 FROM conversation_members m
		 WHERE c.id = $1 AND m.conversation_id = c.id AND m.user_id = $2`, convID, userID, seconds)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotMember
	}
	return nil
}

// ClearConversation is "delete for me": everything up to now is hidden from
// the caller, and — when `hide` — the chat leaves their list until the next
// message. The other person's copy is untouched.
func (s *Store) ClearConversation(ctx context.Context, userID, convID int64, hide bool) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE conversation_members m SET
		   cleared_seq = c.last_seq,
		   read_seq = greatest(m.read_seq, c.last_seq),
		   hidden = m.hidden OR $3
		 FROM conversations c
		 WHERE c.id = $1 AND m.conversation_id = c.id AND m.user_id = $2`, convID, userID, hide)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotMember
	}
	return nil
}

// ─── messages ────────────────────────────────────────────────────────────────

// SendMessage appends one message under the conversation's row lock. It is
// idempotent on (sender, client_id): a retry returns the stored row and
// `dup = true`, and nothing is published twice.
//
// The block check runs inside the transaction so a block placed a moment
// before the send is honoured — fail closed.
func (s *Store) SendMessage(ctx context.Context, convID int64, in NewMessage) (Message, Conversation, bool, error) {
	// Fast path: the retry case never needs the lock.
	if m, err := scanMessage(s.pool.QueryRow(ctx,
		`SELECT `+messageCols+` FROM messages WHERE sender_id = $1 AND client_id = $2`, in.SenderID, in.ClientID)); err == nil {
		conv, err := s.GetConversation(ctx, in.SenderID, convID)
		return m, conv, true, err
	} else if !noRows(err) {
		return Message{}, Conversation{}, false, err
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Message{}, Conversation{}, false, err
	}
	defer tx.Rollback(ctx)

	// Membership + the other side, then the block check against them.
	var peerID int64
	err = tx.QueryRow(ctx,
		`SELECT coalesce(o.user_id, 0) FROM conversation_members m
		 LEFT JOIN conversation_members o ON o.conversation_id = m.conversation_id AND o.user_id <> m.user_id
		 WHERE m.conversation_id = $1 AND m.user_id = $2`, convID, in.SenderID).Scan(&peerID)
	if noRows(err) {
		return Message{}, Conversation{}, false, ErrNotMember
	}
	if err != nil {
		return Message{}, Conversation{}, false, err
	}
	if peerID != 0 {
		var blocked int
		if err := tx.QueryRow(ctx,
			`SELECT count(*) FROM user_blocks
			 WHERE (blocker_id = $1 AND blocked_id = $2) OR (blocker_id = $2 AND blocked_id = $1)`,
			in.SenderID, peerID).Scan(&blocked); err != nil {
			return Message{}, Conversation{}, false, err
		}
		if blocked > 0 {
			return Message{}, Conversation{}, false, ErrBlocked
		}
	}

	// A reply must point into this chat, or it is dropped rather than refused:
	// the message still matters more than the quote.
	if in.ReplyTo != 0 {
		var n int
		if err := tx.QueryRow(ctx,
			`SELECT count(*) FROM messages WHERE id = $1 AND conversation_id = $2`, in.ReplyTo, convID).Scan(&n); err != nil {
			return Message{}, Conversation{}, false, err
		}
		if n == 0 {
			in.ReplyTo = 0
		}
	}

	var seq int64
	var vanish int32
	if err := tx.QueryRow(ctx,
		`UPDATE conversations SET last_seq = last_seq + 1, updated_at = now()
		 WHERE id = $1 RETURNING last_seq, vanish_seconds`, convID).Scan(&seq, &vanish); err != nil {
		return Message{}, Conversation{}, false, err
	}
	// Under the conversation lock, so a per-conversation charge is decided
	// once even when two first messages race.
	if in.BeforeInsert != nil {
		if err := in.BeforeInsert(ctx, tx, peerID); err != nil {
			return Message{}, Conversation{}, false, err
		}
	}

	var expires *time.Time
	if vanish > 0 {
		t := time.Now().Add(time.Duration(vanish) * time.Second)
		expires = &t
	}
	m, err := scanMessage(tx.QueryRow(ctx,
		`INSERT INTO messages (id, conversation_id, seq, sender_id, kind, body, media_key, media_mime, media_bytes,
		                       media_name, media_ms, reply_to, client_id, expires_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, NULLIF($12::bigint, 0), $13, $14)
		 RETURNING `+messageCols,
		in.ID, convID, seq, in.SenderID, in.Kind, in.Body, in.MediaKey, in.MediaMime, in.MediaBytes,
		in.MediaName, in.MediaMs, in.ReplyTo, in.ClientID, expires))
	if err != nil {
		if _, dup := UniqueViolation(err); dup {
			// Two devices of the same account raced the same client id.
			_ = tx.Rollback(ctx)
			m, err := scanMessage(s.pool.QueryRow(ctx,
				`SELECT `+messageCols+` FROM messages WHERE sender_id = $1 AND client_id = $2`, in.SenderID, in.ClientID))
			if err != nil {
				return Message{}, Conversation{}, false, err
			}
			conv, err := s.GetConversation(ctx, in.SenderID, convID)
			return m, conv, true, err
		}
		return Message{}, Conversation{}, false, err
	}

	// Every member's inbox row moves to the top and un-hides; the sender has
	// by definition read their own message.
	if _, err := tx.Exec(ctx,
		`UPDATE conversation_members SET
		   sort_at = $3,
		   hidden = false,
		   read_seq = CASE WHEN user_id = $2 THEN greatest(read_seq, $4) ELSE read_seq END,
		   read_at = CASE WHEN user_id = $2 THEN $3 ELSE read_at END,
		   delivered_seq = CASE WHEN user_id = $2 THEN greatest(delivered_seq, $4) ELSE delivered_seq END
		 WHERE conversation_id = $1`, convID, in.SenderID, m.CreatedAt, seq); err != nil {
		return Message{}, Conversation{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Message{}, Conversation{}, false, err
	}
	conv, err := s.GetConversation(ctx, in.SenderID, convID)
	return m, conv, false, err
}

// ListMessages reads one page of a chat, newest first, keyset on seq. Rows
// the caller deleted-for-themselves (seq <= cleared_seq) and rows already
// expired are never returned.
//
// `beforeSeq` pages backwards through history; `afterSeq` (with beforeSeq 0)
// is the resume read after a reconnect: "everything since the last I saw".
func (s *Store) ListMessages(ctx context.Context, userID, convID, beforeSeq, afterSeq int64, limit int) ([]Message, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if beforeSeq <= 0 {
		beforeSeq = 1<<63 - 1
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+messageColsX+` FROM messages x
		 JOIN conversation_members m ON m.conversation_id = x.conversation_id AND m.user_id = $1
		 WHERE x.conversation_id = $2 AND x.seq < $3 AND x.seq > $4 AND x.seq > m.cleared_seq
		   AND (x.expires_at IS NULL OR x.expires_at > now())
		 ORDER BY x.seq DESC LIMIT $5`, userID, convID, beforeSeq, afterSeq, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Message
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// LastMessages loads the newest visible message of each chat for the inbox
// preview, in one read.
func (s *Store) LastMessages(ctx context.Context, userID int64, convIDs []int64) (map[int64]Message, error) {
	out := make(map[int64]Message, len(convIDs))
	if len(convIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT ON (x.conversation_id) `+messageColsX+`
		 FROM messages x
		 JOIN conversation_members m ON m.conversation_id = x.conversation_id AND m.user_id = $1
		 WHERE x.conversation_id = ANY($2) AND x.seq > m.cleared_seq
		   AND (x.expires_at IS NULL OR x.expires_at > now())
		 ORDER BY x.conversation_id, x.seq DESC`, userID, convIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		out[m.ConversationID] = m
	}
	return out, rows.Err()
}

// MessageByClientID finds the caller's own message by the id the phone gave
// it — the idempotency probe before an attachment upload.
func (s *Store) MessageByClientID(ctx context.Context, senderID int64, clientID string) (Message, error) {
	if clientID == "" {
		return Message{}, ErrNotFound
	}
	m, err := scanMessage(s.pool.QueryRow(ctx,
		`SELECT `+messageCols+` FROM messages WHERE sender_id = $1 AND client_id = $2`, senderID, clientID))
	if noRows(err) {
		return Message{}, ErrNotFound
	}
	return m, err
}

// GetMessage loads one message, checking the caller is in its chat.
func (s *Store) GetMessage(ctx context.Context, userID, msgID int64) (Message, error) {
	m, err := scanMessage(s.pool.QueryRow(ctx,
		`SELECT `+messageColsX+` FROM messages x
		 JOIN conversation_members m ON m.conversation_id = x.conversation_id AND m.user_id = $1
		 WHERE x.id = $2`, userID, msgID))
	if noRows(err) {
		return Message{}, ErrNotFound
	}
	return m, err
}

// EditMessage replaces the body of the caller's own message.
func (s *Store) EditMessage(ctx context.Context, userID, msgID int64, body string) (Message, error) {
	m, err := scanMessage(s.pool.QueryRow(ctx,
		`UPDATE messages SET body = $3, edited_at = now()
		 WHERE id = $1 AND sender_id = $2 AND deleted_at IS NULL
		 RETURNING `+messageCols, msgID, userID, body))
	if noRows(err) {
		// Distinguish "not yours" from "gone" so the client can say the right thing.
		var n int
		if e := s.pool.QueryRow(ctx, `SELECT count(*) FROM messages WHERE id = $1`, msgID).Scan(&n); e == nil && n > 0 {
			return Message{}, ErrNotSender
		}
		return Message{}, ErrNotFound
	}
	return m, err
}

// UnsendMessage wipes the caller's own message for everyone. The row stays
// (seq continuity, and other devices need to learn it is gone) with no body,
// no media and no reactions.
func (s *Store) UnsendMessage(ctx context.Context, userID, msgID int64) (Message, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Message{}, err
	}
	defer tx.Rollback(ctx)
	m, err := scanMessage(tx.QueryRow(ctx,
		`UPDATE messages SET body = '', media_key = '', media_mime = '', media_bytes = 0, media_name = '',
		        media_ms = 0, deleted_at = coalesce(deleted_at, now())
		 WHERE id = $1 AND sender_id = $2
		 RETURNING `+messageCols, msgID, userID))
	if noRows(err) {
		var n int
		if e := s.pool.QueryRow(ctx, `SELECT count(*) FROM messages WHERE id = $1`, msgID).Scan(&n); e == nil && n > 0 {
			return Message{}, ErrNotSender
		}
		return Message{}, ErrNotFound
	}
	if err != nil {
		return Message{}, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM message_reactions WHERE message_id = $1`, msgID); err != nil {
		return Message{}, err
	}
	return m, tx.Commit(ctx)
}

// SetMessageReaction sets (or, with an empty emoji, clears) the caller's reaction.
// Membership is enforced by the join; a stranger's reaction matches nothing.
func (s *Store) SetMessageReaction(ctx context.Context, userID, msgID int64, emoji string) (Message, error) {
	m, err := s.GetMessage(ctx, userID, msgID)
	if err != nil {
		return Message{}, err
	}
	if m.DeletedAt != nil {
		return m, nil
	}
	if emoji == "" {
		_, err = s.pool.Exec(ctx,
			`DELETE FROM message_reactions WHERE message_id = $1 AND user_id = $2`, msgID, userID)
	} else {
		_, err = s.pool.Exec(ctx,
			`INSERT INTO message_reactions (message_id, user_id, emoji) VALUES ($1, $2, $3)
			 ON CONFLICT (message_id, user_id) DO UPDATE SET emoji = EXCLUDED.emoji, created_at = now()`,
			msgID, userID, emoji)
	}
	return m, err
}

// ReactionsByMessages loads every reaction on a page of messages at once.
func (s *Store) ReactionsByMessages(ctx context.Context, ids []int64) (map[int64][]Reaction, error) {
	out := make(map[int64][]Reaction, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT message_id, user_id, emoji FROM message_reactions
		 WHERE message_id = ANY($1) ORDER BY message_id, created_at`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r Reaction
		if err := rows.Scan(&r.MessageID, &r.UserID, &r.Emoji); err != nil {
			return nil, err
		}
		out[r.MessageID] = append(out[r.MessageID], r)
	}
	return out, rows.Err()
}

// ─── receipts ────────────────────────────────────────────────────────────────

// Ack moves the caller's delivered / read markers forward (never back) and
// returns the row as it now stands. Zero leaves a marker alone.
//
// In an after-seen chat, reading arms the timer on everything now read: the
// messages disappear a minute after the reader saw them.
func (s *Store) Ack(ctx context.Context, userID, convID, deliveredSeq, readSeq int64) (Conversation, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Conversation{}, err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx,
		`UPDATE conversation_members SET
		   delivered_seq = greatest(delivered_seq, $3, $4),
		   delivered_at  = CASE WHEN greatest($3, $4) > delivered_seq THEN now() ELSE delivered_at END,
		   read_seq      = greatest(read_seq, $4),
		   read_at       = CASE WHEN $4 > read_seq THEN now() ELSE read_at END
		 WHERE conversation_id = $1 AND user_id = $2`, convID, userID, deliveredSeq, readSeq)
	if err != nil {
		return Conversation{}, err
	}
	if tag.RowsAffected() == 0 {
		return Conversation{}, ErrNotMember
	}
	if readSeq > 0 {
		// Only what the reader received counts as "seen"; their own messages
		// expire when the other side reads them.
		if _, err := tx.Exec(ctx,
			`UPDATE messages x SET expires_at = now() + interval '60 seconds'
			 FROM conversations c
			 WHERE x.conversation_id = $1 AND c.id = x.conversation_id AND c.vanish_seconds = $4
			   AND x.seq <= $2 AND x.sender_id <> $3 AND x.expires_at IS NULL`,
			convID, readSeq, userID, VanishAfterSeen); err != nil {
			return Conversation{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Conversation{}, err
	}
	return s.GetConversation(ctx, userID, convID)
}

// ─── disappearing sweep ──────────────────────────────────────────────────────

// DeleteExpired removes a bounded batch of messages past their timer and
// returns how many went, so the sweeper can loop while there is work.
func (s *Store) DeleteExpired(ctx context.Context, limit int) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM messages WHERE id IN (
		   SELECT id FROM messages WHERE expires_at IS NOT NULL AND expires_at < now()
		   ORDER BY expires_at LIMIT $1)`, limit)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ─── presence ────────────────────────────────────────────────────────────────

// TouchLastSeen records that the person was just here.
func (s *Store) TouchLastSeen(ctx context.Context, userID int64) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE profiles SET last_seen_at = now() WHERE user_id = $1`, userID)
	return err
}

// LastSeenByIDs reads last_seen_at for a set of people in one probe.
func (s *Store) LastSeenByIDs(ctx context.Context, ids []int64) (map[int64]time.Time, error) {
	out := make(map[int64]time.Time, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT user_id, last_seen_at FROM profiles WHERE user_id = ANY($1) AND last_seen_at IS NOT NULL`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var at time.Time
		if err := rows.Scan(&id, &at); err != nil {
			return nil, err
		}
		out[id] = at
	}
	return out, rows.Err()
}

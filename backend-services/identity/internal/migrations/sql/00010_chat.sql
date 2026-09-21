-- +goose Up

-- ─── conversations ───────────────────────────────────────────────────────────
-- One row per chat. `last_seq` is the causal clock for that chat and nothing
-- else: every message takes the next number under a row lock, so order inside
-- a conversation is total, a client resumes from "the last seq I saw", and no
-- two conversations ever contend for the same counter.
--
-- `vanish_seconds` is the disappearing-message rule for everyone in the chat:
--   0   off
--  -1   after seen (expires shortly after the other side reads it)
--  >0   that many seconds after it was sent
CREATE TABLE IF NOT EXISTS conversations (
    id             BIGINT      PRIMARY KEY,
    kind           SMALLINT    NOT NULL DEFAULT 1,           -- 1 direct
    last_seq       BIGINT      NOT NULL DEFAULT 0,
    vanish_seconds INTEGER     NOT NULL DEFAULT 0,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Two people have at most one direct chat. Ordered pair so (a,b) and (b,a)
-- are the same key, and "open a chat with X" is one primary-key probe.
CREATE TABLE IF NOT EXISTS direct_pairs (
    user_lo         BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    user_hi         BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    conversation_id BIGINT NOT NULL REFERENCES conversations (id) ON DELETE CASCADE,
    PRIMARY KEY (user_lo, user_hi),
    CHECK (user_lo < user_hi)
);

-- ─── membership: the per-person view of a chat ───────────────────────────────
-- Everything that is "mine about this chat" lives here, never on the
-- conversation: what I have read, what reached my device, whether I pinned or
-- muted it, and how far back I deleted it for myself. The other side's
-- receipts are read from *their* row, which is what turns into ticks.
--
-- `sort_at` is denormalised from the last message so the inbox is one index
-- range scan on (user_id, sort_at) — no join to conversations to order it.
-- `hidden` is "I deleted this chat": it leaves my list until someone writes
-- in it again, without touching the other person's copy.
CREATE TABLE IF NOT EXISTS conversation_members (
    conversation_id BIGINT      NOT NULL REFERENCES conversations (id) ON DELETE CASCADE,
    user_id         BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    joined_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    sort_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    read_seq        BIGINT      NOT NULL DEFAULT 0,
    read_at         TIMESTAMPTZ,
    delivered_seq   BIGINT      NOT NULL DEFAULT 0,
    delivered_at    TIMESTAMPTZ,
    cleared_seq     BIGINT      NOT NULL DEFAULT 0,
    hidden          BOOLEAN     NOT NULL DEFAULT false,
    pinned          BOOLEAN     NOT NULL DEFAULT false,
    muted           BOOLEAN     NOT NULL DEFAULT false,
    archived        BOOLEAN     NOT NULL DEFAULT false,
    PRIMARY KEY (conversation_id, user_id)
);

CREATE INDEX IF NOT EXISTS conversation_members_inbox_idx
    ON conversation_members (user_id, sort_at DESC)
    WHERE NOT hidden;

-- ─── messages ────────────────────────────────────────────────────────────────
-- Partitioned by conversation in every access path: the only reads are
-- "this conversation, this seq range". There is deliberately no index that
-- answers "all messages for a user".
--
-- (sender_id, client_id) is the idempotency key. The phone names a message
-- before it sends it; a retry after a dropped ack finds the existing row and
-- the bubble is never duplicated.
--
-- `deleted_at` is an unsend: the row stays so the seq range has no hole and
-- other devices learn about it, but the body and media are wiped.
-- `expires_at` is the disappearing timer; a sweeper removes the row after it,
-- and every client hides it locally at that instant without waiting.
CREATE TABLE IF NOT EXISTS messages (
    id              BIGINT      PRIMARY KEY,
    conversation_id BIGINT      NOT NULL REFERENCES conversations (id) ON DELETE CASCADE,
    seq             BIGINT      NOT NULL,
    sender_id       BIGINT      NOT NULL,
    kind            SMALLINT    NOT NULL,   -- 1 text 2 image 3 video 4 voice 5 contact 6 location 7 document 8 poll 9 event 10 system
    body            TEXT        NOT NULL DEFAULT '',
    media_key       TEXT        NOT NULL DEFAULT '',
    media_mime      TEXT        NOT NULL DEFAULT '',
    media_bytes     BIGINT      NOT NULL DEFAULT 0,
    media_name      TEXT        NOT NULL DEFAULT '',
    media_ms        INTEGER     NOT NULL DEFAULT 0,
    reply_to        BIGINT,
    client_id       TEXT        NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    edited_at       TIMESTAMPTZ,
    deleted_at      TIMESTAMPTZ,
    expires_at      TIMESTAMPTZ,
    UNIQUE (conversation_id, seq),
    UNIQUE (sender_id, client_id),
    CHECK (char_length(body) <= 8000)
);

CREATE INDEX IF NOT EXISTS messages_expire_idx
    ON messages (expires_at)
    WHERE expires_at IS NOT NULL;

-- One reaction per person per message, as Instagram does it. Changing it is an
-- upsert; removing it is a delete. The primary key is the whole story.
CREATE TABLE IF NOT EXISTS message_reactions (
    message_id BIGINT      NOT NULL REFERENCES messages (id) ON DELETE CASCADE,
    user_id    BIGINT      NOT NULL,
    emoji      TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (message_id, user_id),
    CHECK (char_length(emoji) <= 16)
);

-- ─── safety ──────────────────────────────────────────────────────────────────
-- A block is checked in both directions on every send and fails closed: a
-- blocked person's message is refused at the server, not hidden at the client.
CREATE TABLE IF NOT EXISTS user_blocks (
    blocker_id BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    blocked_id BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (blocker_id, blocked_id)
);

CREATE INDEX IF NOT EXISTS user_blocks_blocked_idx ON user_blocks (blocked_id);

CREATE TABLE IF NOT EXISTS user_reports (
    id              BIGINT      PRIMARY KEY,
    reporter_id     BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    target_id       BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    conversation_id BIGINT,
    message_id      BIGINT,
    reason          TEXT        NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (char_length(reason) <= 1000)
);

CREATE INDEX IF NOT EXISTS user_reports_target_idx ON user_reports (target_id, created_at DESC);

-- ─── presence ────────────────────────────────────────────────────────────────
-- Written when a device connects and when the last one disconnects — a
-- handful of rows a day per person, not one per keystroke. "Online" itself is
-- never stored; it is whether any stream is open right now.
ALTER TABLE profiles
    ADD COLUMN IF NOT EXISTS last_seen_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE profiles DROP COLUMN IF EXISTS last_seen_at;
DROP TABLE IF EXISTS user_reports;
DROP TABLE IF EXISTS user_blocks;
DROP TABLE IF EXISTS message_reactions;
DROP TABLE IF EXISTS messages;
DROP TABLE IF EXISTS conversation_members;
DROP TABLE IF EXISTS direct_pairs;
DROP TABLE IF EXISTS conversations;

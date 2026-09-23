-- +goose Up
-- ─── calls ───────────────────────────────────────────────────────────────────
-- History only. A call's live state is in the signalling process (and later the
-- shared cache); this table is written once, after the call ends, off the
-- request path. It is what "missed call at 14:02" and the call log read.
CREATE TABLE IF NOT EXISTS calls (
    id              BIGINT      PRIMARY KEY,
    conversation_id BIGINT      NOT NULL REFERENCES conversations (id) ON DELETE CASCADE,
    caller_id       BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind            TEXT        NOT NULL,            -- audio | video
    mode            TEXT        NOT NULL,            -- p2p | sfu
    end_reason      TEXT        NOT NULL,            -- hangup | declined | busy | no_answer | cancelled | lost | failed | max_length | shutdown
    created_at      TIMESTAMPTZ NOT NULL,
    answered_at     TIMESTAMPTZ,
    ended_at        TIMESTAMPTZ NOT NULL
);

-- The call log for one chat, newest first, keyset on (created_at, id).
CREATE INDEX IF NOT EXISTS calls_conversation_idx
    ON calls (conversation_id, created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS call_participants (
    call_id   BIGINT      NOT NULL REFERENCES calls (id) ON DELETE CASCADE,
    user_id   BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    state     TEXT        NOT NULL,                  -- joined | left | rejected | missed | invited
    joined_at TIMESTAMPTZ,
    left_at   TIMESTAMPTZ,
    PRIMARY KEY (call_id, user_id)
);

-- "My missed calls": one person's outcomes, newest first.
CREATE INDEX IF NOT EXISTS call_participants_user_idx
    ON call_participants (user_id, call_id DESC);

-- ─── live rooms ──────────────────────────────────────────────────────────────
-- A broadcast's record: who hosted, when, how long, peak audience. The live
-- audience itself is a counter in the signalling process; the row is written
-- at start (so the room is discoverable) and finalised at end.
CREATE TABLE IF NOT EXISTS live_rooms (
    id           BIGINT      PRIMARY KEY,
    host_id      BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind         TEXT        NOT NULL,               -- audio | video
    title        TEXT        NOT NULL DEFAULT '',
    started_at   TIMESTAMPTZ NOT NULL,
    ended_at     TIMESTAMPTZ,
    peak_viewers INTEGER     NOT NULL DEFAULT 0,
    end_reason   TEXT        NOT NULL DEFAULT ''
);

-- Live now: rooms with no end, newest first. Partial so the index is the
-- handful of open rooms, not every broadcast ever.
CREATE INDEX IF NOT EXISTS live_rooms_open_idx
    ON live_rooms (started_at DESC) WHERE ended_at IS NULL;

CREATE INDEX IF NOT EXISTS live_rooms_host_idx
    ON live_rooms (host_id, started_at DESC);

-- +goose Down
DROP TABLE IF EXISTS live_rooms;
DROP TABLE IF EXISTS call_participants;
DROP TABLE IF EXISTS calls;

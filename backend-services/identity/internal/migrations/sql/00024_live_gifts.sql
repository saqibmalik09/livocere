-- +goose Up
-- Live gifting: the record of every gift, the sound + display length on the
-- catalog item, the lucky (combo) category flag, and the room's running total.

-- Catalog: a gift plays an animation and, optionally, a sound alongside it.
-- duration_ms is how long every viewer holds the gift on screen (0 = the
-- animation's own length, or the client default for stills).
ALTER TABLE gifts
    ADD COLUMN IF NOT EXISTS sound_key    TEXT    NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS sound_mime   TEXT    NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS duration_ms  INTEGER NOT NULL DEFAULT 0,
    ADD CONSTRAINT gifts_duration_ck CHECK (duration_ms >= 0 AND duration_ms <= 60000);

-- Lucky category: the sheet keeps the gift selected and every tap sends again
-- with a growing combo counter, instead of closing.
ALTER TABLE gift_categories
    ADD COLUMN IF NOT EXISTS lucky BOOLEAN NOT NULL DEFAULT false;

-- Every gift sent in a live room. Money moves in wallet_entries (sender debit,
-- receiver credit) in the same transaction as this row; idem_key is the
-- client's idempotency key so a retried send is one gift, one debit.
CREATE TABLE IF NOT EXISTS live_gifts (
    id           BIGINT      PRIMARY KEY,
    room_id      BIGINT      NOT NULL,
    sender_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    receiver_id  BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    gift_id      BIGINT      NOT NULL,
    gift_title   TEXT        NOT NULL DEFAULT '',   -- as priced at send time
    unit_coins   BIGINT      NOT NULL,              -- gift price when sent
    count        INTEGER     NOT NULL DEFAULT 1,
    total_coins  BIGINT      NOT NULL,              -- unit_coins * count
    combo        INTEGER     NOT NULL DEFAULT 1,    -- position in the sender's streak
    idem_key     TEXT        NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (unit_coins >= 0),
    CHECK (count >= 1),
    CHECK (total_coins >= 0),
    CHECK (combo >= 1)
);
CREATE UNIQUE INDEX IF NOT EXISTS live_gifts_idem_uidx     ON live_gifts (idem_key);
CREATE INDEX        IF NOT EXISTS live_gifts_room_idx      ON live_gifts (room_id, id DESC);
CREATE INDEX        IF NOT EXISTS live_gifts_receiver_idx  ON live_gifts (receiver_id, id DESC);
CREATE INDEX        IF NOT EXISTS live_gifts_sender_idx    ON live_gifts (sender_id, id DESC);
CREATE INDEX        IF NOT EXISTS live_gifts_created_idx   ON live_gifts (created_at DESC, id DESC);

-- Room running total (coins gifted into the room), flushed with the other
-- counters and finalised at end: the summary card and the host's earnings.
ALTER TABLE live_rooms
    ADD COLUMN IF NOT EXISTS gift_coins BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS gift_count INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE live_rooms DROP COLUMN IF EXISTS gift_coins, DROP COLUMN IF EXISTS gift_count;
DROP TABLE IF EXISTS live_gifts;
ALTER TABLE gift_categories DROP COLUMN IF EXISTS lucky;
ALTER TABLE gifts
    DROP CONSTRAINT IF EXISTS gifts_duration_ck,
    DROP COLUMN IF EXISTS sound_key,
    DROP COLUMN IF EXISTS sound_mime,
    DROP COLUMN IF EXISTS duration_ms;

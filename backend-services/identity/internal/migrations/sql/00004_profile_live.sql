-- +goose Up
-- Profile screen fields the app edits live: status ("what's on your mind"),
-- gender, and a monotonic rev the clients use to drop stale writes/events.
ALTER TABLE profiles
    ADD COLUMN IF NOT EXISTS status TEXT     NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS gender SMALLINT NOT NULL DEFAULT 0, -- 0 unset · 1 male · 2 female · 3 prefer not to say
    ADD COLUMN IF NOT EXISTS rev    BIGINT   NOT NULL DEFAULT 1;

-- Username changes are rate limited to one per 30 days, enforced in SQL so two
-- devices racing cannot both win.
ALTER TABLE users ADD COLUMN IF NOT EXISTS username_changed_at TIMESTAMPTZ;

-- ─── wallet: the balance row clients render, derived from the ledger ─────────
-- Balances live here so the profile screen is one indexed read, never a SUM
-- over the ledger. Every mutation writes an entry and the row in one tx.
CREATE TABLE IF NOT EXISTS wallets (
    user_id    BIGINT PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    coins      BIGINT      NOT NULL DEFAULT 0 CHECK (coins >= 0),
    diamonds   BIGINT      NOT NULL DEFAULT 0 CHECK (diamonds >= 0),
    beans      BIGINT      NOT NULL DEFAULT 0 CHECK (beans >= 0),
    rev        BIGINT      NOT NULL DEFAULT 1,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ─── wallet_entries: append-only ledger, the source of truth ─────────────────
-- `ref` is the caller's idempotency key: a retried top-up or gift re-delivery
-- inserts nothing and moves no balance.
CREATE TABLE IF NOT EXISTS wallet_entries (
    id         BIGINT PRIMARY KEY,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind       SMALLINT    NOT NULL, -- 1 topup · 2 gift_sent · 3 gift_received · 4 payout · 5 adjust · 6 game_bet · 7 game_win
    coins      BIGINT      NOT NULL DEFAULT 0, -- signed deltas
    diamonds   BIGINT      NOT NULL DEFAULT 0,
    beans      BIGINT      NOT NULL DEFAULT 0,
    ref        TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS wallet_entries_ref_uidx ON wallet_entries (ref);
-- Keyset pagination for a statement screen: newest first, per user.
CREATE INDEX IF NOT EXISTS wallet_entries_user_idx ON wallet_entries (user_id, id DESC);

-- Existing accounts get a wallet row so a read never misses.
INSERT INTO wallets (user_id) SELECT id FROM users ON CONFLICT DO NOTHING;

-- +goose Down
DROP TABLE IF EXISTS wallet_entries;
DROP TABLE IF EXISTS wallets;
ALTER TABLE users DROP COLUMN IF EXISTS username_changed_at;
ALTER TABLE profiles
    DROP COLUMN IF EXISTS status,
    DROP COLUMN IF EXISTS gender,
    DROP COLUMN IF EXISTS rev;

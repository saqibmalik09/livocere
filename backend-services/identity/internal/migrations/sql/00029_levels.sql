-- +goose Up
-- Gifting levels. Two ladders — sender (coins given) and receiver (coins
-- received) — each a list of tiers with a coin threshold and one picture
-- (still or animated). A person's level is the highest tier whose threshold
-- their lifetime total has reached; it moves on its own with every gift.
--
-- The totals live in their own row per user, written in the same
-- transaction as the gift: a level is a primary-key read, never a SUM over
-- the ledger. A per-day row feeds the app's daily / weekly / monthly record.

-- id 74 is finance.manage_banners (00022). Next free id is 75.
INSERT INTO permissions (id, slug, name, category, is_system) VALUES
    (75, 'finance.manage_levels', 'Manage gifting levels', 'finance', TRUE)
ON CONFLICT (id) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT 9, id FROM permissions WHERE slug = 'finance.manage_levels'
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT 10, id FROM permissions WHERE slug = 'finance.manage_levels'
ON CONFLICT DO NOTHING;

CREATE TABLE level_tiers (
    id              BIGINT      PRIMARY KEY,
    kind            TEXT        NOT NULL,             -- sender | receiver
    slug            TEXT        NOT NULL,             -- short label shown with the picture ("1", "VIP", …)
    title           TEXT        NOT NULL DEFAULT '',
    threshold_coins BIGINT      NOT NULL,             -- lifetime coins to reach this tier
    asset_key       TEXT        NOT NULL DEFAULT '',  -- one picture: png/webp/gif/svga/lottie
    asset_mime      TEXT        NOT NULL DEFAULT '',
    status          SMALLINT    NOT NULL DEFAULT 1,   -- 1 active · 0 inactive
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (kind IN ('sender', 'receiver')),
    CHECK (status IN (0, 1)),
    CHECK (threshold_coins >= 0),
    CHECK (char_length(trim(slug)) > 0)
);
-- One tier per threshold per ladder: two tiers at 500 coins is a contradiction.
CREATE UNIQUE INDEX level_tiers_kind_threshold ON level_tiers (kind, threshold_coins);
CREATE UNIQUE INDEX level_tiers_kind_slug ON level_tiers (kind, lower(slug));

-- Lifetime gifting per user. Upserted inside the gift transaction.
CREATE TABLE user_gift_totals (
    user_id        BIGINT      PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    sent_coins     BIGINT      NOT NULL DEFAULT 0,
    sent_count     BIGINT      NOT NULL DEFAULT 0,
    received_coins BIGINT      NOT NULL DEFAULT 0,
    received_count BIGINT      NOT NULL DEFAULT 0,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (sent_coins >= 0 AND received_coins >= 0)
);
-- The dashboard's sender / receiver boards: keyset on (total, user) descending.
CREATE INDEX user_gift_totals_sent     ON user_gift_totals (sent_coins DESC, user_id DESC);
CREATE INDEX user_gift_totals_received ON user_gift_totals (received_coins DESC, user_id DESC);

-- One row per user per UTC day: the app's daily / weekly / monthly record is
-- a bounded range read on the primary key, never a scan of the ledger.
CREATE TABLE user_gift_daily (
    user_id        BIGINT  NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    day            DATE    NOT NULL,
    sent_coins     BIGINT  NOT NULL DEFAULT 0,
    sent_count     INTEGER NOT NULL DEFAULT 0,
    received_coins BIGINT  NOT NULL DEFAULT 0,
    received_count INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, day)
);

-- Backfill from the ledger so nobody starts at level 0 after years of gifting.
INSERT INTO user_gift_totals (user_id, sent_coins, sent_count, received_coins, received_count)
SELECT u.id,
       coalesce(s.coins, 0), coalesce(s.n, 0),
       coalesce(r.coins, 0), coalesce(r.n, 0)
FROM users u
LEFT JOIN (SELECT sender_id AS uid, sum(total_coins) AS coins, count(*) AS n FROM live_gifts GROUP BY sender_id) s ON s.uid = u.id
LEFT JOIN (SELECT receiver_id AS uid, sum(total_coins) AS coins, count(*) AS n FROM live_gifts GROUP BY receiver_id) r ON r.uid = u.id
WHERE s.uid IS NOT NULL OR r.uid IS NOT NULL
ON CONFLICT (user_id) DO NOTHING;

INSERT INTO user_gift_daily (user_id, day, sent_coins, sent_count)
SELECT sender_id, (created_at AT TIME ZONE 'UTC')::date, sum(total_coins), count(*)
FROM live_gifts GROUP BY sender_id, (created_at AT TIME ZONE 'UTC')::date
ON CONFLICT (user_id, day) DO UPDATE SET
    sent_coins = EXCLUDED.sent_coins, sent_count = EXCLUDED.sent_count;

INSERT INTO user_gift_daily (user_id, day, received_coins, received_count)
SELECT receiver_id, (created_at AT TIME ZONE 'UTC')::date, sum(total_coins), count(*)
FROM live_gifts GROUP BY receiver_id, (created_at AT TIME ZONE 'UTC')::date
ON CONFLICT (user_id, day) DO UPDATE SET
    received_coins = EXCLUDED.received_coins, received_count = EXCLUDED.received_count;

-- +goose Down
DROP TABLE IF EXISTS user_gift_daily;
DROP TABLE IF EXISTS user_gift_totals;
DROP TABLE IF EXISTS level_tiers;
DELETE FROM role_permissions WHERE permission_id = (SELECT id FROM permissions WHERE slug = 'finance.manage_levels');
DELETE FROM permissions WHERE slug = 'finance.manage_levels';

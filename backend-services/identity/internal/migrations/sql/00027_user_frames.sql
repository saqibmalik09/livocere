-- +goose Up
-- Avatar frames as purchasable store items.
--
-- store_item_prices: the duration packages of one item — "1 day 100 coins,
-- 1 week 500, 30 days 1500, custom" — each row one buyable option.
--
-- user_frames: what a user owns. Bought or admin-assigned, with the price
-- paid, the package length, and when it lapses (NULL = permanent). At most
-- one row per user is active (partial unique index); a new purchase takes
-- the active slot and the old one stays owned, switchable until it expires.
-- Expiry is a read-time comparison, not a job: an expired frame simply stops
-- rendering and lists as expired.

CREATE TABLE store_item_prices (
    id         BIGINT PRIMARY KEY,
    item_id    BIGINT      NOT NULL REFERENCES store_items (id) ON DELETE CASCADE,
    days       INT         NOT NULL DEFAULT 0, -- 0 = permanent
    coin_price BIGINT      NOT NULL DEFAULT 0,
    sort_order INT         NOT NULL DEFAULT 0,
    CHECK (days >= 0),
    CHECK (coin_price >= 0)
);
CREATE INDEX store_item_prices_by_item ON store_item_prices (item_id, sort_order, days);

CREATE TABLE user_frames (
    id         BIGINT PRIMARY KEY,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    item_id    BIGINT      NOT NULL REFERENCES store_items (id) ON DELETE CASCADE,
    source     TEXT        NOT NULL DEFAULT 'purchase', -- purchase · admin
    price_paid BIGINT      NOT NULL DEFAULT 0,
    days       INT         NOT NULL DEFAULT 0,
    active     BOOLEAN     NOT NULL DEFAULT FALSE,
    expires_at TIMESTAMPTZ,          -- NULL = permanent
    idem_key   TEXT        NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (price_paid >= 0),
    CHECK (days >= 0)
);
CREATE UNIQUE INDEX user_frames_one_active ON user_frames (user_id) WHERE active;
CREATE UNIQUE INDEX user_frames_idem ON user_frames (idem_key) WHERE idem_key <> '';
CREATE INDEX user_frames_by_user ON user_frames (user_id, created_at DESC, id DESC);
CREATE INDEX user_frames_newest ON user_frames (created_at DESC, id DESC);

-- +goose Down
DROP TABLE IF EXISTS user_frames;
DROP TABLE IF EXISTS store_item_prices;

-- +goose Up
-- Store items: what the shop sells under the category tree — avatar frames,
-- VIP passes, entrance effects, chat bubbles. Each item has a preview image
-- (the shop card) and the asset that is worn or played in-app (PNG/WebP for a
-- static frame, SVGA / Lottie JSON / MP4 for an animated one). Assets live in
-- the catalog blob store under "sh/<id>/…".

CREATE TABLE store_items (
    id            BIGINT PRIMARY KEY,
    category_id   BIGINT      NOT NULL REFERENCES store_categories (id) ON DELETE CASCADE,
    kind          TEXT        NOT NULL DEFAULT 'frame', -- frame · vip · entrance · bubble · badge
    title         TEXT        NOT NULL,
    description   TEXT        NOT NULL DEFAULT '',
    coin_price    BIGINT      NOT NULL DEFAULT 0,
    duration_days INT         NOT NULL DEFAULT 0, -- 0 = permanent
    preview_key   TEXT        NOT NULL DEFAULT '',
    preview_mime  TEXT        NOT NULL DEFAULT '',
    asset_key     TEXT        NOT NULL DEFAULT '',
    asset_mime    TEXT        NOT NULL DEFAULT '',
    status        SMALLINT    NOT NULL DEFAULT 1, -- 1 active · 0 inactive
    sort_order    INT         NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (status IN (0, 1)),
    CHECK (coin_price >= 0),
    CHECK (duration_days >= 0),
    CHECK (char_length(trim(title)) > 0)
);
CREATE INDEX store_items_by_category ON store_items (category_id, status, sort_order, id);
CREATE INDEX store_items_newest ON store_items (created_at DESC, id DESC);

-- +goose Down
DROP TABLE IF EXISTS store_items;

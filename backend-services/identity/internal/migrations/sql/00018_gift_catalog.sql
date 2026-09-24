-- +goose Up
-- Gift catalog (categories + gifts) and admin user-list support indexes.

CREATE TABLE gift_categories (
    id          BIGINT PRIMARY KEY,
    title       TEXT        NOT NULL,
    description TEXT        NOT NULL DEFAULT '',
    status      SMALLINT    NOT NULL DEFAULT 1, -- 1 active · 0 inactive
    sort_order  INT         NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (status IN (0, 1)),
    CHECK (char_length(trim(title)) > 0)
);
CREATE INDEX gift_categories_list ON gift_categories (status, sort_order, id);

CREATE TABLE gifts (
    id              BIGINT PRIMARY KEY,
    category_id     BIGINT      NOT NULL REFERENCES gift_categories (id) ON DELETE RESTRICT,
    title           TEXT        NOT NULL,
    description     TEXT        NOT NULL DEFAULT '',
    coin_price      BIGINT      NOT NULL,
    listing_key     TEXT        NOT NULL DEFAULT '', -- thumbnail / list image
    animation_key   TEXT        NOT NULL DEFAULT '', -- png/svg/jpeg/webp/mp4…
    animation_mime  TEXT        NOT NULL DEFAULT '',
    status          SMALLINT    NOT NULL DEFAULT 1, -- 1 active · 0 inactive
    sort_order      INT         NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (status IN (0, 1)),
    CHECK (coin_price >= 0),
    CHECK (char_length(trim(title)) > 0)
);
CREATE INDEX gifts_by_category ON gifts (category_id, status, sort_order, id);
CREATE INDEX gifts_newest ON gifts (created_at DESC, id DESC);
CREATE INDEX gifts_price ON gifts (coin_price, id);
CREATE INDEX gifts_title_lower ON gifts (lower(title) text_pattern_ops);

-- Admin user directory: newest first keyset.
CREATE INDEX IF NOT EXISTS users_created_id ON users (created_at DESC, id DESC);

-- Ensure admin role can manage gifts (superadmin already gets every perm via seed).
INSERT INTO role_permissions (role_id, permission_id)
SELECT 9, id FROM permissions WHERE slug = 'finance.manage_gifts'
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT 10, id FROM permissions WHERE slug = 'finance.manage_gifts'
ON CONFLICT DO NOTHING;

-- +goose Down
DROP TABLE IF EXISTS gifts;
DROP TABLE IF EXISTS gift_categories;
DROP INDEX IF EXISTS users_created_id;

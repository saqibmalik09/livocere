-- +goose Up
-- Branding keys (favicon + default profile) and sticker catalog.

INSERT INTO app_settings (key, value) VALUES
    ('app.favicon_key', '""'),
    ('app.default_avatar_key', '""')
ON CONFLICT (key) DO NOTHING;

INSERT INTO permissions (id, slug, name, category, is_system) VALUES
    (73, 'finance.manage_stickers', 'Manage the sticker catalog', 'finance', TRUE)
ON CONFLICT (id) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT 9, id FROM permissions WHERE slug = 'finance.manage_stickers'
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT 10, id FROM permissions WHERE slug = 'finance.manage_stickers'
ON CONFLICT DO NOTHING;

CREATE TABLE sticker_categories (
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
CREATE INDEX sticker_categories_list ON sticker_categories (status, sort_order, id);

CREATE TABLE stickers (
    id              BIGINT PRIMARY KEY,
    category_id     BIGINT      NOT NULL REFERENCES sticker_categories (id) ON DELETE RESTRICT,
    title           TEXT        NOT NULL,
    description     TEXT        NOT NULL DEFAULT '',
    image_key       TEXT        NOT NULL DEFAULT '',
    status          SMALLINT    NOT NULL DEFAULT 1,
    sort_order      INT         NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (status IN (0, 1)),
    CHECK (char_length(trim(title)) > 0)
);
CREATE INDEX stickers_by_category ON stickers (category_id, status, sort_order, id);
CREATE INDEX stickers_newest ON stickers (created_at DESC, id DESC);
CREATE INDEX stickers_title_lower ON stickers (lower(title) text_pattern_ops);

-- +goose Down
DROP TABLE IF EXISTS stickers;
DROP TABLE IF EXISTS sticker_categories;
DELETE FROM role_permissions WHERE permission_id = 73;
DELETE FROM permissions WHERE id = 73;
DELETE FROM app_settings WHERE key IN ('app.favicon_key', 'app.default_avatar_key');

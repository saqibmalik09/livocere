-- +goose Up
-- Banner tree (nested categories + image) for splash / promo surfaces.
-- Also clarify console permission labels so Roles can assign them clearly.

INSERT INTO permissions (id, slug, name, category, is_system) VALUES
    (74, 'finance.manage_banners', 'Manage banners & splash', 'finance', TRUE)
ON CONFLICT (id) DO NOTHING;

-- Clear names for catalog modules (assignable on Roles).
UPDATE permissions SET name = 'Manage accounts & search', is_system = TRUE
 WHERE slug = 'admin.manage_users';
UPDATE permissions SET name = 'Manage gifts catalog', is_system = TRUE
 WHERE slug = 'finance.manage_gifts';
UPDATE permissions SET name = 'Manage store categories', is_system = TRUE
 WHERE slug = 'finance.manage_store';
UPDATE permissions SET name = 'Manage stickers & options', is_system = TRUE
 WHERE slug = 'finance.manage_stickers';
UPDATE permissions SET name = 'Manage banners & splash', is_system = TRUE
 WHERE slug = 'finance.manage_banners';

-- Ensure Admin + Super Admin can open every console catalog module.
INSERT INTO role_permissions (role_id, permission_id)
SELECT 9, id FROM permissions WHERE slug IN (
    'admin.manage_users',
    'finance.manage_gifts',
    'finance.manage_store',
    'finance.manage_stickers',
    'finance.manage_banners'
)
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT 10, id FROM permissions WHERE slug IN (
    'admin.manage_users',
    'finance.manage_gifts',
    'finance.manage_store',
    'finance.manage_stickers',
    'finance.manage_banners'
)
ON CONFLICT DO NOTHING;

CREATE TABLE banner_categories (
    id          BIGINT PRIMARY KEY,
    parent_id   BIGINT REFERENCES banner_categories (id) ON DELETE CASCADE,
    title       TEXT        NOT NULL,
    description TEXT        NOT NULL DEFAULT '',
    image_key   TEXT        NOT NULL DEFAULT '',
    placement   TEXT        NOT NULL DEFAULT '', -- splash | home | promo | …
    status      SMALLINT    NOT NULL DEFAULT 1,
    sort_order  INT         NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (status IN (0, 1)),
    CHECK (char_length(trim(title)) > 0),
    CHECK (parent_id IS NULL OR parent_id <> id)
);
CREATE INDEX banner_categories_roots ON banner_categories (status, sort_order, id) WHERE parent_id IS NULL;
CREATE INDEX banner_categories_by_parent ON banner_categories (parent_id, sort_order, id);
CREATE INDEX banner_categories_placement ON banner_categories (placement, status, sort_order, id)
    WHERE placement <> '';

-- +goose Down
DROP TABLE IF EXISTS banner_categories;
DELETE FROM role_permissions WHERE permission_id = 74;
DELETE FROM permissions WHERE id = 74;

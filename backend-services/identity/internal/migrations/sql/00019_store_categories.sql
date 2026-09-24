-- +goose Up
-- Store catalog: nested categories (parent → child) for the admin console.

INSERT INTO permissions (id, slug, name, category, is_system) VALUES
    (72, 'finance.manage_store', 'Manage the store catalog', 'finance', TRUE)
ON CONFLICT (id) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT 9, id FROM permissions WHERE slug = 'finance.manage_store'
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT 10, id FROM permissions WHERE slug = 'finance.manage_store'
ON CONFLICT DO NOTHING;

CREATE TABLE store_categories (
    id          BIGINT PRIMARY KEY,
    parent_id   BIGINT REFERENCES store_categories (id) ON DELETE CASCADE,
    title       TEXT        NOT NULL,
    description TEXT        NOT NULL DEFAULT '',
    status      SMALLINT    NOT NULL DEFAULT 1, -- 1 active · 0 inactive
    sort_order  INT         NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (status IN (0, 1)),
    CHECK (char_length(trim(title)) > 0),
    CHECK (parent_id IS NULL OR parent_id <> id)
);
CREATE INDEX store_categories_roots ON store_categories (status, sort_order, id) WHERE parent_id IS NULL;
CREATE INDEX store_categories_by_parent ON store_categories (parent_id, sort_order, id);

-- +goose Down
DROP TABLE IF EXISTS store_categories;
DELETE FROM role_permissions WHERE permission_id = 72;
DELETE FROM permissions WHERE id = 72;

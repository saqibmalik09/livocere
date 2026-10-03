-- +goose Up

-- Released app versions and their gate. A row per shipped version string
-- (e.g. "1.11", "2.11", "3.5"); turning one off blocks every device on that
-- version with its own message and WhatsApp contact. Versions with no row are
-- not gated (never shipped through here, so never blocked).
CREATE TABLE IF NOT EXISTS app_versions (
    id         BIGINT PRIMARY KEY,
    version    TEXT NOT NULL UNIQUE,
    enabled    BOOLEAN NOT NULL DEFAULT TRUE,
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    message    TEXT NOT NULL DEFAULT '',
    whatsapp   TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- At most one default at a time; setting a new default clears the old one in
-- the same write, and this guards against two slipping through.
CREATE UNIQUE INDEX IF NOT EXISTS idx_app_versions_default
    ON app_versions (is_default)
    WHERE is_default;

INSERT INTO permissions (id, slug, name, category, is_system)
VALUES (
    162,
    'app.manage_versions',
    'Manage app versions',
    'admin',
    TRUE
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT r.id, p.id, 4
FROM permissions p,
     (VALUES (9), (10)) AS r(id)
WHERE p.slug = 'app.manage_versions'
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down

DELETE FROM user_permissions
WHERE permission_id = 162;

DELETE FROM role_permissions
WHERE permission_id = 162;

DELETE FROM permissions
WHERE id = 162;

DROP TABLE IF EXISTS app_versions;

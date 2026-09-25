-- +goose Up
-- Console "Live" page: list every open broadcast (audio / video / PK), see
-- who is inside, and end one. Ending itself is guarded by the existing
-- live.end_any (00002); this permission opens the page and the rosters.

INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 76, 'admin.manage_live', 'Monitor live broadcasts', 'admin', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'admin.manage_live');

INSERT INTO role_permissions (role_id, permission_id)
SELECT 9, id FROM permissions WHERE slug IN ('admin.manage_live', 'live.end_any')
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT 10, id FROM permissions WHERE slug IN ('admin.manage_live', 'live.end_any')
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM role_permissions WHERE permission_id = (SELECT id FROM permissions WHERE slug = 'admin.manage_live');
DELETE FROM permissions WHERE slug = 'admin.manage_live';

-- +goose Up
-- Repair: 00029 first shipped with permission id 74, which banners already
-- owns (00022). ON CONFLICT (id) DO NOTHING left finance.manage_levels
-- missing, so Admin / Super Admin never got the Levels sidebar items.
-- Idempotent for fresh installs that already got id 75 from the fixed 00029.

INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 75, 'finance.manage_levels', 'Manage gifting levels', 'finance', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'finance.manage_levels');

INSERT INTO role_permissions (role_id, permission_id)
SELECT 9, id FROM permissions WHERE slug = 'finance.manage_levels'
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT 10, id FROM permissions WHERE slug = 'finance.manage_levels'
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM role_permissions WHERE permission_id = (SELECT id FROM permissions WHERE slug = 'finance.manage_levels');
DELETE FROM permissions WHERE slug = 'finance.manage_levels';

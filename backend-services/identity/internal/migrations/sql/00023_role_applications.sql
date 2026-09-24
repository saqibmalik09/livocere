-- +goose Up
-- Screenshots off by default; role applications stay gated by admin.assign_roles.

ALTER TABLE profiles
    ALTER COLUMN allow_screenshots SET DEFAULT FALSE;

UPDATE permissions SET name = 'Role applications (assign & upline)'
 WHERE slug = 'admin.assign_roles';

-- Ensure Admin can assign roles (seed already grants it; keep idempotent).
INSERT INTO role_permissions (role_id, permission_id)
SELECT 9, id FROM permissions WHERE slug = 'admin.assign_roles'
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT 10, id FROM permissions WHERE slug = 'admin.assign_roles'
ON CONFLICT DO NOTHING;

-- +goose Down
ALTER TABLE profiles
    ALTER COLUMN allow_screenshots SET DEFAULT TRUE;
UPDATE permissions SET name = 'Assign roles to accounts'
 WHERE slug = 'admin.assign_roles';

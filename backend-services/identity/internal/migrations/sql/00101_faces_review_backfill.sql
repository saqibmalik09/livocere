-- +goose Up
-- Face verification review: ensure faces.review exists and is held by the
-- same roles that approve requests (plus admin / administrator). Branding
-- cleanup had removed the console UI; grants can also be missing on older
-- DBs if 00067 never applied or role_permissions were trimmed.

INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 183, 'faces.review', 'Review face verifications (view images, approve, reject)', 'requests', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'faces.review');

-- Admin (9) and Administrator (10) at platform reach.
INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT r.id, p.id, 4
FROM permissions p, (VALUES (9), (10)) AS r(id)
WHERE p.slug = 'faces.review'
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- Every role that can approve requests also reviews faces (same console group).
INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT rp.role_id, face.id, COALESCE(NULLIF(rp.reach, 0), 4)
FROM role_permissions rp
JOIN permissions approve ON approve.id = rp.permission_id AND approve.slug = 'requests.approve'
JOIN permissions face ON face.slug = 'faces.review'
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down
-- Keep the permission; only drop the backfill copies that mirror requests.approve
-- beyond the original (9)/(10) grant from 00067.
DELETE FROM role_permissions
WHERE permission_id = (SELECT id FROM permissions WHERE slug = 'faces.review')
  AND role_id NOT IN (9, 10)
  AND role_id IN (
    SELECT rp.role_id
    FROM role_permissions rp
    JOIN permissions p ON p.id = rp.permission_id AND p.slug = 'requests.approve'
  );

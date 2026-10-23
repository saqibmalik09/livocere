-- +goose Up
-- The seeded Administrator role (id 10) is the platform owner and must hold
-- every permission at platform reach. The original seed (00002) did
-- `SELECT 10, id FROM permissions`, but later migrations often insert new
-- permissions and only attach a subset (e.g. 00062 granted sellers.manage /
-- sellers.view to Admin+Administrator, never sellers.send). Escalation then
-- blocks the owner from granting what they do not hold.
--
-- Re-assert the invariant for every permission currently in the catalog.
-- Future permissions are attached in CreatePermission (Go) the same way.
INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT 10, p.id, 4
FROM permissions p
ON CONFLICT (role_id, permission_id) DO UPDATE
  SET reach = EXCLUDED.reach;

-- +goose Down
-- Do not strip Administrator permissions on down: other migrations and
-- dashboard edits may have added the same rows independently. Leaving them
-- is safe; a down that deleted would lock the owner out of the console.
SELECT 1;

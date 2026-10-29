-- 00068: Administrator (role 10) holds the whole permission catalog.
--
-- Permissions are added by migrations that attach them to the roles that need
-- them, and role 10 was missed more than once (voice.mic went to the default
-- User role in 00051, sellers.send to nobody in 00062). The owner then hit
-- "You cannot grant <slug> because you do not hold it platform-wide yourself"
-- on the Roles screen, with no account left that could grant it.
--
-- This backfills the existing catalog so the Roles screen shows the owner's
-- real set. Permissions added after this migration are covered at resolve
-- time by authz.expandPlatformAdministrator, so no further backfill is needed.

-- +goose Up
INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT 10, p.id, 4
FROM permissions p
ON CONFLICT (role_id, permission_id) DO UPDATE SET reach = 4;

-- +goose Down
-- Intentionally empty: earlier migrations own individual role 10 rows, so
-- deleting the catalog here would strip grants this migration did not create
-- and lock every operator out of the console.
SELECT 1;

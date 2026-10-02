-- 00052: Live, Go Live and Chat become permissions, like screen capture.
--
-- Nothing here is a hardcoded list in app code: each surface asks the engine
-- for one slug, so a dashboard tick on a role — or one direct grant on one
-- account — is the whole switch. A direct DENY still outranks any role, so a
-- single person can be cut off from a feature their role allows.
--
--   live.view             see the Live tab in Home and watch broadcasts
--   live.go_live          the Go Live option in Create (slug already existed)
--   chat.use              the chat module: inbox, DMs, sending
--   access.manage_features who may change the four feature switches
--
-- Default: the plain User role (1) holds none of them, so a new account can
-- neither see Live, go live, nor chat until a role or a grant says so.

-- +goose Up
INSERT INTO permissions (id, slug, name, category, is_system) VALUES
    (154, 'live.view',              'See and watch Live',               'live',  TRUE),
    (155, 'chat.use',               'Use chat and direct messages',     'chat',  TRUE),
    (156, 'access.manage_features', 'Change Live / Chat / capture access', 'admin', TRUE)
ON CONFLICT (id) DO NOTHING;

-- Watching Live: hosts, the moderation roles that police rooms, agencies,
-- country heads and admins.
INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT r.id, p.id, 4
FROM permissions p, (VALUES (2), (3), (4), (5), (6), (7), (9), (10)) AS r(id)
WHERE p.slug = 'live.view'
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- Going live: hosts already carry live.go_live from the original seed; add the
-- roles that run the platform so they can test and demo.
INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT r.id, p.id, 4
FROM permissions p, (VALUES (2), (4), (5), (7), (9), (10)) AS r(id)
WHERE p.slug = 'live.go_live'
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- Chat: same set as watching Live.
INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT r.id, p.id, 4
FROM permissions p, (VALUES (2), (3), (4), (5), (6), (7), (9), (10)) AS r(id)
WHERE p.slug = 'chat.use'
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- Only admin / administrator may move these switches at first; it is a normal
-- permission, so it can be handed to another role from the Roles screen.
INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT r.id, p.id, 4
FROM permissions p, (VALUES (9), (10)) AS r(id)
WHERE p.slug = 'access.manage_features'
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down
DELETE FROM user_permissions WHERE permission_id IN (154, 155, 156);
DELETE FROM role_permissions WHERE permission_id IN (154, 155, 156);
DELETE FROM permissions WHERE id IN (154, 155, 156);
-- live.go_live stays in the catalog (it predates this migration); drop only
-- the grants this migration added.
DELETE FROM role_permissions
 WHERE permission_id = (SELECT id FROM permissions WHERE slug = 'live.go_live')
   AND role_id IN (4, 5, 7, 9, 10);

-- 00051: screen-capture control + in-app moderation permissions.
--
-- The app blocks screenshots / screen recording (FLAG_SECURE) unless the
-- session holds screen.capture. The permission is data: give it to a role on
-- the Roles screen, or to one person with a direct grant — and a direct DENY
-- revokes it even when a role would allow it.
--
-- voice.mic sits on the default User role so everybody can open a mic; a
-- moderator disables one person's mic with a direct deny (deny always wins).
--
-- mod.app_users gates the in-app moderation screen: search a user, warn,
-- disable mic, block / unblock. screen.capture.manage gates capture grants.

-- +goose Up
INSERT INTO permissions (id, slug, name, category, is_system) VALUES
    (150, 'screen.capture',        'Screenshot & screen recording', 'moderation', TRUE),
    (151, 'screen.capture.manage', 'Allow or revoke screen capture', 'moderation', TRUE),
    (152, 'mod.app_users',         'Moderate users in app (warn, mic, block)', 'moderation', TRUE),
    (153, 'voice.mic',             'Use the microphone (live & calls)', 'moderation', TRUE)
ON CONFLICT (id) DO NOTHING;

-- Only admin / administrator manage capture and moderate from the app by
-- default. Any other role can be given these from the dashboard Roles screen.
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM permissions p, (VALUES (9), (10)) AS r(id)
WHERE p.slug IN ('screen.capture', 'screen.capture.manage', 'mod.app_users')
ON CONFLICT DO NOTHING;

-- Every account holds the default User role (id 1), so this turns the mic on
-- for everyone; a per-user direct deny switches one person off.
INSERT INTO role_permissions (role_id, permission_id)
SELECT 1, id FROM permissions WHERE slug = 'voice.mic'
ON CONFLICT DO NOTHING;

-- Carry the legacy per-profile boolean into the engine as direct allows so
-- nobody who was already permitted loses capture on deploy.
INSERT INTO user_permissions (user_id, permission_id, scope_type, scope_id, allow)
SELECT pr.user_id, pm.id, 1, 0, TRUE
FROM profiles pr
JOIN permissions pm ON pm.slug = 'screen.capture'
WHERE pr.allow_screenshots = TRUE
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM user_permissions WHERE permission_id IN (150, 151, 152, 153);
DELETE FROM role_permissions WHERE permission_id IN (150, 151, 152, 153);
DELETE FROM permissions WHERE id IN (150, 151, 152, 153);

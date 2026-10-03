-- 00054: the bottom-nav surfaces become permissions too, each on its own
-- switch on the Feature access screen — alongside the existing live.view,
-- live.go_live, chat.use and screen.capture.
--
--   home.view    the Home tab in the bottom bar (feed). live.view still gates
--                only the Live lane inside Home, independently of this.
--   create.use   the Create (+) tab
--   post.create  the Post lane inside Create (camera / upload)
--   inbox.view   the Inbox tab (chat.use still gates only the Chats lane inside)
--
-- These are core navigation, so they are ON for everyone by default via the
-- universally-held User role (id 1). An admin turns one OFF on a role to hide
-- that surface from its members; turning it off on User hides it platform-wide.

-- +goose Up
INSERT INTO permissions (id, slug, name, category, is_system) VALUES
    (158, 'home.view',   'See the Home tab',        'nav', TRUE),
    (159, 'create.use',  'Use the Create tab',      'nav', TRUE),
    (160, 'post.create', 'Create posts',            'nav', TRUE),
    (161, 'inbox.view',  'See the Inbox tab',       'nav', TRUE)
ON CONFLICT (id) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT 1, p.id, 4
FROM permissions p
WHERE p.slug IN ('home.view', 'create.use', 'post.create', 'inbox.view')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down
DELETE FROM user_permissions WHERE permission_id IN (158, 159, 160, 161);
DELETE FROM role_permissions WHERE permission_id IN (158, 159, 160, 161);
DELETE FROM permissions WHERE id IN (158, 159, 160, 161);

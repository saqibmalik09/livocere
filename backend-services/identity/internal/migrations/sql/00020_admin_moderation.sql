-- +goose Up
-- Admin moderation: per-user screenshot gate; give Admin wallet adjust.

ALTER TABLE profiles
    ADD COLUMN IF NOT EXISTS allow_screenshots BOOLEAN NOT NULL DEFAULT TRUE;

INSERT INTO role_permissions (role_id, permission_id)
SELECT 9, id FROM permissions WHERE slug IN (
    'finance.adjust_wallet',
    'mod.ban_user',
    'mod.ban_device',
    'mod.view_user_detail'
)
ON CONFLICT DO NOTHING;

-- +goose Down
ALTER TABLE profiles DROP COLUMN IF EXISTS allow_screenshots;

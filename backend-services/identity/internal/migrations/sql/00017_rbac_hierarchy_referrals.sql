-- +goose Up
-- Role hierarchy (upline), referral codes, and referral settings for the admin console.

ALTER TABLE roles
    ADD COLUMN IF NOT EXISTS parent_role_id SMALLINT REFERENCES roles (id) ON DELETE SET NULL;

ALTER TABLE permissions
    ADD COLUMN IF NOT EXISTS is_system BOOLEAN NOT NULL DEFAULT FALSE;

UPDATE permissions SET is_system = TRUE WHERE id <= 71 AND is_system = FALSE;

-- Which downline roles may redeem a referral code issued by holders of role_id.
CREATE TABLE IF NOT EXISTS role_referral_targets (
    role_id        SMALLINT NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    target_role_id SMALLINT NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    PRIMARY KEY (role_id, target_role_id),
    CHECK (role_id <> target_role_id)
);

-- One referral code per (user, role) — length comes from app_settings.
CREATE TABLE IF NOT EXISTS referral_codes (
    id         BIGINT PRIMARY KEY,
    user_id    BIGINT   NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role_id    SMALLINT NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    code       TEXT     NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, role_id)
);
CREATE UNIQUE INDEX IF NOT EXISTS referral_codes_code_key ON referral_codes (code);
CREATE INDEX IF NOT EXISTS referral_codes_by_role ON referral_codes (role_id, user_id);

-- Who joined under whom (and as which role) via a referral code.
CREATE TABLE IF NOT EXISTS user_referrals (
    user_id     BIGINT PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    referred_by BIGINT   NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role_id     SMALLINT NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    code_used   TEXT     NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS user_referrals_by_upline
    ON user_referrals (referred_by, created_at DESC, user_id);

INSERT INTO permissions (id, slug, name, category, is_system) VALUES
    (68, 'admin.view_network', 'See downline network', 'admin', TRUE)
ON CONFLICT (id) DO NOTHING;

-- Admin can manage roles/permissions and see network; keep fail-closed elsewhere.
INSERT INTO role_permissions (role_id, permission_id)
SELECT 9, id FROM permissions WHERE slug IN
    ('admin.manage_roles', 'admin.manage_permissions', 'admin.view_network')
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT 10, id FROM permissions WHERE slug = 'admin.view_network'
ON CONFLICT DO NOTHING;

-- Default: agency codes can onboard hosts; admin codes can onboard agencies.
INSERT INTO role_referral_targets (role_id, target_role_id) VALUES
    (9, 4),  -- admin → agency
    (4, 2)   -- agency → host
ON CONFLICT DO NOTHING;

UPDATE roles SET parent_role_id = 9 WHERE id = 4 AND parent_role_id IS NULL; -- agency reports to admin
UPDATE roles SET parent_role_id = 4 WHERE id = 2 AND parent_role_id IS NULL; -- host reports to agency

INSERT INTO app_settings (key, value) VALUES
    ('referral.code_length', '5')
ON CONFLICT (key) DO NOTHING;

-- +goose Down
DELETE FROM app_settings WHERE key = 'referral.code_length';
DELETE FROM role_permissions WHERE permission_id = 68;
DELETE FROM permissions WHERE id = 68;
DROP TABLE IF EXISTS user_referrals;
DROP TABLE IF EXISTS referral_codes;
DROP TABLE IF EXISTS role_referral_targets;
ALTER TABLE permissions DROP COLUMN IF EXISTS is_system;
ALTER TABLE roles DROP COLUMN IF EXISTS parent_role_id;

-- +goose Up
-- Optional My Bag grants for new signups and for holders of a chosen role.
-- Each row is one item (frame, VIP, entrance, badge, bubble) for X days;
-- expires_at on user_frames is the clock. Grants use source signup|role and
-- an idem_key so a retry never doubles the same pack.

CREATE TABLE IF NOT EXISTS reward_rules (
    id         BIGINT      PRIMARY KEY,
    trigger    TEXT        NOT NULL,
    role_id    SMALLINT    REFERENCES roles (id) ON DELETE CASCADE,
    item_id    BIGINT      NOT NULL REFERENCES store_items (id) ON DELETE CASCADE,
    days       INT         NOT NULL DEFAULT 0,
    enabled    BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (trigger IN ('signup', 'role')),
    CHECK (days >= 0 AND days <= 3650),
    CHECK (
        (trigger = 'signup' AND role_id IS NULL)
        OR (trigger = 'role' AND role_id IS NOT NULL)
    )
);
CREATE UNIQUE INDEX IF NOT EXISTS reward_rules_one
    ON reward_rules (trigger, COALESCE(role_id, 0), item_id);
CREATE INDEX IF NOT EXISTS reward_rules_trigger ON reward_rules (trigger, role_id, id);

-- Role-member pages for “who is eligible / who already got it”.
CREATE INDEX IF NOT EXISTS user_roles_by_role_user
    ON user_roles (role_id, user_id)
    WHERE scope_type = 1 AND scope_id = 0;

CREATE INDEX IF NOT EXISTS user_frames_source_id
    ON user_frames (source, id DESC)
    WHERE source IN ('signup', 'role');

-- +goose Down
DROP INDEX IF EXISTS user_frames_source_id;
DROP INDEX IF EXISTS user_roles_by_role_user;
DROP TABLE IF EXISTS reward_rules;

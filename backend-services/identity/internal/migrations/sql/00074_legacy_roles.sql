-- +goose Up
-- Legacy role import: carries role holders of the previous (Laravel/MySQL)
-- app into this one by email. Self-contained and removable — nothing in the
-- role engine, authz or auth reads these tables; a sweeper in
-- internal/legacyroles matches claims to accounts and opens ordinary
-- role_requests through the engine's own path.
--
--   legacy_role_map     old role_type -> live role id, set in the dashboard.
--                       A row with role_id NULL or enabled FALSE is ignored,
--                       so nothing is placed until an operator maps it.
--   legacy_role_claims  one row per (old user, old role_type), loaded from
--                       the dump by tools/legacy_roles/load_dump.py.

CREATE TABLE IF NOT EXISTS legacy_role_map (
    legacy_role TEXT        PRIMARY KEY,
    role_id     SMALLINT    REFERENCES roles (id),
    enabled     BOOLEAN     NOT NULL DEFAULT FALSE,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS legacy_role_claims (
    id                    BIGSERIAL   PRIMARY KEY,
    legacy_user_id        BIGINT      NOT NULL,
    legacy_role           TEXT        NOT NULL,
    legacy_status         TEXT        NOT NULL DEFAULT '',   -- Approved | Pending in the old app
    email                 TEXT        NOT NULL,
    full_name             TEXT        NOT NULL DEFAULT '',
    legacy_code           TEXT        NOT NULL DEFAULT '',   -- old users.code (upline key for children)
    legacy_parent_user_id BIGINT,                             -- old users.id of the upline, when it resolved
    agency_name           TEXT        NOT NULL DEFAULT '',
    whatsapp              TEXT        NOT NULL DEFAULT '',
    user_id               BIGINT,                             -- matched account here
    parent_membership_id  BIGINT,                             -- upline membership the request was opened under
    request_id            BIGINT,
    membership_id         BIGINT,
    -- 1 waiting_user · 2 waiting_map · 3 waiting_upline · 4 requested · 5 active · 6 skipped
    state                 SMALLINT    NOT NULL DEFAULT 1,
    note                  TEXT        NOT NULL DEFAULT '',
    attempts              INT         NOT NULL DEFAULT 0,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (legacy_user_id, legacy_role)
);
CREATE INDEX IF NOT EXISTS legacy_role_claims_email  ON legacy_role_claims (lower(email));
CREATE INDEX IF NOT EXISTS legacy_role_claims_state  ON legacy_role_claims (state, id);
CREATE INDEX IF NOT EXISTS legacy_role_claims_user   ON legacy_role_claims (user_id) WHERE user_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS legacy_role_claims_legacy ON legacy_role_claims (legacy_user_id);

-- Master switch, off: the sweeper does nothing until an operator turns it on,
-- and nothing again once it is turned off after the backup is consumed.
INSERT INTO app_settings (key, value) VALUES ('legacy_roles.enabled', 'false')
ON CONFLICT (key) DO NOTHING;

-- +goose Down
DELETE FROM app_settings WHERE key = 'legacy_roles.enabled';
DROP TABLE IF EXISTS legacy_role_claims;
DROP TABLE IF EXISTS legacy_role_map;

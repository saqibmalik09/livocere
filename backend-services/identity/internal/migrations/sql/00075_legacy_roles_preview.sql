-- +goose Up
-- Legacy import, second cut.
--
--   legacy_role_map   per old role: how to place ("send for approval" or
--                     "approve now", recorded with who chose it).
--   legacy_role_claims  operator skip (excluded) and a "reverted" state so a
--                     run can be undone and seen as undone.
--   legacy_balances   old wallet per old user: coins -> coins and
--                     beans -> diamonds, credited through the ledger as one
--                     idempotent adjustment per person; separate switch, run,
--                     skip and revert from the roles.

ALTER TABLE legacy_role_map
    ADD COLUMN IF NOT EXISTS auto_approve    BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS auto_approve_by BIGINT;

ALTER TABLE legacy_role_claims
    ADD COLUMN IF NOT EXISTS excluded    BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS reverted_at TIMESTAMPTZ,
    -- bumped on every revert so a re-run opens a fresh request instead of
    -- replaying the cancelled one through the idempotency key
    ADD COLUMN IF NOT EXISTS generation  INT NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS legacy_balances (
    legacy_user_id BIGINT      PRIMARY KEY,
    email          TEXT        NOT NULL,
    full_name      TEXT        NOT NULL DEFAULT '',
    legacy_role    TEXT        NOT NULL DEFAULT '',   -- old role_type when the person held one
    coins          BIGINT      NOT NULL DEFAULT 0,    -- old coins  -> coins
    beans          BIGINT      NOT NULL DEFAULT 0,    -- old beans  -> diamonds
    user_id        BIGINT,
    -- 1 waiting_user · 2 ready · 3 credited · 4 reverted · 5 skipped
    state          SMALLINT    NOT NULL DEFAULT 1,
    excluded       BOOLEAN     NOT NULL DEFAULT FALSE,
    note           TEXT        NOT NULL DEFAULT '',
    credited_at    TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS legacy_balances_email ON legacy_balances (lower(email));
CREATE INDEX IF NOT EXISTS legacy_balances_state ON legacy_balances (state, legacy_user_id);

INSERT INTO app_settings (key, value) VALUES ('legacy_balances.enabled', 'false')
ON CONFLICT (key) DO NOTHING;

-- +goose Down
DELETE FROM app_settings WHERE key = 'legacy_balances.enabled';
DROP TABLE IF EXISTS legacy_balances;
ALTER TABLE legacy_role_claims DROP COLUMN IF EXISTS generation, DROP COLUMN IF EXISTS reverted_at, DROP COLUMN IF EXISTS excluded;
ALTER TABLE legacy_role_map DROP COLUMN IF EXISTS auto_approve_by, DROP COLUMN IF EXISTS auto_approve;

-- +goose Up
-- Target salary: a fixed diamond amount when a downline of admin-picked
-- roles hits a simple bar — "in one Agency, X Hosts together received Y".
-- Roles are never hardcoded; each program picks who earns, what a team is,
-- and who inside that team counts. Separate from role commission (that stays
-- a percentage). Defaults pay nothing until an admin creates a program.

CREATE TABLE IF NOT EXISTS salary_programs (
    id                BIGINT       PRIMARY KEY,
    label             TEXT         NOT NULL,
    enabled           BOOLEAN      NOT NULL DEFAULT FALSE,
    role_ids          SMALLINT[]   NOT NULL DEFAULT '{}',  -- who earns (pick existing roles)
    unit_role_ids     SMALLINT[]   NOT NULL DEFAULT '{}',  -- what a "team" is (e.g. Agency); empty = every downline seat
    member_role_ids   SMALLINT[]   NOT NULL DEFAULT '{}',  -- who inside a team counts (e.g. Host); empty = everyone in it
    unit_depth        SMALLINT     NOT NULL DEFAULT 5,     -- earner → team
    member_depth      SMALLINT     NOT NULL DEFAULT 1,     -- team → members (0 = the team itself)
    min_members       INTEGER      NOT NULL DEFAULT 3,     -- X hosts
    min_diamonds      BIGINT       NOT NULL DEFAULT 0,     -- Y diamonds those hosts received together
    period_kind       TEXT         NOT NULL DEFAULT 'month',
    source            TEXT         NOT NULL DEFAULT 'gifts',
    claim_required    BOOLEAN      NOT NULL DEFAULT TRUE,
    auto_claim_day    SMALLINT     NOT NULL DEFAULT 0,
    claim_expiry_days INTEGER      NOT NULL DEFAULT 0,
    archived_at       TIMESTAMPTZ,
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CHECK (period_kind IN ('day', 'week', 'month')),
    CHECK (source IN ('gifts', 'paid_contact', 'both')),
    CHECK (unit_depth >= 1 AND unit_depth <= 10),
    CHECK (member_depth >= 0 AND member_depth <= 10),
    CHECK (min_members >= 0 AND min_members <= 100000),
    CHECK (min_diamonds >= 0),
    CHECK (auto_claim_day >= 0 AND auto_claim_day <= 31),
    CHECK (claim_expiry_days >= 0)
);

-- One salary step: hit this many teams AND this many Active teams → this amount.
-- One row is enough ("10 active agencies = 50,000"). Extra rows are optional ladders.
CREATE TABLE IF NOT EXISTS salary_tiers (
    id          BIGINT  PRIMARY KEY,
    program_id  BIGINT  NOT NULL REFERENCES salary_programs(id) ON DELETE CASCADE,
    min_units   INTEGER NOT NULL DEFAULT 0,
    min_active  INTEGER NOT NULL DEFAULT 0,
    amount      BIGINT  NOT NULL,
    CHECK (min_units >= 0 AND min_units <= 100000),
    CHECK (min_active >= 0 AND min_active <= 100000),
    CHECK (amount >= 0)
);
CREATE INDEX IF NOT EXISTS salary_tiers_program ON salary_tiers (program_id, min_active, min_units);

CREATE TABLE IF NOT EXISTS salary_periods (
    id                  BIGINT      PRIMARY KEY,
    program_id          BIGINT      NOT NULL,
    user_id             BIGINT      NOT NULL,
    period_key          TEXT        NOT NULL,
    label               TEXT        NOT NULL DEFAULT '',
    unit_count          INTEGER     NOT NULL DEFAULT 0,
    active_count        INTEGER     NOT NULL DEFAULT 0,
    diamonds            BIGINT      NOT NULL DEFAULT 0,
    amount              BIGINT      NOT NULL DEFAULT 0,
    status              TEXT        NOT NULL,
    expires_at          TIMESTAMPTZ,
    claimed_at          TIMESTAMPTZ,
    claim_ref           TEXT        NOT NULL DEFAULT '',
    finalized_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (program_id, user_id, period_key),
    CHECK (status IN ('claimable', 'claimed', 'paid', 'expired', 'void')),
    CHECK (unit_count >= 0 AND active_count >= 0 AND diamonds >= 0 AND amount >= 0)
);
CREATE INDEX IF NOT EXISTS salary_periods_user ON salary_periods (user_id, finalized_at DESC);
CREATE INDEX IF NOT EXISTS salary_periods_claim ON salary_periods (user_id, status) WHERE status = 'claimable';

-- Snapshot of each team at close, so history does not re-query the live tree.
CREATE TABLE IF NOT EXISTS salary_period_units (
    period_id    BIGINT  NOT NULL REFERENCES salary_periods(id) ON DELETE CASCADE,
    unit_user_id BIGINT  NOT NULL,
    members      INTEGER NOT NULL DEFAULT 0,
    diamonds     BIGINT  NOT NULL DEFAULT 0,
    active       BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (period_id, unit_user_id)
);

CREATE TABLE IF NOT EXISTS salary_finalized (
    program_id   BIGINT      NOT NULL,
    period_key   TEXT        NOT NULL,
    finalized_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (program_id, period_key)
);

INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 199, 'salary.manage', 'Configure target salary programs and view periods', 'finance', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'salary.manage');

INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT r.id, p.id, 4
FROM permissions p, (VALUES (9), (10)) AS r(id)
WHERE p.slug = 'salary.manage'
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down
DELETE FROM role_permissions WHERE permission_id = 199;
DELETE FROM permissions WHERE id = 199;
DROP TABLE IF EXISTS salary_finalized;
DROP TABLE IF EXISTS salary_period_units;
DROP TABLE IF EXISTS salary_periods;
DROP TABLE IF EXISTS salary_tiers;
DROP TABLE IF EXISTS salary_programs;

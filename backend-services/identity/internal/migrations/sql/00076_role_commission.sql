-- +goose Up
-- Role commission programs: users holding admin-selected roles earn a tiered
-- percentage of the gift diamonds their direct downline hosts receive each
-- period. The commission is platform-funded extra — the host's own payout is
-- never touched. Finalized periods are immutable snapshots: editing a
-- program's tiers or settings only affects periods that close afterwards.

-- One labelled program per upline scheme ("Agency commission", …). role_ids
-- is the admin-picked set of beneficiary roles (never hardcoded); an empty
-- counted_role_ids means every downline member counts.
CREATE TABLE IF NOT EXISTS commission_programs (
    id                BIGINT       PRIMARY KEY,
    label             TEXT         NOT NULL,
    enabled           BOOLEAN      NOT NULL DEFAULT FALSE,
    role_ids          SMALLINT[]   NOT NULL DEFAULT '{}',
    counted_role_ids  SMALLINT[]   NOT NULL DEFAULT '{}',
    max_depth         SMALLINT     NOT NULL DEFAULT 1,     -- 1 = direct children
    period_kind       TEXT         NOT NULL DEFAULT 'month',
    claim_required    BOOLEAN      NOT NULL DEFAULT TRUE,  -- false: credit wallet at finalize
    auto_claim_day    SMALLINT     NOT NULL DEFAULT 0,     -- business-calendar day of month; 0 = off
    claim_expiry_days INTEGER      NOT NULL DEFAULT 0,     -- days a claim stays open; 0 = never expires
    archived_at       TIMESTAMPTZ,                         -- soft delete; history stays
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CHECK (period_kind IN ('day', 'week', 'month')),
    CHECK (max_depth >= 1 AND max_depth <= 10),
    CHECK (auto_claim_day >= 0 AND auto_claim_day <= 31),
    CHECK (claim_expiry_days >= 0)
);

-- Tier table: the beneficiary's rate for one host is picked by that host's
-- period diamonds. max_diamonds = 0 means no upper bound; bounds inclusive.
CREATE TABLE IF NOT EXISTS commission_tiers (
    id           BIGINT  PRIMARY KEY,
    program_id   BIGINT  NOT NULL REFERENCES commission_programs(id) ON DELETE CASCADE,
    min_diamonds BIGINT  NOT NULL,
    max_diamonds BIGINT  NOT NULL DEFAULT 0,
    rate_bps     INTEGER NOT NULL,
    CHECK (min_diamonds >= 0),
    CHECK (max_diamonds = 0 OR max_diamonds >= min_diamonds),
    CHECK (rate_bps >= 0 AND rate_bps <= 10000)
);
CREATE INDEX IF NOT EXISTS commission_tiers_program ON commission_tiers (program_id, min_diamonds);

-- One finalized period per beneficiary: an immutable snapshot of what the
-- program's tiers said when the period closed. status: claimable (waiting
-- for the user), claimed (user claimed), paid (credited without a claim),
-- expired (claim window lapsed), void (admin reversal).
CREATE TABLE IF NOT EXISTS commission_periods (
    id                  BIGINT      PRIMARY KEY,
    program_id          BIGINT      NOT NULL,
    user_id             BIGINT      NOT NULL,
    period_key          TEXT        NOT NULL,       -- m:2026-10 / w:2026-09-29 / d:2026-10-03
    label               TEXT        NOT NULL,       -- program label at finalize time
    base_diamonds       BIGINT      NOT NULL DEFAULT 0,
    commission_diamonds BIGINT      NOT NULL DEFAULT 0,
    host_count          INTEGER     NOT NULL DEFAULT 0,
    status              TEXT        NOT NULL,
    finalized_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at          TIMESTAMPTZ,
    claimed_at          TIMESTAMPTZ,
    claim_ref           TEXT,
    UNIQUE (program_id, user_id, period_key),
    CHECK (status IN ('claimable', 'claimed', 'paid', 'expired', 'void'))
);
CREATE INDEX IF NOT EXISTS commission_periods_user ON commission_periods (user_id, id DESC);
CREATE INDEX IF NOT EXISTS commission_periods_program ON commission_periods (program_id, id DESC);
CREATE INDEX IF NOT EXISTS commission_periods_due_expiry ON commission_periods (expires_at)
    WHERE status = 'claimable' AND expires_at IS NOT NULL;

-- Per-host breakdown of one finalized period ("which host earned me what").
CREATE TABLE IF NOT EXISTS commission_period_hosts (
    period_id           BIGINT  NOT NULL REFERENCES commission_periods(id) ON DELETE CASCADE,
    host_user_id        BIGINT  NOT NULL,
    diamonds            BIGINT  NOT NULL,
    rate_bps            INTEGER NOT NULL,
    commission_diamonds BIGINT  NOT NULL,
    PRIMARY KEY (period_id, host_user_id)
);

-- Finalizer bookkeeping: a (program, period) pair appears here only after
-- every beneficiary of that period has been written, so a crash mid-run
-- re-processes the period (period rows are idempotent on their UNIQUE key).
CREATE TABLE IF NOT EXISTS commission_finalized (
    program_id   BIGINT      NOT NULL,
    period_key   TEXT        NOT NULL,
    finalized_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (program_id, period_key)
);

INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 185, 'commission.manage', 'Configure role commission programs and view periods', 'finance', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'commission.manage');

INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT r.id, p.id, 4
FROM permissions p, (VALUES (9), (10)) AS r(id)
WHERE p.slug = 'commission.manage'
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down
DELETE FROM role_permissions WHERE permission_id = 185;
DELETE FROM permissions WHERE id = 185;
DROP TABLE IF EXISTS commission_finalized;
DROP TABLE IF EXISTS commission_period_hosts;
DROP TABLE IF EXISTS commission_periods;
DROP TABLE IF EXISTS commission_tiers;
DROP TABLE IF EXISTS commission_programs;

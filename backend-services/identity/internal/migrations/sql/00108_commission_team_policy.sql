-- +goose Up
-- Role-commission policy knobs, per program (Agency vs OT manager vs …).
--
-- 00076 paid a *per-host* rate: each downline member's own diamonds picked a
-- band, so one big host could pay 20% while the rest of the same agency paid
-- 4%. The product rule for Agency is one level, one percentage, applied to
-- every host and to sending that lands on the Agency ID itself. Other roles
-- keep the old per-host behaviour until an operator switches them.
--
-- rate_basis  host = each member's own diamonds pick a rate (legacy)
--             team = the earner's TEAM total picks ONE rate for every member
-- include_self  count gifts/earnings received on the earner's own id
-- payout_kind   period = pay when the level window closes (legacy)
--               daily  = pay each live-time day at the current level rate
-- level_lock    team only: hold last window's level for the whole next
--               window; if this window misses the target, next window drops.

ALTER TABLE commission_programs
    ADD COLUMN IF NOT EXISTS rate_basis   TEXT    NOT NULL DEFAULT 'host',
    ADD COLUMN IF NOT EXISTS include_self BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS payout_kind  TEXT    NOT NULL DEFAULT 'period',
    ADD COLUMN IF NOT EXISTS level_lock   BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'commission_programs_rate_basis'
    ) THEN
        ALTER TABLE commission_programs
            ADD CONSTRAINT commission_programs_rate_basis
            CHECK (rate_basis IN ('host', 'team'));
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'commission_programs_payout_kind'
    ) THEN
        ALTER TABLE commission_programs
            ADD CONSTRAINT commission_programs_payout_kind
            CHECK (payout_kind IN ('period', 'daily'));
    END IF;
END
$$;
-- +goose StatementEnd

-- Held level for one beneficiary in one level-window (m:2026-12, …).
-- Daily payouts look this up so every host is paid the same locked rate;
-- the row for the NEXT window is written when the current window closes.
CREATE TABLE IF NOT EXISTS commission_holdings (
    program_id            BIGINT      NOT NULL REFERENCES commission_programs(id) ON DELETE CASCADE,
    user_id               BIGINT      NOT NULL,
    period_key            TEXT        NOT NULL,
    level_no              INTEGER     NOT NULL DEFAULT 0,
    rate_bps              INTEGER     NOT NULL DEFAULT 0,
    qualifying_diamonds   BIGINT      NOT NULL DEFAULT 0,
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (program_id, user_id, period_key),
    CHECK (level_no >= 0),
    CHECK (rate_bps >= 0 AND rate_bps <= 10000),
    CHECK (qualifying_diamonds >= 0)
);
CREATE INDEX IF NOT EXISTS commission_holdings_user
    ON commission_holdings (program_id, user_id, updated_at DESC);

-- +goose Down
DROP INDEX IF EXISTS commission_holdings_user;
DROP TABLE IF EXISTS commission_holdings;
ALTER TABLE commission_programs DROP CONSTRAINT IF EXISTS commission_programs_payout_kind;
ALTER TABLE commission_programs DROP CONSTRAINT IF EXISTS commission_programs_rate_basis;
ALTER TABLE commission_programs DROP COLUMN IF EXISTS level_lock;
ALTER TABLE commission_programs DROP COLUMN IF EXISTS payout_kind;
ALTER TABLE commission_programs DROP COLUMN IF EXISTS include_self;
ALTER TABLE commission_programs DROP COLUMN IF EXISTS rate_basis;

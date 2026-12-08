-- +goose Up
-- Host-withdrawal commission: when a counted downline host's withdraw is
-- approved, the upline (Agency, OT manager, …) of a program with
-- on_withdraw = true is credited at that program's rate. The pot is
-- claimable by default so it lands in a separate "commission" bucket and
-- the earner claims it into their main diamond balance, then withdraws.
--
-- Nothing is hardcoded to an Agency role — each program opts in. Rate is
-- the program's current level unless withdraw_rate_mode = fixed.

ALTER TABLE commission_programs
    ADD COLUMN IF NOT EXISTS on_withdraw         BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS withdraw_claim      BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS withdraw_rate_mode  TEXT    NOT NULL DEFAULT 'level',
    ADD COLUMN IF NOT EXISTS withdraw_rate_bps   INTEGER NOT NULL DEFAULT 0;

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'commission_programs_withdraw_rate_mode'
    ) THEN
        ALTER TABLE commission_programs
            ADD CONSTRAINT commission_programs_withdraw_rate_mode
            CHECK (withdraw_rate_mode IN ('level', 'fixed'));
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'commission_programs_withdraw_rate_bps'
    ) THEN
        ALTER TABLE commission_programs
            ADD CONSTRAINT commission_programs_withdraw_rate_bps
            CHECK (withdraw_rate_bps >= 0 AND withdraw_rate_bps <= 10000);
    END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
ALTER TABLE commission_programs DROP CONSTRAINT IF EXISTS commission_programs_withdraw_rate_bps;
ALTER TABLE commission_programs DROP CONSTRAINT IF EXISTS commission_programs_withdraw_rate_mode;
ALTER TABLE commission_programs DROP COLUMN IF EXISTS withdraw_rate_bps;
ALTER TABLE commission_programs DROP COLUMN IF EXISTS withdraw_rate_mode;
ALTER TABLE commission_programs DROP COLUMN IF EXISTS withdraw_claim;
ALTER TABLE commission_programs DROP COLUMN IF EXISTS on_withdraw;

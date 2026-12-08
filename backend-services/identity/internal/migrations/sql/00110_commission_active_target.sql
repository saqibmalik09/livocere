-- +goose Up
-- Optional active-team target on a commission program.
--
-- Until now a level was picked by the earner's team diamonds alone. Some
-- schemes also require a working team: "Level 3 needs 10 hosts of role H who
-- actually received gifts this period". The target is opt-in per program and
-- every column defaults to the pre-target behaviour, so existing programs
-- grade exactly as they did before this migration.
--
-- target_enabled       off = min_members is ignored entirely; no count runs
-- target_role_ids      downline roles counted toward the target; empty = any
-- target_min_diamonds  diamonds a member must RECEIVE in the period to count
--                      as active; 0 = every live member counts (roles where
--                      receiving is not how activity is judged)
-- commission_tiers.min_members
--                      active members this level needs. Read as a ladder:
--                      the first unmet target stops the climb, so an earner
--                      whose diamonds reach level 3 but whose team only meets
--                      level 2's target is graded at level 2 — never dropped
--                      out of the bands entirely.

ALTER TABLE commission_programs
    ADD COLUMN IF NOT EXISTS target_enabled      BOOLEAN    NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS target_role_ids     SMALLINT[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS target_min_diamonds BIGINT     NOT NULL DEFAULT 0;

ALTER TABLE commission_tiers
    ADD COLUMN IF NOT EXISTS min_members INTEGER NOT NULL DEFAULT 0;

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'commission_programs_target_min_diamonds'
    ) THEN
        ALTER TABLE commission_programs
            ADD CONSTRAINT commission_programs_target_min_diamonds
            CHECK (target_min_diamonds >= 0);
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'commission_tiers_min_members'
    ) THEN
        ALTER TABLE commission_tiers
            ADD CONSTRAINT commission_tiers_min_members
            CHECK (min_members >= 0);
    END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
ALTER TABLE commission_tiers DROP CONSTRAINT IF EXISTS commission_tiers_min_members;
ALTER TABLE commission_tiers DROP COLUMN IF EXISTS min_members;
ALTER TABLE commission_programs DROP CONSTRAINT IF EXISTS commission_programs_target_min_diamonds;
ALTER TABLE commission_programs DROP COLUMN IF EXISTS target_min_diamonds;
ALTER TABLE commission_programs DROP COLUMN IF EXISTS target_role_ids;
ALTER TABLE commission_programs DROP COLUMN IF EXISTS target_enabled;

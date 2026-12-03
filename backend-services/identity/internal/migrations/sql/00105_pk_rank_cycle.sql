-- +goose Up
-- PK winning ranking, cycle settlement.
--
-- 00104 graded the ladder on lifetime wins and paid every rung the moment it
-- was cleared, so reaching Stage 6 produced six separate grants and nothing
-- ever reset. The product rule is a fixed-length cycle instead: a host climbs
-- during the cycle, and at the end they are paid ONCE for the stage they
-- actually reached, then everyone starts again from zero.
--
-- Three changes:
--   1. pk_rank_levels.reward_currency  - pay a stage in coins, diamonds or beans
--   2. pk_streaks.cycle_no             - which cycle the counters belong to
--   3. pk_rank_rewards.cycle_no        - which cycle a grant settled
--
-- Expand only: no column is dropped or renamed, and every existing row keeps
-- working. Grants already written under 00104 keep their old idem_key shape
-- and are never re-settled, because settlement only looks at cycles at or
-- after the anchor below.

-- --- 1. per-stage reward currency ------------------------------------------
-- The grant table already stored a currency (coins | diamonds | beans) but the
-- ladder could not express one, so every stage hardcoded coins. Default keeps
-- existing stages paying exactly what they pay today.
ALTER TABLE pk_rank_levels
    ADD COLUMN IF NOT EXISTS reward_currency TEXT NOT NULL DEFAULT 'coins';

-- Added separately so a replayed migration does not fail on an existing
-- constraint (ADD CONSTRAINT has no IF NOT EXISTS in Postgres).
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'pk_rank_levels_currency'
    ) THEN
        ALTER TABLE pk_rank_levels
            ADD CONSTRAINT pk_rank_levels_currency
            CHECK (reward_currency IN ('coins', 'diamonds', 'beans'));
    END IF;
END
$$;
-- +goose StatementEnd

-- --- 2. cycle bookkeeping on the projection --------------------------------
-- cycle_no is the cycle the counters on this row are counting. When a win
-- arrives for a newer cycle the row is settled and zeroed first, so the
-- counters below always describe exactly one cycle.
--
-- NOTE on lifetime_wins: the column keeps its name (old clients and the admin
-- console read it) but now counts wins WITHIN the current cycle, because the
-- product rule resets progress every cycle. pk_wins stays the append-only
-- record of every win ever, so a true lifetime total is still derivable.
ALTER TABLE pk_streaks
    ADD COLUMN IF NOT EXISTS cycle_no INTEGER NOT NULL DEFAULT 0;

-- Settlement sweep: find rows still parked on an older cycle that have
-- something to settle. Partial index keeps the scan proportional to the
-- backlog, not to the user table.
CREATE INDEX IF NOT EXISTS pk_streaks_unsettled
    ON pk_streaks (cycle_no, user_id) WHERE lifetime_wins > 0;

-- --- 3. cycle stamp on grants ----------------------------------------------
-- Audit ("which cycle paid this") and the reason the idem_key format had to
-- change: the same host can reach the same stage in every cycle, so the key
-- is now pkrank:{user}:c{cycle}:{level}. Without the cycle the second cycle's
-- grant would collide with the first and silently pay nothing.
ALTER TABLE pk_rank_rewards
    ADD COLUMN IF NOT EXISTS cycle_no INTEGER NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS pk_rank_rewards_by_cycle
    ON pk_rank_rewards (cycle_no, user_id);

-- --- 4. cycle settings ------------------------------------------------------
-- cycle_days  : length of one cycle. 30 = a month-ish ladder.
-- cycle_anchor: UTC date cycle 1 starts on. Cycle number is derived
--               arithmetically from (today - anchor) / cycle_days, so there is
--               no scheduler state to drift and a restart resumes exactly
--               where it left off. Moving the anchor re-cuts future cycles
--               only; settled grants are immutable.
-- Values are JSON scalars, same as every other row here: a number is bare,
-- a string is quoted. An unquoted date would not decode and the service
-- would silently fall back to its built-in anchor.
INSERT INTO app_settings (key, value) VALUES
    ('pk.rank.cycle_days',   '30'),
    ('pk.rank.cycle_anchor', '"2026-01-01"')
ON CONFLICT (key) DO NOTHING;

-- +goose Down
DELETE FROM app_settings WHERE key IN ('pk.rank.cycle_days', 'pk.rank.cycle_anchor');
DROP INDEX IF EXISTS pk_rank_rewards_by_cycle;
ALTER TABLE pk_rank_rewards DROP COLUMN IF EXISTS cycle_no;
DROP INDEX IF EXISTS pk_streaks_unsettled;
ALTER TABLE pk_streaks DROP COLUMN IF EXISTS cycle_no;
ALTER TABLE pk_rank_levels DROP CONSTRAINT IF EXISTS pk_rank_levels_currency;
ALTER TABLE pk_rank_levels DROP COLUMN IF EXISTS reward_currency;

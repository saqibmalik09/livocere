-- +goose Up

-- Random reward: an optional, admin-configured weighted chance that a gift's
-- value pays part of itself back to the sender as a bonus win, on top of the
-- existing receiver/platform/cashback split. Scoped the same way as every
-- other gifting policy (global → category → gift), so it can be turned on
-- for selected categories only. Expand-only: nothing here changes a gift
-- that no "random_reward" policy covers — the CHECK only grows, the new
-- counter table is only read when a per-user daily cap is configured, and
-- the new fact column defaults to 0 for every row written before today.

ALTER TABLE gifting.policies DROP CONSTRAINT IF EXISTS policies_kind_check;
ALTER TABLE gifting.policies ADD CONSTRAINT policies_kind_check
    CHECK (kind IN ('eligibility', 'distribution', 'program', 'random_reward'));

-- Per-sender, per-day winnings from the draw, so a daily cap is one
-- primary-key upsert instead of a ledger scan. Only written on an actual
-- win; untouched by every gift that does not draw one.
CREATE TABLE IF NOT EXISTS gifting.random_reward_day (
    user_id BIGINT NOT NULL,
    day     DATE   NOT NULL,
    coins   BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, day)
);

-- The win this gift produced, if any (0 otherwise). Lets a statement or the
-- admin debugger read it without joining distribution_ledger. ADD COLUMN on
-- a partitioned parent cascades to every existing and future partition.
ALTER TABLE gifting.gifts ADD COLUMN IF NOT EXISTS random_win_coins BIGINT NOT NULL DEFAULT 0;

-- +goose Down

ALTER TABLE gifting.gifts DROP COLUMN IF EXISTS random_win_coins;
DROP TABLE IF EXISTS gifting.random_reward_day;
ALTER TABLE gifting.policies DROP CONSTRAINT IF EXISTS policies_kind_check;
ALTER TABLE gifting.policies ADD CONSTRAINT policies_kind_check
    CHECK (kind IN ('eligibility', 'distribution', 'program'));

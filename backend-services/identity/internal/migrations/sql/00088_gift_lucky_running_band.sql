-- +goose Up

-- The running band ("over a window, a sender never ends more than X% up or
-- Y% down on what they sent") needs the left-hand side of that ratio, and
-- nothing recorded it: random_reward_day only ever held winnings, and only
-- on a gift that actually won. These four columns make it the sender's whole
-- lucky-gift day, so the window read stays one primary-key range scan
-- instead of a distribution_ledger join on a partitioned table.
--
--   sent_coins  coins sent on gifts the policy covers      (summed over the window)
--   pool_coins  the platform's share of those gifts        (summed over the window)
--   bank_coins  winnings held back, waiting for a payout   (absolute, latest row wins)
--   bank_gifts  gifts since the last payout                (absolute, latest row wins)
--
-- sent/pool accumulate like coins; the two bank columns are a running level
-- that the newest row carries, which is what lets an unreleased bank survive
-- midnight instead of being silently forfeited at the window roll.
--
-- Expand only, and every column is NOT NULL DEFAULT 0: existing rows stay
-- valid, and the current code path (which writes `coins` alone, only on a
-- win) keeps working byte for byte until a policy turns the band on.
ALTER TABLE gifting.random_reward_day
    ADD COLUMN IF NOT EXISTS sent_coins BIGINT  NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS pool_coins BIGINT  NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS bank_coins BIGINT  NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS bank_gifts INTEGER NOT NULL DEFAULT 0;

-- +goose Down

ALTER TABLE gifting.random_reward_day
    DROP COLUMN IF EXISTS sent_coins,
    DROP COLUMN IF EXISTS pool_coins,
    DROP COLUMN IF EXISTS bank_coins,
    DROP COLUMN IF EXISTS bank_gifts;

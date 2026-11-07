-- +goose Up
-- CountRewardLevelPaid now filters by earned_at (the business day the
-- reward was PAID) instead of reward_day (the business day the hour was
-- REACHED), so a per-level day/week/month cap counts the same day the
-- campaign-wide MaxPerDay/Week/Month cap and the admin "Rewards · day"
-- view count. A backlog hour reached on day D but paid on day D+1 now
-- lands in the same bucket everywhere, instead of showing as an extra
-- payout on day D in one place and on day D+1 in another.
--
-- The old index (00068_reward_level_rules.sql) only ever served this one
-- query; replaced in place rather than left to rot unused on every insert.
DROP INDEX IF EXISTS reward_ledger_level_cap;
CREATE INDEX IF NOT EXISTS reward_ledger_level_cap
    ON reward_ledger (campaign_id, user_id, level_no, earned_at) WHERE entry_kind = 'earn';

-- +goose Down
DROP INDEX IF EXISTS reward_ledger_level_cap;
CREATE INDEX IF NOT EXISTS reward_ledger_level_cap
    ON reward_ledger (campaign_id, user_id, level_no, reward_day) WHERE entry_kind = 'earn';

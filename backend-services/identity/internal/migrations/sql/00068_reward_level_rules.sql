-- +goose Up
-- Live rewards: per-level rules and the "cycle" restart schedule.
--
-- Expand-only. Every column has a default that reproduces today's
-- behaviour, so versions written before this migration evaluate exactly
-- as before and old dashboards keep working.
--
-- Per level (reward_policy_levels):
--   conditions        ALL/ANY tree from the developer vocabulary, judged
--                     AFTER the version-wide tree, only for this level.
--   max_*             how many times this level may pay a person in total /
--                     per business day / week / month across periods
--                     (0 = unlimited). Counted from the ledger, never from
--                     the progress hint.
--   days_of_week      0=Sunday..6=Saturday, business-calendar day; empty = any.
--   days_of_month     1..31 (a day above the month's length counts as its
--                     last day); empty = any.
--   active_from/until inclusive business-day range; NULL = open.
--   requires_previous the level below must already be paid in the same
--                     period before this one can pay.
--
-- Per version (reward_policy_versions):
--   period_kind 'cycle'  a restart schedule of the campaign's own: fixed
--                        weekdays, fixed days of the month, or every N days
--                        from an anchor. Day boundaries follow the Live
--                        Time calendar like every other period.
--   reset_to_level_no    where a returning host resumes when a new period
--                        opens: levels below it are treated as already
--                        consumed, so the first reward of the period is
--                        that level. 1 = today's behaviour. A person's
--                        first ever period in the campaign always starts
--                        at level 1.
ALTER TABLE reward_policy_levels
    ADD COLUMN IF NOT EXISTS conditions        JSONB      NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS max_total         INTEGER    NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS max_per_day       INTEGER    NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS max_per_week      INTEGER    NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS max_per_month     INTEGER    NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS days_of_week      SMALLINT[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS days_of_month     SMALLINT[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS active_from       DATE,
    ADD COLUMN IF NOT EXISTS active_until      DATE,
    ADD COLUMN IF NOT EXISTS requires_previous BOOLEAN    NOT NULL DEFAULT FALSE;

ALTER TABLE reward_policy_versions
    ADD COLUMN IF NOT EXISTS cycle_weekdays      SMALLINT[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS cycle_days_of_month SMALLINT[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS cycle_every_days    INTEGER    NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS cycle_anchor        DATE,
    ADD COLUMN IF NOT EXISTS reset_to_level_no   INTEGER    NOT NULL DEFAULT 1;

-- period_kind gains 'cycle'. The original CHECK was anonymous; Postgres
-- named it <table>_<column>_check.
ALTER TABLE reward_policy_versions DROP CONSTRAINT IF EXISTS reward_policy_versions_period_kind_check;
ALTER TABLE reward_policy_versions
    ADD CONSTRAINT reward_policy_versions_period_kind_check
    CHECK (period_kind IN ('session','day','week','month','lifetime','rolling_days','cycle'));

-- Per-level repeat caps: one index-only count per (campaign, person, level)
-- bounded by reward_day. Partial on earn rows like reward_ledger_consumed.
CREATE INDEX IF NOT EXISTS reward_ledger_level_cap
    ON reward_ledger (campaign_id, user_id, level_no, reward_day) WHERE entry_kind = 'earn';

-- +goose Down
DROP INDEX IF EXISTS reward_ledger_level_cap;
ALTER TABLE reward_policy_versions DROP CONSTRAINT IF EXISTS reward_policy_versions_period_kind_check;
ALTER TABLE reward_policy_versions
    ADD CONSTRAINT reward_policy_versions_period_kind_check
    CHECK (period_kind IN ('session','day','week','month','lifetime','rolling_days'));
ALTER TABLE reward_policy_versions
    DROP COLUMN IF EXISTS cycle_weekdays,
    DROP COLUMN IF EXISTS cycle_days_of_month,
    DROP COLUMN IF EXISTS cycle_every_days,
    DROP COLUMN IF EXISTS cycle_anchor,
    DROP COLUMN IF EXISTS reset_to_level_no;
ALTER TABLE reward_policy_levels
    DROP COLUMN IF EXISTS conditions,
    DROP COLUMN IF EXISTS max_total,
    DROP COLUMN IF EXISTS max_per_day,
    DROP COLUMN IF EXISTS max_per_week,
    DROP COLUMN IF EXISTS max_per_month,
    DROP COLUMN IF EXISTS days_of_week,
    DROP COLUMN IF EXISTS days_of_month,
    DROP COLUMN IF EXISTS active_from,
    DROP COLUMN IF EXISTS active_until,
    DROP COLUMN IF EXISTS requires_previous;

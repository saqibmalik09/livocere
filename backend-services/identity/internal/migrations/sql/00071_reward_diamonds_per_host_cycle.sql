-- +goose Up
-- Gift-level ladder: measure what the host actually receives, and let a
-- weekly cycle be each host's own week. Expand-only.
--
-- reward_user_metrics.received_diamonds — the diamonds credited to the
--   receiver (live_gifts.receiver_diamonds), bumped by the same statement
--   that bumps received_coins. The ladder's min_received thresholds are
--   diamonds: the sender pays coins, the host is credited diamonds, and the
--   number the host sees on screen is the number the level is judged by.
--   Days before this column existed hold 0; reads whose window starts
--   before reward.ladder_diamonds_since fall back to one indexed aggregate
--   over live_gifts (exact), which stops mattering after one full cycle.
--
-- reward_policy_versions.cycle_per_host — a cycle period measured per host:
--   every cycle_every_days (default 7) anchored at the host's signup day
--   plus the ladder's new-host days. A host whose new-signup window ends on
--   a Tuesday restarts Tuesday→Tuesday; another host runs Sunday→Sunday.
--   The stored period keys stay self-describing (c:<start>:<next>).
ALTER TABLE reward_user_metrics
    ADD COLUMN IF NOT EXISTS received_diamonds BIGINT NOT NULL DEFAULT 0;

ALTER TABLE reward_policy_versions
    ADD COLUMN IF NOT EXISTS cycle_per_host BOOLEAN NOT NULL DEFAULT FALSE;

-- value is JSONB: store an RFC3339 string (to_jsonb wraps it in quotes).
INSERT INTO app_settings (key, value)
VALUES ('reward.ladder_diamonds_since', to_jsonb(to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')))
ON CONFLICT (key) DO NOTHING;

-- The seeded "Weekly host reward" draft (00070) becomes a per-host week.
-- Only while it is still an editable draft: an activated version is
-- immutable and an admin may have already reshaped the draft deliberately,
-- but flipping the cycle style matches what the draft was always meant to be.
UPDATE reward_policy_versions
SET cycle_per_host = TRUE, cycle_weekdays = '{}'
WHERE id = 690000000000000002 AND status IN ('draft', 'validated');

-- +goose Down
UPDATE reward_policy_versions
SET cycle_per_host = FALSE, cycle_weekdays = '{1}'
WHERE id = 690000000000000002 AND status IN ('draft', 'validated');
ALTER TABLE reward_policy_versions DROP COLUMN IF EXISTS cycle_per_host;
ALTER TABLE reward_user_metrics DROP COLUMN IF EXISTS received_diamonds;
DELETE FROM app_settings WHERE key = 'reward.ladder_diamonds_since';

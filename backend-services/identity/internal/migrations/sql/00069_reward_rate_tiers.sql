-- +goose Up
-- Live rewards: gift-level ladder for per-hour (repeating) campaigns and a
-- compact progress snapshot for the HUD / dashboard.
--
-- Expand-only; every default reproduces today's behaviour.
--
-- reward_policy_versions.rate_tiers  JSON array, immutable with the version:
--   [{"kind":"weekly","key":"l1","name":"Level 1","min_received":0,
--     "amount":1000,"amount_cohost":null,"asset":"coins","max_hours_per_day":2},
--    {"kind":"new_host","key":"new","name":"New Signup","new_host_days":6,
--     "amount":4000,"asset":"coins","max_hours_per_day":2}]
--   The tier of a paid hour is resolved in memory at issue time from
--   diamonds received in the period (reward_user_metrics, migration 00071)
--   and account age. No row per tier, no row per user per tier. An empty
--   array = the plain repeating reward of repeat_amount / repeat_asset.
--
-- reward_progress.view / revision  the last computed CampaignStatus for the
--   host in that period, written by the same statement that already
--   refreshes the hint once per evaluation. The HUD and the admin roster
--   read it by primary key instead of re-evaluating; revision lets a client
--   drop stale pushes. Never consulted for money.
ALTER TABLE reward_policy_versions
    ADD COLUMN IF NOT EXISTS rate_tiers JSONB NOT NULL DEFAULT '[]'::jsonb;

-- reward_progress.day_amount  coins paid today in this period, bumped in
--   the same statement as day_count (reset with it on day rollover), so
--   "today's total" is exact without summing the ledger.
ALTER TABLE reward_progress
    ADD COLUMN IF NOT EXISTS view       JSONB  NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS revision   BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS day_amount BIGINT NOT NULL DEFAULT 0;

INSERT INTO app_settings (key, value) VALUES
    ('reward.history_max_days',        '40'),
    ('reward.progress_stale_sec',      '900'),
    ('reward.reconcile_per_sec',       '20'),
    ('reward.retention_outbox_days',   '7'),
    ('reward.retention_findings_days', '90')
ON CONFLICT (key) DO NOTHING;

-- +goose Down
DELETE FROM app_settings WHERE key IN ('reward.history_max_days', 'reward.progress_stale_sec', 'reward.reconcile_per_sec',
    'reward.retention_outbox_days', 'reward.retention_findings_days');
ALTER TABLE reward_progress DROP COLUMN IF EXISTS day_amount, DROP COLUMN IF EXISTS revision, DROP COLUMN IF EXISTS view;
ALTER TABLE reward_policy_versions DROP COLUMN IF EXISTS rate_tiers;

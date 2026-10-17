-- +goose Up
-- Seed: "Weekly host reward" — a DRAFT repeating campaign with the
-- gift-level ladder. Nothing pays until an administrator activates the
-- version from /live-rewards/campaigns; the draft is there so the ladder
-- can be reviewed and edited in the existing editor.
--
--   60 min of host live time (video + audio) = 1 paid hour, coins, direct.
--   Cycle: seeded as every Monday; migration 00071 flips the still-draft
--   version to each host's own week (cycle_per_host).
--   Thresholds are DIAMONDS received in the period — what the host was
--   credited (the sender pays coins; the receiver sees diamonds).
--   Level 1  ≥ 0         diamonds received → 1,000 / h, max 2 h / day
--   Level 2  ≥ 150,000                  → 3,000 / h, max 2 h / day
--   Level 3  ≥ 300,000                  → 5,000 / h, max 2 h / day
--   Level 4  ≥ 900,000                  → 12,000 / h, max 2 h / day
--   Level 5  ≥ 1,200,000                → 18,000 / h, max 2 h / day
--   New Signup  account ≤ 6 days old    → 4,000 / h, max 2 h / day
--     (applies while no level above Level 1 is reached)
--
-- Idempotent: skipped when any version already carries a ladder or a
-- campaign with this name exists. Fixed ids sit far outside the snowflake
-- range the service issues.
-- +goose StatementBegin
DO $$
DECLARE
    camp_id BIGINT := 690000000000000001;
    ver_id  BIGINT := 690000000000000002;
BEGIN
    IF EXISTS (SELECT 1 FROM reward_policy_versions WHERE rate_tiers <> '[]'::jsonb)
       OR EXISTS (SELECT 1 FROM reward_campaigns WHERE name = 'Weekly host reward') THEN
        RETURN;
    END IF;

    INSERT INTO reward_campaigns (id, name, description, status)
    VALUES (camp_id, 'Weekly host reward',
            'Per paid hour of live time, priced by the gift level reached this week (Monday to Sunday). New hosts get a starter rate for their first 6 days.',
            'draft');

    INSERT INTO reward_policy_versions (
        id, campaign_id, version_no, status, change_behavior,
        eligible_roles, mode_rule, time_requirement, period_kind,
        cycle_weekdays, reset_to_level_no,
        reward_mode, repeat_interval_ms, repeat_asset, repeat_amount,
        delivery, claim_rule,
        notify_push, notify_notice, notify_live_toast,
        conditions, condition_types, editor_snapshot, note, rate_tiers
    ) VALUES (
        ver_id, camp_id, 1, 'draft', 'new_periods',
        '{1}', 'combined', 'accumulated', 'cycle',
        '{1}', 1,
        'repeating', 3600000, 'coins', 1000,
        'direct', 'immediate',
        TRUE, TRUE, TRUE,
        '{}'::jsonb, '{}', '{}'::jsonb, 'Seeded draft (migration 00070). Activate to start paying.',
        '[
          {"kind":"weekly","key":"l1","name":"Level 1","min_received":0,"amount":1000,"asset":"coins","max_hours_per_day":2},
          {"kind":"weekly","key":"l2","name":"Level 2","min_received":150000,"amount":3000,"asset":"coins","max_hours_per_day":2},
          {"kind":"weekly","key":"l3","name":"Level 3","min_received":300000,"amount":5000,"asset":"coins","max_hours_per_day":2},
          {"kind":"weekly","key":"l4","name":"Level 4","min_received":900000,"amount":12000,"asset":"coins","max_hours_per_day":2},
          {"kind":"weekly","key":"l5","name":"Level 5","min_received":1200000,"amount":18000,"asset":"coins","max_hours_per_day":2},
          {"kind":"new_host","key":"new_host","name":"New Signup","new_host_days":6,"amount":4000,"asset":"coins","max_hours_per_day":2}
        ]'::jsonb
    );
END $$;
-- +goose StatementEnd

INSERT INTO app_settings (key, value) VALUES ('reward.purge_interval_sec', '600')
ON CONFLICT (key) DO NOTHING;

-- +goose Down
DELETE FROM app_settings WHERE key = 'reward.purge_interval_sec';
-- The seeded draft is removed only while it is still a draft that never paid.
DELETE FROM reward_policy_versions WHERE id = 690000000000000002 AND status = 'draft';
DELETE FROM reward_campaigns WHERE id = 690000000000000001 AND status = 'draft'
  AND NOT EXISTS (SELECT 1 FROM reward_policy_versions WHERE campaign_id = 690000000000000001);

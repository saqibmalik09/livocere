-- +goose Up
-- Seed: "Star host weekly milestone" — a DRAFT fixed-level campaign whose
-- one payout per cycle is priced by the gift-level ladder (milestone
-- ladder: rate_tiers on reward_mode = fixed_levels). Nothing pays until an
-- administrator activates the version from /live-rewards/campaigns; the
-- existing per-hour "Weekly host reward" campaign is untouched.
--
--   Valid day     : 180 min of host live time (audio + video) — the single level.
--   Milestone     : QUALIFIED_DAYS >= 5 in the host's own 7-day cycle
--                   (counted from each host's signup day).
--   Payout        : ONCE per cycle, the amount of the gift level the host
--                   holds (diamonds received this cycle) at that moment —
--                   a Level 7 host receives the Level 7 amount only.
--   Level 1  >= 250,000    diamonds →    50,000 diamonds
--   Level 2  >= 500,000               →   130,000
--   Level 3  >= 1,000,000             →   250,000
--   Level 4  >= 2,800,000             →   400,000
--   Level 5  >= 5,000,000             →   620,000
--   Level 6  >= 9,000,000             → 1,000,000
--   Level 7  >= 18,000,000            → 1,700,000
--   Level 8  >= 30,000,000            → 2,700,000
--   Level 9  >= 50,000,000            → 4,800,000
--   Level 10 >= 75,000,000            → 6,200,000
--   Conditions: copied from the active per-hour ladder version (platform
--   role Star host + face verified) with QUALIFIED_DAYS >= 5 appended; if
--   no such version exists, FACE_VERIFIED + QUALIFIED_DAYS only (add the
--   role in the editor).
--
-- Idempotent: skipped when a campaign with this name exists. Fixed ids sit
-- far outside the snowflake range the service issues.
-- +goose StatementBegin
DO $$
DECLARE
    camp_id  BIGINT := 690000000000000011;
    ver_id   BIGINT := 690000000000000012;
    lvl_id   BIGINT := 690000000000000013;
    qd       JSONB  := '{"type":"QUALIFIED_DAYS","op":"gte","window":"period","value":5}'::jsonb;
    face     JSONB  := '{"type":"FACE_VERIFIED","op":"eq","window":"period","value":true}'::jsonb;
    src_cond JSONB;
    cond     JSONB;
    types    TEXT[];
BEGIN
    IF EXISTS (SELECT 1 FROM reward_campaigns WHERE name = 'Star host weekly milestone') THEN
        RETURN;
    END IF;

    -- Reuse the role/face conditions of the running per-hour ladder so the
    -- role slug is never guessed.
    SELECT v.conditions INTO src_cond
      FROM reward_policy_versions v
     WHERE v.status = 'active' AND v.reward_mode = 'repeating' AND v.rate_tiers <> '[]'::jsonb
     ORDER BY v.effective_from DESC NULLS LAST, v.id DESC
     LIMIT 1;

    IF src_cond IS NULL OR src_cond = '{}'::jsonb THEN
        cond := jsonb_build_object('all', jsonb_build_array(face, qd));
    ELSIF src_cond ? 'all' THEN
        cond := jsonb_set(src_cond, '{all}', (src_cond -> 'all') || qd);
    ELSE
        cond := jsonb_build_object('all', jsonb_build_array(src_cond, qd));
    END IF;

    SELECT COALESCE(array_agg(DISTINCT t #>> '{}'), '{}')
      INTO types
      FROM jsonb_path_query(cond, '$.**.type') AS t;

    INSERT INTO reward_campaigns (id, name, description, status)
    VALUES (camp_id, 'Star host weekly milestone',
            'One reward per 7-day host cycle: after 5 valid days (3 h of live time each) the host is paid the amount of the gift level reached this cycle. No per-hour pay.',
            'draft');

    INSERT INTO reward_policy_versions (
        id, campaign_id, version_no, status, change_behavior,
        eligible_roles, mode_rule, time_requirement, period_kind,
        cycle_per_host, cycle_every_days, cycle_weekdays, reset_to_level_no,
        reward_mode, repeat_interval_ms, repeat_asset, repeat_amount,
        max_total,
        delivery, claim_rule,
        notify_push, notify_notice, notify_live_toast,
        conditions, condition_types, editor_snapshot, note, rate_tiers,
        tiers_weekly_on, tiers_new_host_on
    ) VALUES (
        ver_id, camp_id, 1, 'draft', 'new_periods',
        '{1}', 'combined', 'accumulated', 'cycle',
        TRUE, 7, '{}', 1,
        'fixed_levels', 0, '', 0,
        1,
        'direct', 'immediate',
        TRUE, TRUE, TRUE,
        cond, types, '{}'::jsonb, 'Seeded draft (migration 00082). Review, then activate to start paying.',
        '[
          {"kind":"weekly","key":"l1","name":"Level 1","min_received":250000,"amount":50000,"asset":"diamonds","max_hours_per_day":0},
          {"kind":"weekly","key":"l2","name":"Level 2","min_received":500000,"amount":130000,"asset":"diamonds","max_hours_per_day":0},
          {"kind":"weekly","key":"l3","name":"Level 3","min_received":1000000,"amount":250000,"asset":"diamonds","max_hours_per_day":0},
          {"kind":"weekly","key":"l4","name":"Level 4","min_received":2800000,"amount":400000,"asset":"diamonds","max_hours_per_day":0},
          {"kind":"weekly","key":"l5","name":"Level 5","min_received":5000000,"amount":620000,"asset":"diamonds","max_hours_per_day":0},
          {"kind":"weekly","key":"l6","name":"Level 6","min_received":9000000,"amount":1000000,"asset":"diamonds","max_hours_per_day":0},
          {"kind":"weekly","key":"l7","name":"Level 7","min_received":18000000,"amount":1700000,"asset":"diamonds","max_hours_per_day":0},
          {"kind":"weekly","key":"l8","name":"Level 8","min_received":30000000,"amount":2700000,"asset":"diamonds","max_hours_per_day":0},
          {"kind":"weekly","key":"l9","name":"Level 9","min_received":50000000,"amount":4800000,"asset":"diamonds","max_hours_per_day":0},
          {"kind":"weekly","key":"l10","name":"Level 10","min_received":75000000,"amount":6200000,"asset":"diamonds","max_hours_per_day":0}
        ]'::jsonb,
        TRUE, TRUE
    );

    -- The single level: 180 min defines a valid day. Its asset/amount are
    -- the first tier's placeholder; the ladder prices the payout at issue.
    INSERT INTO reward_policy_levels (id, version_id, level_no, threshold_ms, asset, amount, label)
    VALUES (lvl_id, ver_id, 1, 10800000, 'diamonds', 50000, 'Valid day (3 h)');
END $$;
-- +goose StatementEnd

-- +goose Down
-- The seeded draft is removed only while it is still a draft that never paid.
DELETE FROM reward_policy_levels WHERE version_id = 690000000000000012
  AND EXISTS (SELECT 1 FROM reward_policy_versions WHERE id = 690000000000000012 AND status = 'draft');
DELETE FROM reward_policy_versions WHERE id = 690000000000000012 AND status = 'draft';
DELETE FROM reward_campaigns WHERE id = 690000000000000011 AND status = 'draft'
  AND NOT EXISTS (SELECT 1 FROM reward_policy_versions WHERE campaign_id = 690000000000000011);

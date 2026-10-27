-- +goose Up
-- Fix: the milestone seed (00082) copied its conditions from the active
-- per-hour "Weekly host reward" ladder "so the role slug is never guessed" —
-- but that ladder's role is Host/Agency, not Star host. The milestone
-- campaign went live gated on the wrong role: Star hosts saw it as
-- ineligible (USER_ROLE fails) while every plain Host/Agency was eligible
-- for a reward that was only ever meant for Star host.
--
-- This supersedes the live version with a corrected one — the same
-- mechanism the admin editor's "Activate" uses (retire the active version,
-- activate the new one) — rather than mutating the running version's
-- row in place, so history stays intact. change_behavior = immediate: the
-- wrong audience must stop being eligible right away, not finish out the
-- cycle; real Star hosts must become eligible right away too.
--
-- Safe to run more than once and safe if nothing needs fixing: it only
-- acts while the seeded version (…012) is still the one actively running.
-- If an admin already superseded it (via the dashboard) before this
-- deploys, this migration finds the seeded version no longer active and
-- does nothing, so it can never clobber a manual fix made in between.
--
-- version_no is MAX(existing)+1 (not old+1): an admin draft or edit may
-- already hold old.version_no+1 under a different id.
-- +goose StatementBegin
DO $$
DECLARE
    camp_id  BIGINT := 690000000000000011;
    old_ver  BIGINT := 690000000000000012;
    new_ver  BIGINT := 690000000000000014;
    new_lvl  BIGINT := 690000000000000015;
    next_no  INTEGER;
    new_cond JSONB := jsonb_build_object('all', jsonb_build_array(
        jsonb_build_object('type', 'USER_ROLE', 'op', 'in', 'value', jsonb_build_array('star_host')),
        jsonb_build_object('type', 'FACE_VERIFIED', 'op', 'eq', 'window', 'period', 'value', true),
        jsonb_build_object('type', 'QUALIFIED_DAYS', 'op', 'gte', 'window', 'period', 'value', 5)
    ));
    new_types TEXT[];
BEGIN
    -- Only touch it while the mis-seeded version is still the one live, and
    -- only once (fixed id below == "already applied").
    IF NOT EXISTS (SELECT 1 FROM reward_policy_versions WHERE id = old_ver AND status = 'active') THEN
        RETURN;
    END IF;
    IF EXISTS (SELECT 1 FROM reward_policy_versions WHERE id = new_ver) THEN
        RETURN;
    END IF;

    SELECT COALESCE(MAX(version_no), 0) + 1
      INTO next_no
      FROM reward_policy_versions
     WHERE campaign_id = camp_id;

    SELECT COALESCE(array_agg(DISTINCT t #>> '{}'), '{}')
      INTO new_types
      FROM jsonb_path_query(new_cond, '$.**.type') AS t;

    -- Retire the mis-targeted version first: campaign_id has at most one
    -- 'active' row (reward_policy_versions_one_active).
    UPDATE reward_policy_versions SET status = 'retired', effective_to = now()
     WHERE id = old_ver AND status = 'active';

    -- Same shape as the version it replaces, conditions corrected.
    INSERT INTO reward_policy_versions (
        id, campaign_id, version_no, status, effective_from, effective_to, activated_by, activated_at,
        change_behavior, reset_progress, eligible_roles, mode_rule, time_requirement, min_session_ms,
        period_kind, rolling_days, include_historical, reward_mode, repeat_interval_ms, repeat_asset,
        repeat_amount, repeat_amount_cohost, max_total, max_per_day, max_per_week, max_per_month,
        min_interval_ms, qualification_extension_ms, delivery, claim_rule, claim_after_ms, claim_expires_ms,
        claim_days_of_month, claim_from, claim_until, claim_min, claim_max_per_request, claim_max_per_day,
        notify_push, notify_notice, notify_live_toast, notify_title, notify_body,
        conditions, condition_types, editor_snapshot, created_by, note, created_at,
        cycle_per_host, cycle_every_days, cycle_weekdays, cycle_days_of_month, cycle_anchor, reset_to_level_no,
        rate_tiers, tiers_weekly_on, tiers_new_host_on
    )
    SELECT
        new_ver, campaign_id, next_no, 'active', now(), NULL, 0, now(),
        'immediate', reset_progress, eligible_roles, mode_rule, time_requirement, min_session_ms,
        period_kind, rolling_days, include_historical, reward_mode, repeat_interval_ms, repeat_asset,
        repeat_amount, repeat_amount_cohost, max_total, max_per_day, max_per_week, max_per_month,
        min_interval_ms, qualification_extension_ms, delivery, claim_rule, claim_after_ms, claim_expires_ms,
        claim_days_of_month, claim_from, claim_until, claim_min, claim_max_per_request, claim_max_per_day,
        notify_push, notify_notice, notify_live_toast, notify_title, notify_body,
        new_cond, new_types, editor_snapshot, created_by,
        'Migration 00083: corrected USER_ROLE to star_host (v1 inherited host/agency by mistake from the weekly ladder seed).',
        now(),
        cycle_per_host, cycle_every_days, cycle_weekdays, cycle_days_of_month, cycle_anchor, reset_to_level_no,
        rate_tiers, tiers_weekly_on, tiers_new_host_on
      FROM reward_policy_versions WHERE id = old_ver;

    INSERT INTO reward_policy_levels (id, version_id, level_no, threshold_ms, asset, amount, amount_cohost, label)
    SELECT new_lvl, new_ver, level_no, threshold_ms, asset, amount, amount_cohost, label
      FROM reward_policy_levels WHERE version_id = old_ver;

    UPDATE reward_campaigns SET status = 'active', updated_at = now() WHERE id = camp_id;
END $$;
-- +goose StatementEnd

-- +goose Down
-- Only unwind while the corrected version never paid anything and is still
-- the active one — otherwise leave it: a real correction stands.
-- +goose StatementBegin
DO $$
DECLARE
    old_ver BIGINT := 690000000000000012;
    new_ver BIGINT := 690000000000000014;
    new_lvl BIGINT := 690000000000000015;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM reward_policy_versions WHERE id = new_ver AND status = 'active') THEN
        RETURN;
    END IF;
    IF EXISTS (SELECT 1 FROM reward_ledger WHERE version_id = new_ver) THEN
        RETURN;
    END IF;

    DELETE FROM reward_policy_levels WHERE id = new_lvl AND version_id = new_ver;
    DELETE FROM reward_policy_versions WHERE id = new_ver;
    UPDATE reward_policy_versions SET status = 'active', effective_to = NULL
     WHERE id = old_ver AND status = 'retired';
END $$;
-- +goose StatementEnd

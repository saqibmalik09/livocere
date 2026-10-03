-- +goose Up

-- ═══════════════════════════════════════════════════════════════════════════
-- Live rewards
--
-- A separate domain that READS the live-time ledger and never writes it.
-- Five concepts live in five places and are never merged:
--
--   live_time_*               verified time (owned by the time service)
--   reward_policy_versions    what should happen (immutable once active)
--   reward_thresholds         state of one threshold for one user/period
--   reward_ledger             financial truth: what we decided and issued
--   wallet_entries            did the asset actually move (ref UNIQUE)
--
-- reward_progress is a disposable hint for the realtime path; it is never
-- consulted to decide whether money is owed. reward_daily /
-- reward_platform_daily are projections of the ledger and can be rebuilt.
-- ═══════════════════════════════════════════════════════════════════════════

-- ─── Campaigns and versions ─────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS reward_campaigns (
    id          BIGINT      PRIMARY KEY,
    name        TEXT        NOT NULL,
    description TEXT        NOT NULL DEFAULT '',
    status      TEXT        NOT NULL DEFAULT 'draft',  -- draft · active · disabled · archived
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (status IN ('draft','active','disabled','archived'))
);

CREATE TABLE IF NOT EXISTS reward_policy_versions (
    id                       BIGINT      PRIMARY KEY,
    campaign_id              BIGINT      NOT NULL REFERENCES reward_campaigns (id),
    version_no               INTEGER     NOT NULL,
    status                   TEXT        NOT NULL DEFAULT 'draft',  -- draft · validated · active · retired
    effective_from           TIMESTAMPTZ,
    effective_to             TIMESTAMPTZ,
    activated_by             BIGINT,
    activated_at             TIMESTAMPTZ,
    change_behavior          TEXT        NOT NULL DEFAULT 'new_periods', -- new_periods · new_sessions · immediate
    reset_progress           BOOLEAN     NOT NULL DEFAULT FALSE,
    -- eligibility
    eligible_roles           SMALLINT[]  NOT NULL DEFAULT '{1}',   -- 1 host · 2 cohost
    mode_rule                TEXT        NOT NULL DEFAULT 'combined', -- audio · video · combined · either · each
    time_requirement         TEXT        NOT NULL DEFAULT 'accumulated', -- accumulated · single_session · accumulated_with_min_session
    min_session_ms           BIGINT      NOT NULL DEFAULT 0,
    period_kind              TEXT        NOT NULL DEFAULT 'day',   -- session · day · week · month · lifetime · rolling_days
    rolling_days             INTEGER     NOT NULL DEFAULT 0,
    include_historical       BOOLEAN     NOT NULL DEFAULT FALSE,
    -- strategy
    reward_mode              TEXT        NOT NULL DEFAULT 'fixed_levels', -- fixed_levels · repeating
    repeat_interval_ms       BIGINT      NOT NULL DEFAULT 0,
    repeat_asset             TEXT        NOT NULL DEFAULT '',
    repeat_amount            BIGINT      NOT NULL DEFAULT 0,
    repeat_amount_cohost     BIGINT,
    -- limits
    max_total                INTEGER     NOT NULL DEFAULT 0,       -- 0 = unlimited
    max_per_day              INTEGER     NOT NULL DEFAULT 0,
    max_per_week             INTEGER     NOT NULL DEFAULT 0,
    max_per_month            INTEGER     NOT NULL DEFAULT 0,
    min_interval_ms          BIGINT      NOT NULL DEFAULT 0,
    qualification_extension_ms BIGINT    NOT NULL DEFAULT 0,
    -- delivery
    delivery                 TEXT        NOT NULL DEFAULT 'direct', -- direct · claim
    claim_rule               TEXT        NOT NULL DEFAULT 'immediate', -- immediate · relative · calendar_days · fixed_dates
    claim_after_ms           BIGINT      NOT NULL DEFAULT 0,
    claim_expires_ms         BIGINT      NOT NULL DEFAULT 0,
    claim_days_of_month      SMALLINT[]  NOT NULL DEFAULT '{}',
    claim_from               TIMESTAMPTZ,
    claim_until              TIMESTAMPTZ,
    claim_min                JSONB       NOT NULL DEFAULT '{}'::jsonb, -- {asset: amount}
    claim_max_per_request    JSONB       NOT NULL DEFAULT '{}'::jsonb,
    claim_max_per_day        INTEGER     NOT NULL DEFAULT 0,
    -- notifications
    notify_push              BOOLEAN     NOT NULL DEFAULT TRUE,
    notify_notice            BOOLEAN     NOT NULL DEFAULT TRUE,
    notify_live_toast        BOOLEAN     NOT NULL DEFAULT TRUE,
    notify_title             TEXT        NOT NULL DEFAULT '',
    notify_body              TEXT        NOT NULL DEFAULT '',
    -- conditions (validated ALL/ANY tree from the developer vocabulary)
    conditions               JSONB       NOT NULL DEFAULT '{}'::jsonb,
    condition_types          TEXT[]      NOT NULL DEFAULT '{}',
    editor_snapshot          JSONB       NOT NULL DEFAULT '{}'::jsonb,
    created_by               BIGINT      NOT NULL DEFAULT 0,
    note                     TEXT        NOT NULL DEFAULT '',
    created_at               TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (campaign_id, version_no),
    CHECK (status IN ('draft','validated','active','retired')),
    CHECK (change_behavior IN ('new_periods','new_sessions','immediate')),
    CHECK (mode_rule IN ('audio','video','combined','either','each')),
    CHECK (time_requirement IN ('accumulated','single_session','accumulated_with_min_session')),
    CHECK (period_kind IN ('session','day','week','month','lifetime','rolling_days')),
    CHECK (reward_mode IN ('fixed_levels','repeating')),
    CHECK (delivery IN ('direct','claim')),
    CHECK (claim_rule IN ('immediate','relative','calendar_days','fixed_dates')),
    CHECK (reward_mode <> 'repeating' OR (repeat_interval_ms > 0 AND repeat_amount > 0 AND repeat_asset <> '')),
    CHECK (reward_mode <> 'fixed_levels' OR repeat_interval_ms = 0)
);
CREATE UNIQUE INDEX IF NOT EXISTS reward_policy_versions_one_active
    ON reward_policy_versions (campaign_id) WHERE status = 'active';
CREATE INDEX IF NOT EXISTS reward_policy_versions_timeline
    ON reward_policy_versions (campaign_id, effective_from);

CREATE TABLE IF NOT EXISTS reward_policy_levels (
    id            BIGINT  PRIMARY KEY,
    version_id    BIGINT  NOT NULL REFERENCES reward_policy_versions (id) ON DELETE CASCADE,
    level_no      INTEGER NOT NULL,
    threshold_ms  BIGINT  NOT NULL,
    asset         TEXT    NOT NULL,          -- coins · diamonds · beans
    amount        BIGINT  NOT NULL,
    amount_cohost BIGINT,
    label         TEXT    NOT NULL DEFAULT '',
    UNIQUE (version_id, level_no),
    UNIQUE (version_id, threshold_ms),
    CHECK (threshold_ms > 0 AND amount > 0),
    CHECK (asset IN ('coins','diamonds','beans'))
);

-- ─── Threshold state (one row per reached threshold) ────────────────────────
CREATE TABLE IF NOT EXISTS reward_thresholds (
    id                     BIGINT      PRIMARY KEY,
    campaign_id            BIGINT      NOT NULL,
    version_id             BIGINT      NOT NULL,
    user_id                BIGINT      NOT NULL,
    period_key             TEXT        NOT NULL,
    threshold_ms           BIGINT      NOT NULL,
    level_no               INTEGER     NOT NULL DEFAULT 0,
    occurrence_no          INTEGER     NOT NULL DEFAULT 0,
    session_key            TEXT        NOT NULL DEFAULT '',
    status                 TEXT        NOT NULL,
    reason_code            TEXT        NOT NULL DEFAULT '',
    first_reached_at       TIMESTAMPTZ NOT NULL,
    last_evaluated_at      TIMESTAMPTZ NOT NULL,
    next_eval_at           TIMESTAMPTZ,
    verified_ms_at_reach   BIGINT      NOT NULL DEFAULT 0,
    condition_state        JSONB       NOT NULL DEFAULT '{}'::jsonb,
    ledger_id              BIGINT,
    qualification_deadline TIMESTAMPTZ,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (campaign_id, user_id, period_key, threshold_ms, version_id),
    CHECK (status IN ('reached','blocked','eligible','issued','claimable','claimed','expired','superseded','cancelled','reversed'))
);
CREATE INDEX IF NOT EXISTS reward_thresholds_pending
    ON reward_thresholds (next_eval_at) WHERE status IN ('reached','blocked','eligible');
CREATE INDEX IF NOT EXISTS reward_thresholds_deadline
    ON reward_thresholds (qualification_deadline) WHERE status IN ('reached','blocked');
CREATE INDEX IF NOT EXISTS reward_thresholds_user
    ON reward_thresholds (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS reward_thresholds_period
    ON reward_thresholds (campaign_id, user_id, period_key);

-- ─── Progress hint (disposable; locked as the per-period serialisation point) ─
CREATE TABLE IF NOT EXISTS reward_progress (
    campaign_id        BIGINT      NOT NULL,
    user_id            BIGINT      NOT NULL,
    period_key         TEXT        NOT NULL,
    version_id_hint    BIGINT      NOT NULL DEFAULT 0,
    session_key        TEXT        NOT NULL DEFAULT '',
    session_started_at TIMESTAMPTZ,
    next_threshold_ms  BIGINT      NOT NULL DEFAULT 0,
    next_due_at        TIMESTAMPTZ,
    last_evaluated_at  TIMESTAMPTZ,
    last_reward_at     TIMESTAMPTZ,
    total_count        INTEGER     NOT NULL DEFAULT 0,
    day_key            DATE,
    day_count          INTEGER     NOT NULL DEFAULT 0,
    week_key           DATE,
    week_count         INTEGER     NOT NULL DEFAULT 0,
    month_key          DATE,
    month_count        INTEGER     NOT NULL DEFAULT 0,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (campaign_id, user_id, period_key)
);
CREATE INDEX IF NOT EXISTS reward_progress_due
    ON reward_progress (next_due_at) WHERE next_due_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS reward_progress_user
    ON reward_progress (user_id, updated_at DESC);

-- ─── Ledger (immutable financial truth) ─────────────────────────────────────
CREATE TABLE IF NOT EXISTS reward_ledger (
    id                   BIGINT      PRIMARY KEY,
    entry_kind           TEXT        NOT NULL,            -- earn · reversal · manual
    campaign_id          BIGINT      NOT NULL DEFAULT 0,
    version_id           BIGINT      NOT NULL DEFAULT 0,
    user_id              BIGINT      NOT NULL,
    threshold_id         BIGINT,
    period_kind          TEXT        NOT NULL DEFAULT '',
    period_key           TEXT        NOT NULL DEFAULT '',
    period_start         TIMESTAMPTZ,
    period_end           TIMESTAMPTZ,
    reward_day           DATE        NOT NULL,            -- business-calendar day of threshold_reached_at
    session_key          TEXT        NOT NULL DEFAULT '',
    level_no             INTEGER     NOT NULL DEFAULT 0,
    occurrence_no        INTEGER     NOT NULL DEFAULT 0,
    role                 SMALLINT    NOT NULL DEFAULT 0,
    mode                 TEXT        NOT NULL DEFAULT '',
    required_ms          BIGINT      NOT NULL DEFAULT 0,
    verified_ms          BIGINT      NOT NULL DEFAULT 0,
    asset                TEXT        NOT NULL,
    amount               BIGINT      NOT NULL,
    delivery             TEXT        NOT NULL DEFAULT 'direct',
    status               TEXT        NOT NULL,            -- earned · issued · claimable · claimed · expired · cancelled
    idem_key             TEXT        NOT NULL UNIQUE,
    evidence             JSONB       NOT NULL DEFAULT '{}'::jsonb,
    conditions_snapshot  JSONB       NOT NULL DEFAULT '{}'::jsonb,
    source               TEXT        NOT NULL DEFAULT '', -- scheduler · sweeper · event · dirty · reconcile · manual · claim
    evaluated_at         TIMESTAMPTZ NOT NULL,
    threshold_reached_at TIMESTAMPTZ NOT NULL,
    earned_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    issued_at            TIMESTAMPTZ,
    wallet_entry_ref     TEXT,
    balance_before       BIGINT,
    balance_after        BIGINT,
    claimable_from       TIMESTAMPTZ,
    claimable_until      TIMESTAMPTZ,
    claimed_at           TIMESTAMPTZ,
    claim_id             BIGINT,
    reversal_of          BIGINT,
    actor_id             BIGINT,
    note                 TEXT        NOT NULL DEFAULT '',
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (entry_kind IN ('earn','reversal','manual')),
    CHECK ((entry_kind = 'reversal') = (amount < 0)),
    CHECK (asset IN ('coins','diamonds','beans')),
    CHECK (status IN ('earned','issued','claimable','claimed','expired','cancelled'))
);
CREATE INDEX IF NOT EXISTS reward_ledger_user      ON reward_ledger (user_id, earned_at DESC);
CREATE INDEX IF NOT EXISTS reward_ledger_user_day  ON reward_ledger (user_id, reward_day DESC);
CREATE INDEX IF NOT EXISTS reward_ledger_campaign  ON reward_ledger (campaign_id, earned_at DESC);
CREATE INDEX IF NOT EXISTS reward_ledger_time      ON reward_ledger (earned_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS reward_ledger_open      ON reward_ledger (status) WHERE status IN ('earned','claimable');
-- consumed-threshold lookup: required_ms is the threshold an earn row paid
CREATE INDEX IF NOT EXISTS reward_ledger_consumed
    ON reward_ledger (campaign_id, user_id, period_key, required_ms) WHERE entry_kind = 'earn';
CREATE INDEX IF NOT EXISTS reward_ledger_reversal  ON reward_ledger (reversal_of) WHERE reversal_of IS NOT NULL;

CREATE TABLE IF NOT EXISTS reward_claims (
    id               BIGINT      PRIMARY KEY,
    user_id          BIGINT      NOT NULL,
    idem_key         TEXT        NOT NULL UNIQUE,
    asset            TEXT        NOT NULL,
    amount           BIGINT      NOT NULL,
    ledger_ids       BIGINT[]    NOT NULL,
    wallet_entry_ref TEXT        NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS reward_claims_user ON reward_claims (user_id, created_at DESC);

-- ─── Projections (rebuildable from the ledger) ──────────────────────────────
CREATE TABLE IF NOT EXISTS reward_daily (
    user_id       BIGINT  NOT NULL,
    day           DATE    NOT NULL,
    asset         TEXT    NOT NULL,
    earned_amt    BIGINT  NOT NULL DEFAULT 0,
    issued_amt    BIGINT  NOT NULL DEFAULT 0,
    claimable_amt BIGINT  NOT NULL DEFAULT 0,
    claimed_amt   BIGINT  NOT NULL DEFAULT 0,
    reversed_amt  BIGINT  NOT NULL DEFAULT 0,
    count         INTEGER NOT NULL DEFAULT 0,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, day, asset)
);
CREATE INDEX IF NOT EXISTS reward_daily_day ON reward_daily (day);

CREATE TABLE IF NOT EXISTS reward_platform_daily (
    day                DATE    NOT NULL,
    campaign_id        BIGINT  NOT NULL,
    asset              TEXT    NOT NULL,
    earned_amt         BIGINT  NOT NULL DEFAULT 0,
    issued_amt         BIGINT  NOT NULL DEFAULT 0,
    claimable_amt      BIGINT  NOT NULL DEFAULT 0,
    claimed_amt        BIGINT  NOT NULL DEFAULT 0,
    reversed_amt       BIGINT  NOT NULL DEFAULT 0,
    count              INTEGER NOT NULL DEFAULT 0,
    users              INTEGER NOT NULL DEFAULT 0,
    thresholds_reached INTEGER NOT NULL DEFAULT 0,
    blocked_count      INTEGER NOT NULL DEFAULT 0,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (day, campaign_id, asset)
);

-- ─── Gift metrics cache (business-calendar day; rebuildable from live_gifts) ─
CREATE TABLE IF NOT EXISTS reward_user_metrics (
    user_id        BIGINT  NOT NULL,
    day            DATE    NOT NULL,
    received_coins BIGINT  NOT NULL DEFAULT 0,
    received_count INTEGER NOT NULL DEFAULT 0,
    sent_coins     BIGINT  NOT NULL DEFAULT 0,
    sent_count     INTEGER NOT NULL DEFAULT 0,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, day)
);
CREATE TABLE IF NOT EXISTS reward_gifter_days (
    user_id BIGINT NOT NULL,
    day     DATE   NOT NULL,
    peer_id BIGINT NOT NULL,
    PRIMARY KEY (user_id, day, peer_id)
);
CREATE TABLE IF NOT EXISTS reward_recipient_days (
    user_id BIGINT NOT NULL,
    day     DATE   NOT NULL,
    peer_id BIGINT NOT NULL,
    PRIMARY KEY (user_id, day, peer_id)
);
CREATE INDEX IF NOT EXISTS live_gifts_receiver_time ON live_gifts (receiver_id, created_at DESC);
CREATE INDEX IF NOT EXISTS live_gifts_sender_time   ON live_gifts (sender_id, created_at DESC);

-- ─── Work queues ────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS reward_dirty (
    user_id        BIGINT      PRIMARY KEY,
    mask           INTEGER     NOT NULL DEFAULT 0,
    first_dirty_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    next_eval_at   TIMESTAMPTZ NOT NULL,
    attempts       INTEGER     NOT NULL DEFAULT 0,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS reward_dirty_due ON reward_dirty (next_eval_at);

CREATE TABLE IF NOT EXISTS reward_repair_queue (
    id           BIGINT      PRIMARY KEY,
    kind         TEXT        NOT NULL,
    user_id      BIGINT      NOT NULL,
    campaign_id  BIGINT      NOT NULL DEFAULT 0,
    period_key   TEXT        NOT NULL DEFAULT '',
    threshold_ms BIGINT      NOT NULL DEFAULT 0,
    finding_id   BIGINT,
    attempts     INTEGER     NOT NULL DEFAULT 0,
    next_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    state        TEXT        NOT NULL DEFAULT 'pending', -- pending · done · failed
    last_error   TEXT        NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS reward_repair_due ON reward_repair_queue (next_at) WHERE state = 'pending';
CREATE UNIQUE INDEX IF NOT EXISTS reward_repair_one_pending
    ON reward_repair_queue (kind, user_id, campaign_id, period_key, threshold_ms) WHERE state = 'pending';

CREATE TABLE IF NOT EXISTS reward_outbox (
    id              BIGINT      PRIMARY KEY,
    ledger_id       BIGINT      NOT NULL,
    channel         TEXT        NOT NULL,        -- push · notice · live_toast
    state           TEXT        NOT NULL DEFAULT 'pending', -- pending · processing · sent · failed
    attempts        INTEGER     NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_error      TEXT        NOT NULL DEFAULT '',
    sent_at         TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (ledger_id, channel)
);
CREATE INDEX IF NOT EXISTS reward_outbox_due ON reward_outbox (next_attempt_at) WHERE state IN ('pending','failed');

CREATE TABLE IF NOT EXISTS reward_findings (
    id              BIGINT      PRIMARY KEY,
    kind            TEXT        NOT NULL,
    severity        SMALLINT    NOT NULL DEFAULT 2,  -- 1 info · 2 warn · 3 error
    user_id         BIGINT      NOT NULL DEFAULT 0,
    campaign_id     BIGINT      NOT NULL DEFAULT 0,
    period_key      TEXT        NOT NULL DEFAULT '',
    threshold_ms    BIGINT      NOT NULL DEFAULT 0,
    ledger_id       BIGINT,
    detail          JSONB       NOT NULL DEFAULT '{}'::jsonb,
    found_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    repaired_at     TIMESTAMPTZ,
    repair_attempts INTEGER     NOT NULL DEFAULT 0,
    next_retry_at   TIMESTAMPTZ,
    resolved_at     TIMESTAMPTZ,
    resolved_by     BIGINT
);
CREATE INDEX IF NOT EXISTS reward_findings_open ON reward_findings (found_at DESC) WHERE resolved_at IS NULL;
CREATE INDEX IF NOT EXISTS reward_findings_user ON reward_findings (user_id, found_at DESC);
-- one OPEN finding per (kind, user, campaign, period, threshold); history stays
CREATE UNIQUE INDEX IF NOT EXISTS reward_findings_dedupe
    ON reward_findings (kind, user_id, campaign_id, period_key, threshold_ms) WHERE resolved_at IS NULL;

CREATE TABLE IF NOT EXISTS reward_audit (
    id          BIGINT      PRIMARY KEY,
    actor_id    BIGINT      NOT NULL DEFAULT 0,
    campaign_id BIGINT      NOT NULL DEFAULT 0,
    version_id  BIGINT      NOT NULL DEFAULT 0,
    action      TEXT        NOT NULL,
    before      JSONB       NOT NULL DEFAULT '{}'::jsonb,
    after       JSONB       NOT NULL DEFAULT '{}'::jsonb,
    at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS reward_audit_campaign ON reward_audit (campaign_id, at DESC);

CREATE TABLE IF NOT EXISTS reward_cursors (
    name            TEXT        PRIMARY KEY,
    last_created_at TIMESTAMPTZ NOT NULL DEFAULT '1970-01-01',
    last_id         BIGINT      NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS reward_failed_events (
    event_id   BIGINT      PRIMARY KEY,
    user_id    BIGINT      NOT NULL,
    attempts   INTEGER     NOT NULL DEFAULT 0,
    last_error TEXT        NOT NULL DEFAULT '',
    next_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS reward_failed_events_due ON reward_failed_events (next_at);

-- ─── Settings (developer defaults; editable in the dashboard) ───────────────
INSERT INTO app_settings (key, value) VALUES
    ('reward.enabled',                 'false'),
    ('reward.event_lag_sec',           '3'),
    ('reward.sweeper_interval_sec',    '20'),
    ('reward.dirty_debounce_ms',       '2000'),
    ('reward.scheduler_backoff_sec',   '20'),
    ('reward.processing_grace_ms',     '21600000'),
    ('reward.reconcile_recent_days',   '2'),
    ('reward.reconcile_deep_days',     '30'),
    ('reward.repair_per_sec',          '50'),
    ('reward.repair_max_batch',        '500'),
    ('reward.max_active_campaigns',    '50'),
    ('reward.max_levels',              '20'),
    ('reward.rolling_window_max_days', '30'),
    ('reward.metrics_mode',            '"direct"'),
    ('reward.retention_dirty_days',    '7'),
    ('reward.hint_channel_size',       '10000')
ON CONFLICT (key) DO NOTHING;

-- ─── Permissions ────────────────────────────────────────────────────────────
INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 167, 'reward.view', 'View live rewards, payouts and health', 'rewards', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'reward.view');
INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 168, 'reward.manage_policy', 'Create and activate reward campaigns', 'rewards', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'reward.manage_policy');
INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 169, 'reward.issue_manual', 'Issue manual rewards and reversals', 'rewards', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'reward.issue_manual');
INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 170, 'reward.reconcile', 'Run reward reconciliation and rebuilds', 'rewards', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'reward.reconcile');
INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 171, 'reward.resolve', 'Resolve reward findings', 'rewards', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'reward.resolve');
INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 172, 'reward.claim_manage', 'Manage reward claims', 'rewards', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'reward.claim_manage');

INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT r.id, p.id, 4
FROM permissions p, (VALUES (9), (10)) AS r(id)
WHERE p.slug IN ('reward.view','reward.manage_policy','reward.issue_manual','reward.reconcile','reward.resolve','reward.claim_manage')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down

DELETE FROM user_permissions WHERE permission_id IN (167,168,169,170,171,172);
DELETE FROM role_permissions WHERE permission_id IN (167,168,169,170,171,172);
DELETE FROM permissions WHERE id IN (167,168,169,170,171,172);
DELETE FROM app_settings WHERE key LIKE 'reward.%';

DROP INDEX IF EXISTS live_gifts_receiver_time;
DROP INDEX IF EXISTS live_gifts_sender_time;

DROP TABLE IF EXISTS reward_failed_events;
DROP TABLE IF EXISTS reward_cursors;
DROP TABLE IF EXISTS reward_audit;
DROP TABLE IF EXISTS reward_findings;
DROP TABLE IF EXISTS reward_outbox;
DROP TABLE IF EXISTS reward_repair_queue;
DROP TABLE IF EXISTS reward_dirty;
DROP TABLE IF EXISTS reward_recipient_days;
DROP TABLE IF EXISTS reward_gifter_days;
DROP TABLE IF EXISTS reward_user_metrics;
DROP TABLE IF EXISTS reward_platform_daily;
DROP TABLE IF EXISTS reward_daily;
DROP TABLE IF EXISTS reward_claims;
DROP TABLE IF EXISTS reward_ledger;
DROP TABLE IF EXISTS reward_progress;
DROP TABLE IF EXISTS reward_thresholds;
DROP TABLE IF EXISTS reward_policy_levels;
DROP TABLE IF EXISTS reward_policy_versions;
DROP TABLE IF EXISTS reward_campaigns;

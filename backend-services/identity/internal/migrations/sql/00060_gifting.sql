-- +goose Up

-- ═══════════════════════════════════════════════════════════════════════════
-- Gifting engine (schema `gifting`)
--
-- A bounded service with its own schema. The catalog (public.gifts /
-- public.gift_categories) stays shared reference data; everything that
-- happens *because* a gift was sent lives here and is classified as:
--
--   I  immutable fact / ledger   gifting.gifts, gift_participants,
--                                 distribution_ledger, progress_events
--   P  rebuildable projection    user_daily, peer_daily, room_contrib,
--                                 platform_daily
--   C  configuration             policies, policy_versions, conversion,
--                                 catalog_versions, gift_category_links
--
-- Rules: a fact is never recalculated from today's policy (every fact pins
-- the versions that produced it); facts are never deleted (reversal is a
-- compensating event); fact tables are RANGE-partitioned on time with the
-- partition key in every PK/UNIQUE; no FKs on hot fact tables; projections
-- can be truncated and replayed from facts.
--
-- The legacy public.live_gifts table is copied into gifting.gifts and
-- replaced by a compatibility VIEW with the same columns so existing readers
-- (levels, rewards, statements) keep working unchanged.
-- ═══════════════════════════════════════════════════════════════════════════

CREATE SCHEMA IF NOT EXISTS gifting;

-- ─── Catalog: tree + multi-category links + versions (C) ────────────────────
ALTER TABLE gift_categories ADD COLUMN IF NOT EXISTS parent_id BIGINT;
CREATE INDEX IF NOT EXISTS gift_categories_parent ON gift_categories (parent_id, sort_order) WHERE parent_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS gifting.gift_category_links (
    gift_id     BIGINT      NOT NULL,
    category_id BIGINT      NOT NULL,
    sort_order  INTEGER     NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (gift_id, category_id)
);
CREATE INDEX IF NOT EXISTS gift_category_links_category ON gifting.gift_category_links (category_id, sort_order, gift_id);
INSERT INTO gifting.gift_category_links (gift_id, category_id)
SELECT id, category_id FROM gifts
ON CONFLICT DO NOTHING;

-- Every catalog mutation inserts a new version; facts pin the version they
-- were sent under so history renders the category of that moment.
CREATE TABLE IF NOT EXISTS gifting.catalog_versions (
    version    BIGSERIAL   PRIMARY KEY,
    snapshot   JSONB       NOT NULL,
    created_by BIGINT      NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ─── Conversion: coins → distributable value → diamonds (C, versioned) ──────
CREATE TABLE IF NOT EXISTS gifting.conversion_versions (
    version           INTEGER     PRIMARY KEY,
    coin_value_num    BIGINT      NOT NULL DEFAULT 1,
    coin_value_den    BIGINT      NOT NULL DEFAULT 1,
    value_diamond_num BIGINT      NOT NULL DEFAULT 1,
    value_diamond_den BIGINT      NOT NULL DEFAULT 1,
    note              TEXT        NOT NULL DEFAULT '',
    created_by        BIGINT      NOT NULL DEFAULT 0,
    activated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (coin_value_num > 0 AND coin_value_den > 0 AND value_diamond_num > 0 AND value_diamond_den > 0)
);
INSERT INTO gifting.conversion_versions (version, note) VALUES (1, '1 coin = 1 value = 1 diamond')
ON CONFLICT DO NOTHING;

-- ─── Policies (C, immutable versions) ───────────────────────────────────────
CREATE TABLE IF NOT EXISTS gifting.policies (
    id                 BIGINT      PRIMARY KEY,
    kind               TEXT        NOT NULL,                 -- eligibility · distribution · program
    scope_kind         TEXT        NOT NULL DEFAULT 'global', -- global · category · gift
    scope_id           BIGINT      NOT NULL DEFAULT 0,
    name               TEXT        NOT NULL,
    description        TEXT        NOT NULL DEFAULT '',
    status             TEXT        NOT NULL DEFAULT 'draft',  -- draft · active · suspended · retired
    priority           INTEGER     NOT NULL DEFAULT 0,
    current_version_id BIGINT,
    created_by         BIGINT      NOT NULL DEFAULT 0,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (kind IN ('eligibility','distribution','program')),
    CHECK (scope_kind IN ('global','category','gift')),
    CHECK (status IN ('draft','active','suspended','retired'))
);
CREATE INDEX IF NOT EXISTS policies_scope ON gifting.policies (kind, scope_kind, scope_id, priority DESC) WHERE status = 'active';

CREATE TABLE IF NOT EXISTS gifting.policy_versions (
    id           BIGINT      PRIMARY KEY,
    policy_id    BIGINT      NOT NULL REFERENCES gifting.policies (id),
    version_no   INTEGER     NOT NULL,
    status       TEXT        NOT NULL DEFAULT 'draft',      -- draft · active · retired
    body         JSONB       NOT NULL,
    summary      TEXT        NOT NULL DEFAULT '',           -- plain-English sentence rendered at save
    activation   TEXT        NOT NULL DEFAULT 'immediate',  -- immediate · new_periods · new_sessions
    activated_by BIGINT,
    activated_at TIMESTAMPTZ,
    retired_at   TIMESTAMPTZ,
    created_by   BIGINT      NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (policy_id, version_no),
    CHECK (status IN ('draft','active','retired')),
    CHECK (activation IN ('immediate','new_periods','new_sessions'))
);

-- ─── Facts (I): the gift event ──────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS gifting.gifts (
    id                      BIGINT      NOT NULL,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    day                     DATE        NOT NULL,              -- business day (live-time calendar)
    room_id                 BIGINT      NOT NULL DEFAULT 0,
    sender_id               BIGINT      NOT NULL,
    receiver_id             BIGINT      NOT NULL,
    gift_id                 BIGINT      NOT NULL,
    gift_title              TEXT        NOT NULL DEFAULT '',
    unit_coins              BIGINT      NOT NULL,
    count                   INTEGER     NOT NULL DEFAULT 1,
    total_coins             BIGINT      NOT NULL,
    combo                   INTEGER     NOT NULL DEFAULT 1,
    idem_key                TEXT        NOT NULL,
    receiver_diamonds       BIGINT      NOT NULL DEFAULT 0,
    platform_diamonds       BIGINT      NOT NULL DEFAULT 0,
    share_diamonds          BIGINT      NOT NULL DEFAULT 0,  -- upline / relation shares
    cashback_coins          BIGINT      NOT NULL DEFAULT 0,  -- sender cashback
    status                  SMALLINT    NOT NULL DEFAULT 1,  -- 1 committed · 2 reversed · 3 voided
    reversed_by             BIGINT,
    reversed_at             TIMESTAMPTZ,
    reverse_reason          TEXT        NOT NULL DEFAULT '',
    sender_role_id          SMALLINT    NOT NULL DEFAULT 0,
    receiver_role_id        SMALLINT    NOT NULL DEFAULT 0,
    live_role               SMALLINT    NOT NULL DEFAULT 0,  -- receiver in room: 0 none · 1 host · 2 guest · 3 viewer
    live_mode               SMALLINT    NOT NULL DEFAULT 0,  -- 0 none · 1 audio · 2 video
    pk_match_id             BIGINT      NOT NULL DEFAULT 0,
    pk_side                 SMALLINT    NOT NULL DEFAULT 0,  -- 0 none · 1 left · 2 right
    catalog_version         BIGINT      NOT NULL DEFAULT 0,
    conversion_version      INTEGER     NOT NULL DEFAULT 1,
    distributable_value     BIGINT      NOT NULL DEFAULT 0,
    eligibility_version_id  BIGINT      NOT NULL DEFAULT 0,
    distribution_version_id BIGINT      NOT NULL DEFAULT 0,
    program_version_ids     BIGINT[]    NOT NULL DEFAULT '{}',
    analytics_excluded      BOOLEAN     NOT NULL DEFAULT FALSE,
    PRIMARY KEY (id, created_at),
    CHECK (count > 0 AND total_coins >= 0),
    CHECK (status IN (1, 2, 3))
) PARTITION BY RANGE (created_at);
CREATE INDEX IF NOT EXISTS gifts_receiver_time ON gifting.gifts (receiver_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS gifts_sender_time   ON gifting.gifts (sender_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS gifts_room          ON gifting.gifts (room_id, id DESC) WHERE room_id > 0;
CREATE INDEX IF NOT EXISTS gifts_pk            ON gifting.gifts (pk_match_id, id) WHERE pk_match_id > 0;
CREATE INDEX IF NOT EXISTS gifts_not_committed ON gifting.gifts (status, created_at) WHERE status <> 1;
CREATE INDEX IF NOT EXISTS gifts_created_brin  ON gifting.gifts USING BRIN (created_at);

-- Exactly-once on the client idempotency key, independent of partitioning.
-- Rows are pruned after gift.idem_retention_days; the fact keeps idem_key.
CREATE TABLE IF NOT EXISTS gifting.gift_idem (
    idem_key   TEXT        PRIMARY KEY,
    gift_id    BIGINT      NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS gift_idem_created ON gifting.gift_idem (created_at);

-- The relationship chain at send time (normalised, not JSON). depth 0 is the
-- party itself; 1 = direct upline; … Never updated when people move agency.
CREATE TABLE IF NOT EXISTS gifting.gift_participants (
    gift_id       BIGINT      NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL,
    side          SMALLINT    NOT NULL,          -- 1 receiver chain · 2 sender chain
    depth         SMALLINT    NOT NULL,
    user_id       BIGINT      NOT NULL,
    role_id       SMALLINT    NOT NULL DEFAULT 0,
    membership_id BIGINT      NOT NULL DEFAULT 0,
    PRIMARY KEY (gift_id, side, depth, created_at)
) PARTITION BY RANGE (created_at);
CREATE INDEX IF NOT EXISTS gift_participants_user ON gifting.gift_participants (user_id, created_at DESC) WHERE depth > 0;

-- ─── Distribution ledger (I): who got what from each gift ───────────────────
CREATE TABLE IF NOT EXISTS gifting.distribution_ledger (
    id                  BIGINT      NOT NULL,
    created_at          TIMESTAMPTZ NOT NULL,
    gift_id             BIGINT      NOT NULL,
    kind                SMALLINT    NOT NULL DEFAULT 1,     -- 1 allocation · 2 reversal
    target              TEXT        NOT NULL,               -- receiver · sender · platform · direct_upline · upline_by_role · upline_by_depth · any_upline · pk_winner · pk_loser
    relation            TEXT        NOT NULL DEFAULT '',    -- self · direct · upline · platform
    depth               SMALLINT    NOT NULL DEFAULT 0,
    beneficiary_id      BIGINT      NOT NULL DEFAULT 0,     -- 0 = unassigned (platform without account)
    beneficiary_role_id SMALLINT    NOT NULL DEFAULT 0,
    bps                 INTEGER     NOT NULL DEFAULT 0,
    fixed               BIGINT      NOT NULL DEFAULT 0,
    value               BIGINT      NOT NULL DEFAULT 0,
    diamonds            BIGINT      NOT NULL DEFAULT 0,
    coins               BIGINT      NOT NULL DEFAULT 0,
    idem                TEXT        NOT NULL,
    wallet_entry_id     BIGINT,
    settle_state        SMALLINT    NOT NULL DEFAULT 2,     -- 1 inline · 2 pending · 3 settled · 4 failed · 5 skipped
    settled_at          TIMESTAMPTZ,
    attempts            INTEGER     NOT NULL DEFAULT 0,
    last_error          TEXT        NOT NULL DEFAULT '',
    calc                JSONB,
    PRIMARY KEY (id, created_at),
    UNIQUE (idem, created_at),
    CHECK (kind IN (1, 2)),
    CHECK (settle_state IN (1, 2, 3, 4, 5))
) PARTITION BY RANGE (created_at);
CREATE INDEX IF NOT EXISTS distribution_gift        ON gifting.distribution_ledger (gift_id);
CREATE INDEX IF NOT EXISTS distribution_beneficiary ON gifting.distribution_ledger (beneficiary_id, created_at DESC) WHERE beneficiary_id > 0;
CREATE INDEX IF NOT EXISTS distribution_pending     ON gifting.distribution_ledger (created_at, id) WHERE settle_state = 2;

-- ─── Progress events (I): the rebuild source for cumulative programs ────────
CREATE TABLE IF NOT EXISTS gifting.progress_events (
    id           BIGINT      NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL,
    gift_id      BIGINT      NOT NULL,
    kind         SMALLINT    NOT NULL DEFAULT 1,  -- 1 gift · 2 reversal
    sender_id    BIGINT      NOT NULL,
    receiver_id  BIGINT      NOT NULL,
    coins        BIGINT      NOT NULL,
    value        BIGINT      NOT NULL,
    category_ids BIGINT[]    NOT NULL DEFAULT '{}',
    live_role    SMALLINT    NOT NULL DEFAULT 0,
    live_mode    SMALLINT    NOT NULL DEFAULT 0,
    pk_match_id  BIGINT      NOT NULL DEFAULT 0,
    pk_side      SMALLINT    NOT NULL DEFAULT 0,
    room_id      BIGINT      NOT NULL DEFAULT 0,
    day          DATE        NOT NULL,
    PRIMARY KEY (id, created_at)
) PARTITION BY RANGE (created_at);

-- ─── Projections (P) ────────────────────────────────────────────────────────
-- Per user per business day per direction: the hot counter the live HUD and
-- "today" cards read. One row per side per gift is updated inline.
CREATE TABLE IF NOT EXISTS gifting.user_daily (
    user_id        BIGINT      NOT NULL,
    day            DATE        NOT NULL,
    direction      SMALLINT    NOT NULL,            -- 1 received · 2 sent
    coins          BIGINT      NOT NULL DEFAULT 0,
    value          BIGINT      NOT NULL DEFAULT 0,
    diamonds       BIGINT      NOT NULL DEFAULT 0,  -- received: diamonds landed · sent: 0
    cashback_coins BIGINT      NOT NULL DEFAULT 0,  -- sent: cashback earned
    count          INTEGER     NOT NULL DEFAULT 0,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, day, direction),
    CHECK (direction IN (1, 2))
) PARTITION BY RANGE (day);
CREATE INDEX IF NOT EXISTS user_daily_lookup ON gifting.user_daily (user_id, direction, day DESC) INCLUDE (coins, diamonds, count, cashback_coins);

-- Per user per day per peer per gift: lists, top senders, "who sent what".
CREATE TABLE IF NOT EXISTS gifting.peer_daily (
    user_id      BIGINT      NOT NULL,
    day          DATE        NOT NULL,
    direction    SMALLINT    NOT NULL,
    peer_id      BIGINT      NOT NULL,
    gift_id      BIGINT      NOT NULL,
    coins        BIGINT      NOT NULL DEFAULT 0,
    diamonds     BIGINT      NOT NULL DEFAULT 0,
    count        INTEGER     NOT NULL DEFAULT 0,
    last_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_gift_id BIGINT      NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, day, direction, peer_id, gift_id),
    CHECK (direction IN (1, 2))
) PARTITION BY RANGE (day);
CREATE INDEX IF NOT EXISTS peer_daily_top ON gifting.peer_daily (user_id, direction, day, diamonds DESC);

-- Per room: "this live" contributors without scanning facts.
CREATE TABLE IF NOT EXISTS gifting.room_contrib (
    room_id     BIGINT      NOT NULL,
    receiver_id BIGINT      NOT NULL,
    sender_id   BIGINT      NOT NULL,
    coins       BIGINT      NOT NULL DEFAULT 0,
    diamonds    BIGINT      NOT NULL DEFAULT 0,
    count       INTEGER     NOT NULL DEFAULT 0,
    last_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (room_id, receiver_id, sender_id)
);
CREATE INDEX IF NOT EXISTS room_contrib_top ON gifting.room_contrib (room_id, receiver_id, coins DESC);

-- Platform totals as 32 shard rows per day (summed at read; no hot row).
CREATE TABLE IF NOT EXISTS gifting.platform_daily (
    day               DATE     NOT NULL,
    shard             SMALLINT NOT NULL,
    coins             BIGINT   NOT NULL DEFAULT 0,
    value             BIGINT   NOT NULL DEFAULT 0,
    receiver_diamonds BIGINT   NOT NULL DEFAULT 0,
    platform_diamonds BIGINT   NOT NULL DEFAULT 0,
    share_diamonds    BIGINT   NOT NULL DEFAULT 0,
    cashback_coins    BIGINT   NOT NULL DEFAULT 0,
    count             BIGINT   NOT NULL DEFAULT 0,
    PRIMARY KEY (day, shard)
);

-- ─── Operational ────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS gifting.outbox (
    id         BIGINT      PRIMARY KEY,
    gift_id    BIGINT      NOT NULL DEFAULT 0,
    user_id    BIGINT      NOT NULL,
    channel    TEXT        NOT NULL,          -- notice · push
    payload    JSONB       NOT NULL,
    attempts   INTEGER     NOT NULL DEFAULT 0,
    next_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    done_at    TIMESTAMPTZ,
    last_error TEXT        NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS outbox_due ON gifting.outbox (next_at, id) WHERE done_at IS NULL;

CREATE TABLE IF NOT EXISTS gifting.audit (
    id         BIGINT      PRIMARY KEY,
    actor_id   BIGINT      NOT NULL DEFAULT 0,
    action     TEXT        NOT NULL,
    entity     TEXT        NOT NULL DEFAULT '',
    entity_id  BIGINT      NOT NULL DEFAULT 0,
    detail     JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS gifting_audit_entity ON gifting.audit (entity, entity_id, id DESC);

-- ─── Partition manager ──────────────────────────────────────────────────────
-- Daily partitions for fact tables, monthly for day-keyed projections, plus a
-- catch-all for anything older than yesterday (legacy copy) and a DEFAULT
-- partition so a missed run never fails a write. Called here, then by the
-- gifting worker every hour with gift.partition_days_ahead.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION gifting.ensure_partitions(days_ahead INTEGER) RETURNS INTEGER
LANGUAGE plpgsql AS $$
DECLARE
    t       TEXT;
    d       DATE;
    m       DATE;
    made    INTEGER := 0;
    start_d DATE := current_date - 1;
    start_m DATE := date_trunc('month', current_date)::date;
BEGIN
    FOREACH t IN ARRAY ARRAY['gifts', 'gift_participants', 'distribution_ledger', 'progress_events'] LOOP
        EXECUTE format('CREATE TABLE IF NOT EXISTS gifting.%I PARTITION OF gifting.%I FOR VALUES FROM (MINVALUE) TO (%L)',
                       t || '_legacy', t, start_d::timestamptz);
        EXECUTE format('CREATE TABLE IF NOT EXISTS gifting.%I PARTITION OF gifting.%I DEFAULT', t || '_default', t);
        d := start_d;
        WHILE d <= current_date + days_ahead LOOP
            EXECUTE format('CREATE TABLE IF NOT EXISTS gifting.%I PARTITION OF gifting.%I FOR VALUES FROM (%L) TO (%L)',
                           t || '_p' || to_char(d, 'YYYYMMDD'), t, d::timestamptz, (d + 1)::timestamptz);
            made := made + 1;
            d := d + 1;
        END LOOP;
    END LOOP;
    FOREACH t IN ARRAY ARRAY['user_daily', 'peer_daily'] LOOP
        EXECUTE format('CREATE TABLE IF NOT EXISTS gifting.%I PARTITION OF gifting.%I FOR VALUES FROM (MINVALUE) TO (%L)',
                       t || '_legacy', t, start_m);
        EXECUTE format('CREATE TABLE IF NOT EXISTS gifting.%I PARTITION OF gifting.%I DEFAULT', t || '_default', t);
        m := start_m;
        WHILE m <= (current_date + days_ahead) LOOP
            EXECUTE format('CREATE TABLE IF NOT EXISTS gifting.%I PARTITION OF gifting.%I FOR VALUES FROM (%L) TO (%L)',
                           t || '_m' || to_char(m, 'YYYYMM'), t, m, (m + INTERVAL '1 month')::date);
            made := made + 1;
            m := (m + INTERVAL '1 month')::date;
        END LOOP;
    END LOOP;
    RETURN made;
END;
$$;
-- +goose StatementEnd

SELECT gifting.ensure_partitions(14);

-- ─── Legacy copy + compatibility view ───────────────────────────────────────
INSERT INTO gifting.gifts (id, created_at, day, room_id, sender_id, receiver_id, gift_id, gift_title, unit_coins, count,
                           total_coins, combo, idem_key, receiver_diamonds, platform_diamonds, distributable_value)
SELECT id, created_at, (created_at AT TIME ZONE 'UTC')::date, room_id, sender_id, receiver_id, gift_id, gift_title, unit_coins, count,
       total_coins, combo, idem_key, receiver_diamonds, platform_diamonds, total_coins
FROM public.live_gifts
ON CONFLICT DO NOTHING;

INSERT INTO gifting.gift_idem (idem_key, gift_id, created_at)
SELECT idem_key, id, created_at FROM public.live_gifts
ON CONFLICT DO NOTHING;

INSERT INTO gifting.user_daily (user_id, day, direction, coins, value, diamonds, count)
SELECT receiver_id, day, 1, sum(total_coins), sum(total_coins), sum(receiver_diamonds), count(*) FROM gifting.gifts GROUP BY 1, 2
UNION ALL
SELECT sender_id, day, 2, sum(total_coins), sum(total_coins), 0, count(*) FROM gifting.gifts GROUP BY 1, 2
ON CONFLICT DO NOTHING;

INSERT INTO gifting.peer_daily (user_id, day, direction, peer_id, gift_id, coins, diamonds, count, last_at, last_gift_id)
SELECT receiver_id, day, 1, sender_id, gift_id, sum(total_coins), sum(receiver_diamonds), count(*), max(created_at), max(id) FROM gifting.gifts GROUP BY 1, 2, 4, 5
UNION ALL
SELECT sender_id, day, 2, receiver_id, gift_id, sum(total_coins), sum(receiver_diamonds), count(*), max(created_at), max(id) FROM gifting.gifts GROUP BY 1, 2, 4, 5
ON CONFLICT DO NOTHING;

INSERT INTO gifting.room_contrib (room_id, receiver_id, sender_id, coins, diamonds, count, last_at)
SELECT room_id, receiver_id, sender_id, sum(total_coins), sum(receiver_diamonds), count(*), max(created_at)
FROM gifting.gifts WHERE room_id > 0 GROUP BY 1, 2, 3
ON CONFLICT DO NOTHING;

DROP TABLE IF EXISTS public.live_gifts;
CREATE OR REPLACE VIEW public.live_gifts AS
SELECT id, room_id, sender_id, receiver_id, gift_id, gift_title, unit_coins, count, total_coins, combo, idem_key,
       created_at, receiver_diamonds, platform_diamonds
FROM gifting.gifts;

-- ─── Settings ───────────────────────────────────────────────────────────────
INSERT INTO app_settings (key, value) VALUES
    ('gift.enabled',                 'true'),
    ('gift.receiving_visibility',    '"everyone"'),
    ('gift.default_notify',          '{"chat":true,"notice_receiver":false,"notice_sender":false,"push_receiver":false,"push_sender":false,"push_min_coins":0}'),
    ('gift.max_count',               '99'),
    ('gift.chain_depth',             '8'),
    ('gift.rules_refresh_sec',       '30'),
    ('gift.settle_batch',            '200'),
    ('gift.settle_interval_ms',      '500'),
    ('gift.outbox_interval_ms',      '1000'),
    ('gift.idem_retention_days',     '7'),
    ('gift.partition_days_ahead',    '14'),
    ('gift.platform_fallback',       '"administrator"')
ON CONFLICT (key) DO NOTHING;

-- ─── Permissions ────────────────────────────────────────────────────────────
INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 173, 'gift.view', 'View gifting records, policies and health', 'gifting', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'gift.view');
INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 174, 'gift.manage', 'Create and activate gifting policies and catalog structure', 'gifting', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'gift.manage');
INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 175, 'gift.reverse', 'Reverse gifts and exclude records from analytics', 'gifting', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'gift.reverse');
INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 176, 'gift.repair', 'Run gifting reconciliation and repairs', 'gifting', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'gift.repair');

INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT r.id, p.id, 4
FROM permissions p, (VALUES (9), (10)) AS r(id)
WHERE p.slug IN ('gift.view','gift.manage','gift.reverse','gift.repair')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down

DELETE FROM user_permissions WHERE permission_id IN (173,174,175,176);
DELETE FROM role_permissions WHERE permission_id IN (173,174,175,176);
DELETE FROM permissions WHERE id IN (173,174,175,176);
DELETE FROM app_settings WHERE key LIKE 'gift.%';

DROP VIEW IF EXISTS public.live_gifts;
CREATE TABLE IF NOT EXISTS public.live_gifts (
    id                BIGINT      PRIMARY KEY,
    room_id           BIGINT      NOT NULL,
    sender_id         BIGINT      NOT NULL,
    receiver_id       BIGINT      NOT NULL,
    gift_id           BIGINT      NOT NULL,
    gift_title        TEXT        NOT NULL DEFAULT '',
    unit_coins        BIGINT      NOT NULL,
    count             INTEGER     NOT NULL DEFAULT 1,
    total_coins       BIGINT      NOT NULL,
    combo             INTEGER     NOT NULL DEFAULT 1,
    idem_key          TEXT        NOT NULL UNIQUE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    receiver_diamonds BIGINT      NOT NULL DEFAULT 0,
    platform_diamonds BIGINT      NOT NULL DEFAULT 0
);
INSERT INTO public.live_gifts (id, room_id, sender_id, receiver_id, gift_id, gift_title, unit_coins, count, total_coins, combo, idem_key, created_at, receiver_diamonds, platform_diamonds)
SELECT id, room_id, sender_id, receiver_id, gift_id, gift_title, unit_coins, count, total_coins, combo, idem_key, created_at, receiver_diamonds, platform_diamonds
FROM gifting.gifts ON CONFLICT DO NOTHING;
CREATE INDEX IF NOT EXISTS live_gifts_room     ON public.live_gifts (room_id, id DESC);
CREATE INDEX IF NOT EXISTS live_gifts_sender   ON public.live_gifts (sender_id, id DESC);
CREATE INDEX IF NOT EXISTS live_gifts_receiver ON public.live_gifts (receiver_id, id DESC);

DROP FUNCTION IF EXISTS gifting.ensure_partitions(INTEGER);
DROP TABLE IF EXISTS gifting.audit;
DROP TABLE IF EXISTS gifting.outbox;
DROP TABLE IF EXISTS gifting.platform_daily;
DROP TABLE IF EXISTS gifting.room_contrib;
DROP TABLE IF EXISTS gifting.peer_daily;
DROP TABLE IF EXISTS gifting.user_daily;
DROP TABLE IF EXISTS gifting.progress_events;
DROP TABLE IF EXISTS gifting.distribution_ledger;
DROP TABLE IF EXISTS gifting.gift_participants;
DROP TABLE IF EXISTS gifting.gift_idem;
DROP TABLE IF EXISTS gifting.gifts;
DROP TABLE IF EXISTS gifting.policy_versions;
DROP TABLE IF EXISTS gifting.policies;
DROP TABLE IF EXISTS gifting.conversion_versions;
DROP TABLE IF EXISTS gifting.catalog_versions;
DROP TABLE IF EXISTS gifting.gift_category_links;
ALTER TABLE gift_categories DROP COLUMN IF EXISTS parent_id;
DROP SCHEMA IF EXISTS gifting;

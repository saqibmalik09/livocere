-- +goose Up

-- ═══════════════════════════════════════════════════════════════════════════
-- Live time accounting
--
-- Verified live time = the interval covered by a server-owned open segment,
-- bounded by server-observed presence (last accepted heartbeat + allowance)
-- and finalised by a server transition. Nothing here accepts a duration from
-- a client. Two tables carry the truth:
--
--   live_time_open      one row per currently open segment, PK user_id —
--                       a person earns time on one stage at a time; HOT
--                       updated by checkpoints.
--   live_time_segments  immutable ledger, inserted once at close, monthly
--                       range partitions (+ DEFAULT so an insert can never
--                       fail for want of a partition).
--
-- Everything else (daily / monthly / totals / events) is a projection of the
-- ledger and can be rebuilt from it.
-- ═══════════════════════════════════════════════════════════════════════════

-- ─── Hot state: open segments ────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS live_time_open (
    user_id         BIGINT      PRIMARY KEY,
    segment_id      BIGINT      NOT NULL UNIQUE,
    room_id         BIGINT      NOT NULL,
    role            SMALLINT    NOT NULL,              -- 1 host · 2 cohost
    mode            SMALLINT    NOT NULL,              -- 1 audio · 2 video
    segment_no      INTEGER     NOT NULL,              -- 1,2,3… per (room,user)
    ref             TEXT        NOT NULL UNIQUE,       -- logical operation key
    started_at      TIMESTAMPTZ NOT NULL,
    last_seen_at    TIMESTAMPTZ NOT NULL,              -- server receipt of last beat
    first_beat_at   TIMESTAMPTZ,
    beats           INTEGER     NOT NULL DEFAULT 0,
    max_beat_gap_ms INTEGER     NOT NULL DEFAULT 0,
    gap_before_ms   INTEGER     NOT NULL DEFAULT 0,    -- silence before this segment
    gap_cause       SMALLINT    NOT NULL DEFAULT 0,    -- 0 none · 1 client · 2 platform
    allowance_ms    INTEGER     NOT NULL,
    calc_version    SMALLINT    NOT NULL DEFAULT 1,
    instance_id     TEXT        NOT NULL DEFAULT '',
    owner_seen_at   TIMESTAMPTZ NOT NULL,
    request_id      TEXT        NOT NULL DEFAULT '',
    seat_row        BIGINT      NOT NULL DEFAULT 0     -- live_seat_sessions.id for cohosts
) WITH (fillfactor = 50);
CREATE INDEX IF NOT EXISTS live_time_open_room_idx ON live_time_open (room_id);

-- ─── Immutable ledger ────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS live_time_segments (
    id              BIGINT      NOT NULL,
    room_id         BIGINT      NOT NULL,
    user_id         BIGINT      NOT NULL,
    role            SMALLINT    NOT NULL,
    mode            SMALLINT    NOT NULL,
    segment_no      INTEGER     NOT NULL,
    ref             TEXT        NOT NULL,
    started_at      TIMESTAMPTZ NOT NULL,
    ended_at        TIMESTAMPTZ NOT NULL,
    duration_ms     BIGINT      NOT NULL,
    end_reason      TEXT        NOT NULL,
    first_beat_at   TIMESTAMPTZ,
    last_seen_at    TIMESTAMPTZ NOT NULL,
    beats           INTEGER     NOT NULL DEFAULT 0,
    max_beat_gap_ms INTEGER     NOT NULL DEFAULT 0,
    gap_before_ms   INTEGER     NOT NULL DEFAULT 0,
    gap_cause       SMALLINT    NOT NULL DEFAULT 0,
    allowance_ms    INTEGER     NOT NULL,
    calc_version    SMALLINT    NOT NULL DEFAULT 1,
    instance_id     TEXT        NOT NULL DEFAULT '',
    source          SMALLINT    NOT NULL DEFAULT 1,    -- 1 live · 2 backfill
    agg_state       SMALLINT    NOT NULL DEFAULT 0,    -- 0 closed · 2 aggregated
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (started_at, id),
    CHECK (duration_ms >= 0 AND duration_ms <= 43200000),
    CHECK (ended_at >= started_at)
) PARTITION BY RANGE (started_at);

CREATE INDEX IF NOT EXISTS live_time_segments_user_idx ON live_time_segments (user_id, started_at DESC);
CREATE INDEX IF NOT EXISTS live_time_segments_room_idx ON live_time_segments (room_id, started_at);
CREATE INDEX IF NOT EXISTS live_time_segments_agg_idx  ON live_time_segments (agg_state) WHERE agg_state = 0;
CREATE UNIQUE INDEX IF NOT EXISTS live_time_segments_ref_idx ON live_time_segments (started_at, ref);

CREATE TABLE IF NOT EXISTS live_time_segments_default PARTITION OF live_time_segments DEFAULT;

-- Monthly partitions: previous month through four months ahead. The
-- maintenance worker keeps three months of headroom from here on.
-- +goose StatementBegin
DO $$
DECLARE
    m DATE := date_trunc('month', now())::date - INTERVAL '1 month';
    i INT;
BEGIN
    FOR i IN 0..5 LOOP
        EXECUTE format(
            'CREATE TABLE IF NOT EXISTS live_time_segments_%s PARTITION OF live_time_segments FOR VALUES FROM (%L) TO (%L)',
            to_char(m, 'YYYYMM'), m, m + INTERVAL '1 month');
        m := m + INTERVAL '1 month';
    END LOOP;
END $$;
-- +goose StatementEnd

-- ─── Projections ─────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS live_time_daily (
    user_id         BIGINT NOT NULL,
    day             DATE   NOT NULL,                   -- accounting-day label
    host_video_ms   BIGINT NOT NULL DEFAULT 0,
    host_audio_ms   BIGINT NOT NULL DEFAULT 0,
    cohost_video_ms BIGINT NOT NULL DEFAULT 0,
    cohost_audio_ms BIGINT NOT NULL DEFAULT 0,
    hist_ms         BIGINT NOT NULL DEFAULT 0,         -- of the above, backfilled (inferred)
    rev             INTEGER NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, day)
);
CREATE INDEX IF NOT EXISTS live_time_daily_day_idx ON live_time_daily (day, user_id);

CREATE TABLE IF NOT EXISTS live_time_monthly (
    user_id         BIGINT NOT NULL,
    month           DATE   NOT NULL,                   -- first day of the month
    host_video_ms   BIGINT NOT NULL DEFAULT 0,
    host_audio_ms   BIGINT NOT NULL DEFAULT 0,
    cohost_video_ms BIGINT NOT NULL DEFAULT 0,
    cohost_audio_ms BIGINT NOT NULL DEFAULT 0,
    hist_ms         BIGINT NOT NULL DEFAULT 0,
    rev             INTEGER NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, month)
);

CREATE TABLE IF NOT EXISTS live_time_totals (
    user_id         BIGINT PRIMARY KEY,
    host_video_ms   BIGINT NOT NULL DEFAULT 0,
    host_audio_ms   BIGINT NOT NULL DEFAULT 0,
    cohost_video_ms BIGINT NOT NULL DEFAULT 0,
    cohost_audio_ms BIGINT NOT NULL DEFAULT 0,
    hist_ms         BIGINT NOT NULL DEFAULT 0,
    rev             INTEGER NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- The calendar the projections were built with. The aggregator refuses to
-- run while settings disagree with this row; a change is an explicit rebuild.
CREATE TABLE IF NOT EXISTS live_time_agg_meta (
    id            SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    day_tz        TEXT     NOT NULL DEFAULT 'UTC',
    day_start_min SMALLINT NOT NULL DEFAULT 0,         -- minutes after local midnight
    week_start    SMALLINT NOT NULL DEFAULT 1,         -- 0 Sunday … 6 Saturday
    calc_version  SMALLINT NOT NULL DEFAULT 1,
    activated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    rebuild_state JSONB    NOT NULL DEFAULT '{}'::jsonb
);
INSERT INTO live_time_agg_meta (id) VALUES (1) ON CONFLICT (id) DO NOTHING;

-- ─── Verified-time outbox (reward boundary) ──────────────────────────────────
CREATE TABLE IF NOT EXISTS live_time_events (
    id           BIGINT PRIMARY KEY,
    user_id      BIGINT NOT NULL,
    segment_id   BIGINT NOT NULL,
    room_id      BIGINT NOT NULL,
    day          DATE   NOT NULL,
    role         SMALLINT NOT NULL,
    mode         SMALLINT NOT NULL,
    delta_ms     BIGINT NOT NULL,
    daily_rev    INTEGER NOT NULL,                     -- daily revision AFTER this delta
    calc_version SMALLINT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (segment_id, day)
);
CREATE INDEX IF NOT EXISTS live_time_events_user_day_idx ON live_time_events (user_id, day);

-- ─── Audit: transitions only, never heartbeats ───────────────────────────────
CREATE TABLE IF NOT EXISTS live_time_audit (
    id          BIGINT PRIMARY KEY,
    room_id     BIGINT NOT NULL,
    user_id     BIGINT NOT NULL,
    segment_id  BIGINT NOT NULL DEFAULT 0,
    at          TIMESTAMPTZ NOT NULL,
    event       SMALLINT NOT NULL,
    request_id  TEXT  NOT NULL DEFAULT '',
    instance_id TEXT  NOT NULL DEFAULT '',
    detail      JSONB NOT NULL DEFAULT '{}'::jsonb
);
CREATE INDEX IF NOT EXISTS live_time_audit_room_idx ON live_time_audit (room_id, at);
CREATE INDEX IF NOT EXISTS live_time_audit_user_idx ON live_time_audit (user_id, at DESC);

-- ─── Reconciliation findings ─────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS live_time_findings (
    id          BIGINT PRIMARY KEY,
    kind        TEXT     NOT NULL,
    severity    SMALLINT NOT NULL,                     -- 1 info · 2 warn · 3 error
    user_id     BIGINT   NOT NULL DEFAULT 0,
    room_id     BIGINT   NOT NULL DEFAULT 0,
    day         DATE,
    detail      JSONB    NOT NULL DEFAULT '{}'::jsonb,
    found_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at TIMESTAMPTZ,
    resolved_by BIGINT
);
CREATE INDEX IF NOT EXISTS live_time_findings_open_idx ON live_time_findings (severity DESC, id DESC) WHERE resolved_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS live_time_findings_dedupe_idx
    ON live_time_findings (kind, user_id, room_id, coalesce(day, '1970-01-01'::date)) WHERE resolved_at IS NULL;

-- ─── Process lifetimes: was the platform up during a gap? ────────────────────
CREATE TABLE IF NOT EXISTS live_time_instance_runs (
    instance_id TEXT        NOT NULL,
    started_at  TIMESTAMPTZ NOT NULL,
    seen_at     TIMESTAMPTZ NOT NULL,                  -- bumped every checkpoint tick; stale = process gone
    stopped_at  TIMESTAMPTZ,
    PRIMARY KEY (instance_id, started_at)
);
CREATE INDEX IF NOT EXISTS live_time_instance_runs_time_idx ON live_time_instance_runs (started_at DESC);

-- ─── live_rooms: durable start idempotency ───────────────────────────────────
ALTER TABLE live_rooms ADD COLUMN IF NOT EXISTS client_id TEXT;

-- One open room per host. Pre-existing duplicates (a crash between close
-- steps) are finalised oldest-first before the index can be built.
UPDATE live_rooms r
SET ended_at = now(), end_reason = 'host_restarted',
    duration_seconds = GREATEST(0, EXTRACT(EPOCH FROM (now() - r.started_at))::INTEGER)
WHERE r.ended_at IS NULL
  AND EXISTS (SELECT 1 FROM live_rooms n WHERE n.host_id = r.host_id AND n.ended_at IS NULL AND n.started_at > r.started_at);

CREATE UNIQUE INDEX IF NOT EXISTS live_rooms_one_open ON live_rooms (host_id) WHERE ended_at IS NULL;

-- ─── Settings ────────────────────────────────────────────────────────────────
INSERT INTO app_settings (key, value) VALUES
    ('live_time.day_tz',                 '"UTC"'),
    ('live_time.day_start',              '"00:00"'),
    ('live_time.week_start',             '"monday"'),
    ('live_time.allowance_beats',        '2'),
    ('live_time.checkpoint_min_sec',     '3'),
    ('live_time.checkpoint_rows_per_sec','10000')
ON CONFLICT (key) DO NOTHING;

-- ─── Permissions ─────────────────────────────────────────────────────────────
-- Insert by slug so a pre-existing row under another id cannot trip permissions_slug_key.
INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 165, 'live.view_time', 'View live time records', 'live', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'live.view_time');
INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 166, 'live.manage_time', 'Rebuild live time and resolve findings', 'live', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'live.manage_time');

INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT r.id, p.id, 4
FROM permissions p, (VALUES (9), (10)) AS r(id)
WHERE p.slug IN ('live.view_time', 'live.manage_time')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down

DELETE FROM user_permissions WHERE permission_id IN (165, 166);
DELETE FROM role_permissions WHERE permission_id IN (165, 166);
DELETE FROM permissions WHERE id IN (165, 166);

DELETE FROM app_settings WHERE key LIKE 'live_time.%';

DROP INDEX IF EXISTS live_rooms_one_open;
ALTER TABLE live_rooms DROP COLUMN IF EXISTS client_id;

DROP TABLE IF EXISTS live_time_instance_runs;
DROP TABLE IF EXISTS live_time_findings;
DROP TABLE IF EXISTS live_time_audit;
DROP TABLE IF EXISTS live_time_events;
DROP TABLE IF EXISTS live_time_agg_meta;
DROP TABLE IF EXISTS live_time_totals;
DROP TABLE IF EXISTS live_time_monthly;
DROP TABLE IF EXISTS live_time_daily;
DROP TABLE IF EXISTS live_time_segments;
DROP TABLE IF EXISTS live_time_open;

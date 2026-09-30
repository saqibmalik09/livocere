-- +goose Up
-- Push rebuild: device registry metadata, per-user category preferences, and a
-- durable delivery queue (one event row, one delivery row per recipient) so
-- fan-out never duplicates the payload and retries are idempotent.

ALTER TABLE device_push_tokens
    ADD COLUMN IF NOT EXISTS app_version     TEXT        NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN IF NOT EXISTS last_success_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS last_failure_at TIMESTAMPTZ;

-- Bit set = category muted. Absent row = everything on (the default).
CREATE TABLE IF NOT EXISTS notification_prefs (
    user_id    BIGINT      PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    muted      BIGINT      NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS push_events (
    id         BIGINT      PRIMARY KEY,
    category   TEXT        NOT NULL,
    title      TEXT        NOT NULL,
    body       TEXT        NOT NULL,
    dest       TEXT        NOT NULL DEFAULT '',
    params     JSONB       NOT NULL DEFAULT '{}'::jsonb,
    tag        TEXT        NOT NULL DEFAULT '',
    image      TEXT        NOT NULL DEFAULT '',
    ttl_sec    INTEGER     NOT NULL DEFAULT 86400,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS push_events_created ON push_events (created_at);

-- state: 0 pending · 1 sent · 2 skipped · 3 failed
CREATE TABLE IF NOT EXISTS push_deliveries (
    event_id   BIGINT      NOT NULL REFERENCES push_events (id) ON DELETE CASCADE,
    user_id    BIGINT      NOT NULL,
    state      SMALLINT    NOT NULL DEFAULT 0,
    attempts   SMALLINT    NOT NULL DEFAULT 0,
    next_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    reason     TEXT        NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (event_id, user_id)
);
CREATE INDEX IF NOT EXISTS push_deliveries_due ON push_deliveries (next_at) WHERE state = 0;
CREATE INDEX IF NOT EXISTS push_deliveries_recent ON push_deliveries (updated_at, state);

-- Live fan-out walks a host's followers by follower_id keyset.
CREATE INDEX IF NOT EXISTS follows_followee_follower ON follows (followee_id, follower_id);

-- +goose Down
DROP INDEX IF EXISTS follows_followee_follower;
DROP TABLE IF EXISTS push_deliveries;
DROP TABLE IF EXISTS push_events;
DROP TABLE IF EXISTS notification_prefs;
ALTER TABLE device_push_tokens
    DROP COLUMN IF EXISTS app_version,
    DROP COLUMN IF EXISTS created_at,
    DROP COLUMN IF EXISTS last_success_at,
    DROP COLUMN IF EXISTS last_failure_at;

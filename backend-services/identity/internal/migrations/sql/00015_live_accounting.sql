-- +goose Up
-- Live accounting that survives process restarts and host crashes.
--   duration_seconds  ended_at - started_at, written once at end (so a report
--                     never re-derives it from two timestamps)
--   total_joins       every join, including the same viewer rejoining
--   unique_viewers    distinct accounts that joined (bounded set in memory)
--   heartbeat_at      last host keepalive; the sweeper ends rooms whose host
--                     vanished (battery died, app killed) with end_reason host_lost
--   cover_url / tint  listing card artwork chosen at go-live
ALTER TABLE live_rooms
    ADD COLUMN IF NOT EXISTS duration_seconds INTEGER     NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS total_joins      INTEGER     NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS unique_viewers   INTEGER     NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS heartbeat_at     TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS cover_url        TEXT        NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS tint             TEXT        NOT NULL DEFAULT '';

-- "Is this host live?" and boot-time reload of open rooms: a handful of rows.
CREATE INDEX IF NOT EXISTS live_rooms_host_open_idx
    ON live_rooms (host_id) WHERE ended_at IS NULL;

-- Back-fill duration for rows that already ended.
UPDATE live_rooms
SET duration_seconds = GREATEST(0, EXTRACT(EPOCH FROM (ended_at - started_at))::INTEGER)
WHERE ended_at IS NOT NULL AND duration_seconds = 0;

-- +goose Down
DROP INDEX IF EXISTS live_rooms_host_open_idx;
ALTER TABLE live_rooms
    DROP COLUMN IF EXISTS duration_seconds,
    DROP COLUMN IF EXISTS total_joins,
    DROP COLUMN IF EXISTS unique_viewers,
    DROP COLUMN IF EXISTS heartbeat_at,
    DROP COLUMN IF EXISTS cover_url,
    DROP COLUMN IF EXISTS tint;

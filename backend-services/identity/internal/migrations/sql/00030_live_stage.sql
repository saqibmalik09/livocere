-- +goose Up
-- The stage of a live room: co-hosts in a video room, seats in an audio
-- room. Membership itself is in-memory (it dies with the room); what is
-- kept is the room's stage policy (so a restart restores it) and one row
-- per sitting so a person's time on stage is on record, per seat, per room.

ALTER TABLE live_rooms
    ADD COLUMN IF NOT EXISTS seats SMALLINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS stage_requests BOOLEAN NOT NULL DEFAULT TRUE;

CREATE TABLE IF NOT EXISTS live_seat_sessions (
    id       BIGINT PRIMARY KEY,
    room_id  BIGINT      NOT NULL,
    user_id  BIGINT      NOT NULL,
    seat     SMALLINT    NOT NULL,
    sat_at   TIMESTAMPTZ NOT NULL,
    left_at  TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS live_seat_sessions_room_open
    ON live_seat_sessions (room_id) WHERE left_at IS NULL;
CREATE INDEX IF NOT EXISTS live_seat_sessions_user_time
    ON live_seat_sessions (user_id, sat_at DESC);

-- +goose Down
DROP TABLE IF EXISTS live_seat_sessions;
ALTER TABLE live_rooms
    DROP COLUMN IF EXISTS stage_requests,
    DROP COLUMN IF EXISTS seats;

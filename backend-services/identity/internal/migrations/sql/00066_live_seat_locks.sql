-- +goose Up
-- Audio rooms: the host (or a moderator) can lock seats so nobody can sit
-- on them — one seat held for a friend, or the whole row while the host
-- talks. A bitmask (seat n = bit n, seats go to 45) keeps it one BIGINT:
-- restored with the room after a restart, no extra table, no extra reads.
ALTER TABLE live_rooms ADD COLUMN IF NOT EXISTS locked_seats BIGINT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE live_rooms DROP COLUMN IF EXISTS locked_seats;

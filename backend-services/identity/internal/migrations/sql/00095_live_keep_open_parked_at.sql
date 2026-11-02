-- +goose Up
-- When the host left a room open, remember when, so a per-role leave-seat
-- timer survives a restart. NULL = not parked (or parked before this column).
ALTER TABLE live_rooms ADD COLUMN IF NOT EXISTS host_parked_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE live_rooms DROP COLUMN IF EXISTS host_parked_at;

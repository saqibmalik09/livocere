-- +goose Up
-- Hosts whose role is on the dashboard keep-open list can leave without
-- ending the room. The flags survive a restart so a parked room is not
-- closed as host_lost and the host seat stays reserved.
ALTER TABLE live_rooms ADD COLUMN IF NOT EXISTS keep_open BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE live_rooms ADD COLUMN IF NOT EXISTS host_parked BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE live_rooms DROP COLUMN IF EXISTS host_parked;
ALTER TABLE live_rooms DROP COLUMN IF EXISTS keep_open;

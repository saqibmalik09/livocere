-- +goose Up
-- Entrance effects grow a stage presence: how long the effect holds the room
-- (duration_ms; 0 = the app's default, five seconds) and an optional sound
-- (mp3/wav/aac/ogg) played to everyone while it does — the same columns the
-- gift catalog already has, so the play pipeline is one code path.
ALTER TABLE store_items ADD COLUMN duration_ms INT NOT NULL DEFAULT 0;
ALTER TABLE store_items ADD COLUMN sound_key  TEXT NOT NULL DEFAULT '';
ALTER TABLE store_items ADD COLUMN sound_mime TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE store_items DROP COLUMN IF EXISTS sound_mime;
ALTER TABLE store_items DROP COLUMN IF EXISTS sound_key;
ALTER TABLE store_items DROP COLUMN IF EXISTS duration_ms;

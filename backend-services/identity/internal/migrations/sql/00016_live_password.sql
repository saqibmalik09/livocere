-- +goose Up
-- Private lives: the host sets a password at go-live; viewers must present it
-- to join. Stored as a bcrypt hash so a database read never yields the word.
-- Empty means public.
ALTER TABLE live_rooms
    ADD COLUMN IF NOT EXISTS password_hash TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE live_rooms
    DROP COLUMN IF EXISTS password_hash;

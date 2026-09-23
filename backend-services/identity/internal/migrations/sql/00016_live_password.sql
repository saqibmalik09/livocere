-- +goose Up
-- Who may watch: public (everyone), friends (people the host follows), or
-- private (anyone with the password). The password is stored as a bcrypt
-- hash so a database read never yields the word; empty for public/friends.
ALTER TABLE live_rooms
    ADD COLUMN IF NOT EXISTS audience TEXT NOT NULL DEFAULT 'public',
    ADD COLUMN IF NOT EXISTS password_hash TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE live_rooms
    DROP COLUMN IF EXISTS password_hash,
    DROP COLUMN IF EXISTS audience;

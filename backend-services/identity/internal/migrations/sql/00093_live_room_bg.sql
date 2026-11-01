-- +goose Up
-- Audio room photo backdrop the host picks from their device mid-broadcast.
-- Independent of cover_url (the Live tab card). Empty = the tinted wash.
ALTER TABLE live_rooms ADD COLUMN IF NOT EXISTS bg_url TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE live_rooms DROP COLUMN IF EXISTS bg_url;

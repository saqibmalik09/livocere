-- +goose Up
-- Ghost mode: a console-granted flag (Accounts page). A ghost watches any
-- live without being counted, listed in the roster or announced in chat, and
-- walks through friends-only and password doors. Everything they DO is
-- normal: a comment or a gift shows like anyone else's. Default FALSE, so
-- every existing account is untouched.
ALTER TABLE users ADD COLUMN ghost BOOLEAN NOT NULL DEFAULT FALSE;

-- The live service loads the (tiny) ghost set at boot and keeps it in
-- memory; the partial index serves that read without touching the table.
CREATE INDEX users_ghost_idx ON users (id) WHERE ghost;

-- +goose Down
DROP INDEX IF EXISTS users_ghost_idx;
ALTER TABLE users DROP COLUMN IF EXISTS ghost;

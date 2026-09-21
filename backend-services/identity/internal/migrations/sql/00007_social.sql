-- +goose Up
-- ─── Follow graph + people search ────────────────────────────────────────────
-- Counters live on the user row and move in the same transaction as the follow
-- row, so a profile read is still ONE row with no COUNT(*). The follow rows are
-- the truth for "do I follow them" and for the lists; the counters are the
-- truth for display. They cannot drift: both change together.

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS follower_count  INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS following_count INTEGER NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS follows (
    follower_id BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    followee_id BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (follower_id, followee_id),
    CHECK (follower_id <> followee_id)
);

-- "who follows X" newest first, and "who does X follow" newest first: both are
-- keyset reads on these.
CREATE INDEX IF NOT EXISTS follows_followee_idx ON follows (followee_id, created_at DESC, follower_id DESC);
CREATE INDEX IF NOT EXISTS follows_follower_idx ON follows (follower_id, created_at DESC, followee_id DESC);

-- People search. Username prefix rides the existing citext btree as a range
-- scan; email is the unique index; full name is a GIN prefix match on a
-- tsvector. No LIKE, no sequential scan.
CREATE INDEX IF NOT EXISTS profiles_name_fts_idx
    ON profiles USING GIN (to_tsvector('simple', coalesce(full_name, '')));

-- +goose Down
DROP INDEX IF EXISTS profiles_name_fts_idx;
DROP TABLE IF EXISTS follows;
ALTER TABLE users
    DROP COLUMN IF EXISTS follower_count,
    DROP COLUMN IF EXISTS following_count;

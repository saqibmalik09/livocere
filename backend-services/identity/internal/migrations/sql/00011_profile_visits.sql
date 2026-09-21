-- +goose Up
-- ─── profile visits ──────────────────────────────────────────────────────────
-- Who opened whose profile. One row per (owner, viewer) pair for life, with the
-- last visit on it: that is what "Recent visits" lists — people, newest first,
-- not one row per tap. A viewer who comes back every day stays one row and
-- moves to the top.
--
-- visits is the raw tap count for that pair, kept because it is free here and
-- is what a "viewed your profile 12 times" line would need later.
CREATE TABLE IF NOT EXISTS profile_visits (
    owner_id  BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    viewer_id BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    visits    INTEGER     NOT NULL DEFAULT 1,
    first_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (owner_id, viewer_id)
);

-- The list read: this owner's visitors, newest first, keyset paged. Covering
-- the sort keys means a month of visitors is an index range, never a sort.
CREATE INDEX IF NOT EXISTS profile_visits_recent_idx
    ON profile_visits (owner_id, last_at DESC, viewer_id DESC);

-- The counter the profile header shows. It is on the user row (not a count(*)
-- over the table) because the header is read on every profile open and the
-- number must cost nothing.
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS profile_views BIGINT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE users DROP COLUMN IF EXISTS profile_views;
DROP TABLE IF EXISTS profile_visits;

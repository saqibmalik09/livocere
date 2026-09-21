-- +goose Up
-- ─── post edit / delete + "top comments" ─────────────────────────────────────
-- Two things the author's own grid needs once posts can be edited and removed,
-- and one index the comment sheet's Top order needs.

-- A soft delete flips state to removed (5). Every feed and profile read already
-- filters on state, so the partial index below keeps the author's grid a range
-- scan over only the rows it can actually show, instead of walking the
-- tombstones of everything they ever deleted.
CREATE INDEX IF NOT EXISTS posts_author_live_idx
    ON posts (author_id, id DESC)
    WHERE state <> 5;

-- Top comments orders by likes then id. Without this the thread is sorted in
-- memory on every open; with it, both Top and Newest are index range scans and
-- the two-part keyset cursor (like_count, id) reads straight down it.
CREATE INDEX IF NOT EXISTS post_comments_top_idx
    ON post_comments (post_id, like_count DESC, id DESC)
    WHERE state = 1;

-- +goose Down
DROP INDEX IF EXISTS post_comments_top_idx;
DROP INDEX IF EXISTS posts_author_live_idx;

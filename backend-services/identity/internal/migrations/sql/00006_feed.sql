-- +goose Up
-- ─── Feed + engagement ───────────────────────────────────────────────────────
-- Counters live on the post row and are updated in the same transaction as the
-- like/save/comment row, so a feed page is ONE indexed read with no COUNT(*).
-- The per-user rows are the truth for "did I like this" and for undo; the
-- counters are the truth for display. They cannot drift: both change together.

ALTER TABLE posts
    ADD COLUMN IF NOT EXISTS like_count    INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS comment_count INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS save_count    INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS share_count   INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS view_count    BIGINT  NOT NULL DEFAULT 0;

-- The For You head: live public posts, newest first, keyset on id. A partial
-- index keeps it tiny relative to the table (processing/failed/private rows
-- never enter it) so the first page is a handful of leaf blocks. Ranking later
-- reads candidates from here and re-orders; the storage contract does not move.
CREATE INDEX IF NOT EXISTS posts_feed_idx ON posts (id DESC) WHERE state = 2 AND visibility = 1;

-- ─── post_likes ──────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS post_likes (
    post_id    BIGINT      NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (post_id, user_id)
);
-- "Posts I liked" tab and viewer flags for a page of posts.
CREATE INDEX IF NOT EXISTS post_likes_user_idx ON post_likes (user_id, post_id DESC);

-- ─── post_saves ──────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS post_saves (
    post_id    BIGINT      NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (post_id, user_id)
);
CREATE INDEX IF NOT EXISTS post_saves_user_idx ON post_saves (user_id, post_id DESC);

-- ─── post_comments ───────────────────────────────────────────────────────────
-- Flat for now; parent_id reserves threading without a later migration.
CREATE TABLE IF NOT EXISTS post_comments (
    id         BIGINT PRIMARY KEY,
    post_id    BIGINT      NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    parent_id  BIGINT      REFERENCES post_comments (id) ON DELETE CASCADE,
    body       TEXT        NOT NULL CHECK (char_length(body) BETWEEN 1 AND 1000),
    like_count INTEGER     NOT NULL DEFAULT 0,
    state      SMALLINT    NOT NULL DEFAULT 1,   -- 1 visible · 2 hidden · 3 removed
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- Comment sheet: newest first per post, keyset on id.
CREATE INDEX IF NOT EXISTS post_comments_post_idx ON post_comments (post_id, id DESC) WHERE state = 1;

-- +goose Down
DROP TABLE IF EXISTS post_comments;
DROP TABLE IF EXISTS post_saves;
DROP TABLE IF EXISTS post_likes;
DROP INDEX IF EXISTS posts_feed_idx;
ALTER TABLE posts
    DROP COLUMN IF EXISTS view_count,
    DROP COLUMN IF EXISTS share_count,
    DROP COLUMN IF EXISTS save_count,
    DROP COLUMN IF EXISTS comment_count,
    DROP COLUMN IF EXISTS like_count;

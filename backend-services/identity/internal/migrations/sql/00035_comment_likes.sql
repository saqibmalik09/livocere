-- +goose Up
-- ─── image comments ───────────────────────────────────────────────────────────
-- A comment may carry a picture. The old CHECK required 1..1000 chars of text;
-- an image-only comment has an empty body, so the rule becomes "text OR image".
ALTER TABLE post_comments ADD COLUMN IF NOT EXISTS image_key TEXT NOT NULL DEFAULT '';
ALTER TABLE post_comments DROP CONSTRAINT IF EXISTS post_comments_body_check;
ALTER TABLE post_comments ADD CONSTRAINT post_comments_content_check
    CHECK (char_length(body) <= 1000 AND (char_length(body) >= 1 OR image_key <> ''));

-- ─── comment likes ────────────────────────────────────────────────────────────
-- One row per person per comment; post_comments.like_count is kept in the same
-- transaction, so the Top sort and the number on the row never disagree.
CREATE TABLE IF NOT EXISTS comment_likes (
    comment_id BIGINT      NOT NULL REFERENCES post_comments (id) ON DELETE CASCADE,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (comment_id, user_id)
);

-- +goose Down
DROP TABLE IF EXISTS comment_likes;
ALTER TABLE post_comments DROP CONSTRAINT IF EXISTS post_comments_content_check;
ALTER TABLE post_comments ADD CONSTRAINT post_comments_body_check
    CHECK (char_length(body) BETWEEN 1 AND 1000);
ALTER TABLE post_comments DROP COLUMN IF EXISTS image_key;

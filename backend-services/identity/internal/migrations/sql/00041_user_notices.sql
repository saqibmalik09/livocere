-- +goose Up
-- In-app system notices (moderation, product). Newest first by id; the inbox
-- notifications tab pages this with a keyset, never OFFSET.

CREATE TABLE IF NOT EXISTS user_notices (
    id         BIGINT      PRIMARY KEY,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind       TEXT        NOT NULL,
    title      TEXT        NOT NULL,
    body       TEXT        NOT NULL,
    ref_id     BIGINT      NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS user_notices_user_id ON user_notices (user_id, id DESC);

-- +goose Down
DROP TABLE IF EXISTS user_notices;

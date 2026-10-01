-- +goose Up
-- Per-user read boundary for the inbox Notifications tab. One row per user,
-- updated when the tab is opened; unread = notices with id above the mark.
CREATE TABLE IF NOT EXISTS user_notice_reads (
    user_id      BIGINT PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    last_seen_id BIGINT NOT NULL DEFAULT 0,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS user_notice_reads;

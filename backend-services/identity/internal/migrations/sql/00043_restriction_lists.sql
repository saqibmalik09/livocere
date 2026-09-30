-- +goose Up
-- Admin restriction lists: keyset pages over active bans and live host blocks.

CREATE INDEX IF NOT EXISTS bans_active_list
    ON bans (subject_type, created_at DESC, id DESC)
    WHERE lifted_at IS NULL;

CREATE INDEX IF NOT EXISTS live_bans_active_list
    ON live_bans (created_at DESC, host_id DESC, user_id DESC);

-- +goose Down
DROP INDEX IF EXISTS live_bans_active_list;
DROP INDEX IF EXISTS bans_active_list;

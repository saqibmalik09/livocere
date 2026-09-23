-- +goose Up
-- Push tokens for FCM (Android) and APNs-via-FCM (iOS). One row per device;
-- upsert on register so a reinstall replaces the token without growing rows.

CREATE TABLE device_push_tokens (
    device_id  BIGINT      PRIMARY KEY REFERENCES devices (id) ON DELETE CASCADE,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token      TEXT        NOT NULL,
    platform   SMALLINT    NOT NULL DEFAULT 0, -- 1 android · 2 ios
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX device_push_tokens_user ON device_push_tokens (user_id);
-- Lookup by token when FCM reports it dead, so we can delete without a scan.
CREATE UNIQUE INDEX device_push_tokens_token ON device_push_tokens (token);

-- +goose Down
DROP TABLE IF EXISTS device_push_tokens;

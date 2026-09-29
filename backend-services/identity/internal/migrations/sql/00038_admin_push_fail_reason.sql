-- +goose Up
ALTER TABLE admin_push_jobs
    ADD COLUMN IF NOT EXISTS fail_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE admin_push_recipients
    ADD COLUMN IF NOT EXISTS fail_reason TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE admin_push_recipients DROP COLUMN IF EXISTS fail_reason;
ALTER TABLE admin_push_jobs DROP COLUMN IF EXISTS fail_reason;

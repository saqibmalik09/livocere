-- +goose Up
-- Delivery channels for a console push job, as a bitmask:
--   bit 1 (1) = device push   · bit 2 (2) = inbox system notice
-- "Both" is 3. Existing and in-flight jobs default to push-only (1) so the
-- worker behaves exactly as before until an admin picks inbox.
ALTER TABLE admin_push_jobs
    ADD COLUMN IF NOT EXISTS channels SMALLINT NOT NULL DEFAULT 1;

-- +goose Down
ALTER TABLE admin_push_jobs DROP COLUMN IF EXISTS channels;

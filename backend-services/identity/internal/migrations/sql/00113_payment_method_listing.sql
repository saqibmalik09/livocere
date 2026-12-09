-- +goose Up
-- Payment methods: a listing image, and Visible separate from Open
-- (status). A closed method can still list in the app as disabled.
-- Methods that were already Off stay hidden (visible = false).

ALTER TABLE payment_methods
    ADD COLUMN IF NOT EXISTS visible     BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS listing_key TEXT    NOT NULL DEFAULT '';

UPDATE payment_methods SET visible = FALSE WHERE status = 0 AND visible = TRUE;

-- +goose Down
ALTER TABLE payment_methods
    DROP COLUMN IF EXISTS listing_key,
    DROP COLUMN IF EXISTS visible;

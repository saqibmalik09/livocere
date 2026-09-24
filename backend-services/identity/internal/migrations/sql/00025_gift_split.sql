-- +goose Up
-- Gift revenue split. The sender pays total_coins; the receiver is credited
-- receiver_diamonds (default 90 %) and the platform keeps platform_diamonds.
-- The platform share is appended to wallet_entries for the platform account
-- (kind 8) but never touches a wallets row: one hot row updated on every gift
-- in the world would serialise the whole product. Its balance is a SUM.
ALTER TABLE live_gifts
    ADD COLUMN IF NOT EXISTS receiver_diamonds BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS platform_diamonds BIGINT NOT NULL DEFAULT 0;

-- Dashboard-editable policy. receiver_bps is basis points (9000 = 90 %).
-- platform_user_id is the account that owns the cut; null = first superadmin.
INSERT INTO app_settings (key, value, updated_at) VALUES
    ('gifts.receiver_bps', '9000'::jsonb, now()),
    ('gifts.platform_user_id', 'null'::jsonb, now())
ON CONFLICT (key) DO NOTHING;

-- +goose Down
ALTER TABLE live_gifts
    DROP COLUMN IF EXISTS receiver_diamonds,
    DROP COLUMN IF EXISTS platform_diamonds;
DELETE FROM app_settings WHERE key IN ('gifts.receiver_bps', 'gifts.platform_user_id');

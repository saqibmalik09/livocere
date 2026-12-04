-- +goose Up
-- PK ranking payout policy: which wallet stage grants credit.
--
-- Per-stage reward_currency (00105) still exists. This setting is the
-- operator policy that can override every stage at grant time:
--   "stage"    — each stage pays in its own wallet (today's behaviour)
--   "coins" / "diamonds" / "beans" — every stage grant uses that wallet
--
-- JSON string (quoted), same as pk.rank.cycle_anchor. An unquoted value
-- would not decode and the service would fall back to "stage".
INSERT INTO app_settings (key, value) VALUES
    ('pk.rank.reward_currency', '"stage"')
ON CONFLICT (key) DO NOTHING;

-- +goose Down
DELETE FROM app_settings WHERE key = 'pk.rank.reward_currency';

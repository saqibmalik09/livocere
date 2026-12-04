-- +goose Up
-- PK ranking is a daily ladder: hosts climb stages during the live-time
-- accounting day, are paid ONCE for the highest stage they reached when
-- that day ends, then start again at Stage 1 tomorrow.
--
-- 00105 seeded cycle_days = 30 (a month-ish window). Flip existing and
-- fresh installs onto 1. Operators can still lengthen it from Settings.
UPDATE app_settings SET value = '1' WHERE key = 'pk.rank.cycle_days';

-- +goose Down
UPDATE app_settings SET value = '30' WHERE key = 'pk.rank.cycle_days';

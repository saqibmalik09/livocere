-- +goose Up
-- Per-live-type daily caps on top of the existing total max_per_day.
-- 0 = no separate cap for that mode. Audio/video rewards still also count
-- against max_per_day when that total is set.
ALTER TABLE reward_policy_versions
  ADD COLUMN IF NOT EXISTS max_per_day_audio INTEGER NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS max_per_day_video INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE reward_policy_versions
  DROP COLUMN IF EXISTS max_per_day_audio,
  DROP COLUMN IF EXISTS max_per_day_video;

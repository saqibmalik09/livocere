-- +goose Up
-- Birthday for social onboarding / age gates. Nullable: existing accounts stay valid.
ALTER TABLE profiles ADD COLUMN IF NOT EXISTS birthday DATE;

-- +goose Down
ALTER TABLE profiles DROP COLUMN IF EXISTS birthday;

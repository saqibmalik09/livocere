-- +goose Up
-- Limit seller payroll (diamond withdraw via seller) to selected countries.
-- Empty array = no countries (Withdraw button not shown); admin must pick
-- one or more when enabling payroll.

ALTER TABLE seller_profiles
    ADD COLUMN IF NOT EXISTS payroll_country_ids SMALLINT[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE seller_profiles DROP COLUMN IF EXISTS payroll_country_ids;

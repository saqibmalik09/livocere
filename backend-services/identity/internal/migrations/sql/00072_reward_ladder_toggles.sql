-- +goose Up
-- Independent on/off switches for the two groups of the gift-level ladder,
-- flippable at any time — including on the ACTIVE version (the one narrow
-- exception to version immutability; every flip is audited):
--
--   tiers_weekly_on    FALSE = weekly levels pay nothing; hours outside the
--                      new-signup window are blocked with LADDER_OFF and pay
--                      again when switched back on (within the deadline).
--   tiers_new_host_on  FALSE = no new-signup rate; young hosts resolve on
--                      the weekly ladder from day one.
--
-- The new-signup window itself is exclusive: while the account is within
-- new_host_days, the host is paid the new-signup rate ONLY (weekly levels
-- never apply inside the window) and moves to the weekly ladder
-- automatically the day the window ends.
ALTER TABLE reward_policy_versions
  ADD COLUMN IF NOT EXISTS tiers_weekly_on BOOLEAN NOT NULL DEFAULT TRUE,
  ADD COLUMN IF NOT EXISTS tiers_new_host_on BOOLEAN NOT NULL DEFAULT TRUE;

-- +goose Down
ALTER TABLE reward_policy_versions
  DROP COLUMN IF EXISTS tiers_weekly_on,
  DROP COLUMN IF EXISTS tiers_new_host_on;

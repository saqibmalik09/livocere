-- +goose Up
-- Per-role application forms + "joined via" on memberships.
--
--   roles.form              ordered list of fields a candidate fills in when
--                           applying for the role (validated in Go; the app
--                           renders it, so a new role never needs app code)
--   role_requests.form_data the candidate's answers, keyed by field key
--   memberships.referral_code_id  the code the member joined with (the
--                           upline's code), so "my code" vs "joined via" are
--                           both one indexed read
ALTER TABLE roles         ADD COLUMN IF NOT EXISTS form      JSONB NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE role_requests ADD COLUMN IF NOT EXISTS form_data JSONB;
ALTER TABLE memberships   ADD COLUMN IF NOT EXISTS referral_code_id BIGINT;

UPDATE memberships m SET referral_code_id = q.referral_code_id
FROM role_requests q
WHERE q.id = m.request_id AND m.referral_code_id IS NULL AND q.referral_code_id IS NOT NULL;

-- +goose Down
ALTER TABLE memberships   DROP COLUMN IF EXISTS referral_code_id;
ALTER TABLE role_requests DROP COLUMN IF EXISTS form_data;
ALTER TABLE roles         DROP COLUMN IF EXISTS form;

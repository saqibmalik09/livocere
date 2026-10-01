-- +goose Up
-- Bootstrap: the seeded Administrator (superadmin) must be able to place
-- Agencies (and Admins) under itself. Without this, assign fails placement
-- because Agency's parent_role_id points at Admin (9), and a fresh deploy
-- only has a Superadmin (10) membership.
INSERT INTO role_referral_targets (role_id, target_role_id) VALUES
    (10, 4),  -- superadmin → agency
    (10, 9),  -- superadmin → admin
    (10, 5),  -- superadmin → agency_admin
    (10, 7),  -- superadmin → country_head
    (9, 5),   -- admin → agency_admin
    (9, 7),   -- admin → country_head
    (4, 5)    -- agency → agency_admin
ON CONFLICT DO NOTHING;

-- Ensure code sequences exist even if 00046 was only partially applied.
CREATE SEQUENCE IF NOT EXISTS role_request_code_seq START 1000;
CREATE SEQUENCE IF NOT EXISTS membership_code_seq START 1000;

-- +goose Down
DELETE FROM role_referral_targets WHERE (role_id, target_role_id) IN
    ((10, 4), (10, 9), (10, 5), (10, 7), (9, 5), (9, 7), (4, 5));

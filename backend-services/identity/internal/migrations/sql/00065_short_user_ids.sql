-- +goose Up
-- New registrations carry a short, human-friendly 7-digit id. The sequence
-- starts above anything already parked in that range, so existing accounts
-- (snowflake ids, seeded admins) keep their ids and can never collide.
CREATE SEQUENCE IF NOT EXISTS user_short_ids;
SELECT setval('user_short_ids',
    GREATEST(1000000, COALESCE((SELECT MAX(id) FROM users WHERE id BETWEEN 1000000 AND 9999999), 1000000)));

-- +goose Down
DROP SEQUENCE IF EXISTS user_short_ids;

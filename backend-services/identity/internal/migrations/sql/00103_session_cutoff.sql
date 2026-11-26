-- +goose Up
-- Password changes must sign out every *other* login instantly, not only when
-- the stolen refresh token next rotates. Access tokens are stateless and
-- verified at the edge for up to AUTH_ACCESS_TTL (72h default), so revoking
-- refresh families alone leaves other devices working until their access token
-- expires. These two columns are the edge-checked cutoff:
--   sessions_valid_after        — reject any access token issued before this.
--   sessions_valid_except_device — one device exempt from the cutoff (the one
--                                  that changed the password keeps its session);
--                                  0 = no exemption (reset / admin-set kill all).
-- The cutoff is read on the auth hot path through the cached grants engine, so
-- it adds no per-request database round trip.

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS sessions_valid_after        TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS sessions_valid_except_device BIGINT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE users
    DROP COLUMN IF EXISTS sessions_valid_after,
    DROP COLUMN IF EXISTS sessions_valid_except_device;

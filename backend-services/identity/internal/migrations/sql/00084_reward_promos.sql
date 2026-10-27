-- +goose Up
-- Promotional grants: bulk-assign a frame/badge/entrance to
-- selected roles (or all roles) for a timed window. Grants are
-- written to user_frames with expires_at = ends_at, so the
-- existing "active AND expires_at > now()" filter across every
-- surface retires them automatically without a background job.

CREATE TABLE IF NOT EXISTS reward_promos (
    id          BIGINT      PRIMARY KEY,
    name        TEXT        NOT NULL DEFAULT '',
    item_id     BIGINT      NOT NULL REFERENCES store_items(id),
    -- role_ids: empty = apply to ALL platform users; otherwise the
    -- IDs of the roles whose current global holders receive the grant.
    role_ids    BIGINT[]    NOT NULL DEFAULT '{}',
    starts_at   TIMESTAMPTZ NOT NULL,
    ends_at     TIMESTAMPTZ NOT NULL,
    -- status flow: scheduled → active (first batch ran) → ended | cancelled
    status      TEXT        NOT NULL DEFAULT 'scheduled',
    granted     INTEGER     NOT NULL DEFAULT 0,  -- running total of individual grants issued
    created_by  BIGINT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (ends_at > starts_at),
    CHECK (status IN ('scheduled', 'active', 'ended', 'cancelled'))
);

CREATE INDEX IF NOT EXISTS reward_promos_status ON reward_promos (status, starts_at)
    WHERE status IN ('scheduled', 'active');

-- +goose Down
DROP INDEX  IF EXISTS reward_promos_status;
DROP TABLE  IF EXISTS reward_promos;

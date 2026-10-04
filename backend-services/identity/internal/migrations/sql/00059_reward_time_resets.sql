-- +goose Up

-- Reward time resets: an operator clears what a host's live time counts
-- for REWARDS on one business day, from one instant. The live-time ledger
-- itself is never touched (it stays the truthful record of when the host
-- was on air); the reward engine simply does not count time inside the
-- cleared window. Pending (unpaid) threshold rows that were reached inside
-- the window are removed so the day's progress restarts; paid rewards stay
-- and are reversed separately if that is wanted.
CREATE TABLE IF NOT EXISTS reward_time_resets (
    id          BIGINT      PRIMARY KEY,
    user_id     BIGINT      NOT NULL,
    day         DATE        NOT NULL,              -- business day (Live Time calendar)
    from_at     TIMESTAMPTZ NOT NULL,              -- window start (the business day start)
    to_at       TIMESTAMPTZ NOT NULL,              -- window end: time in [from_at, to_at) does not count
    reason      TEXT        NOT NULL DEFAULT '',
    removed_pending INTEGER NOT NULL DEFAULT 0,    -- unpaid threshold rows removed by this reset
    created_by  BIGINT      NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_by  BIGINT,
    revoked_at  TIMESTAMPTZ,
    CHECK (to_at > from_at)
);
CREATE INDEX IF NOT EXISTS reward_time_resets_user ON reward_time_resets (user_id, day DESC) WHERE revoked_at IS NULL;
CREATE INDEX IF NOT EXISTS reward_time_resets_user_all ON reward_time_resets (user_id, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS reward_time_resets_user_all;
DROP INDEX IF EXISTS reward_time_resets_user;
DROP TABLE IF EXISTS reward_time_resets;

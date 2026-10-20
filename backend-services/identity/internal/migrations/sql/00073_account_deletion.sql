-- +goose Up

-- Self-service account deletion, soft only and never immediate.
--
-- A request parks the account here with a purge_at 24 hours out. The user row
-- itself stays state = 1 (active) for that whole window, because the recovery
-- path is "sign in again" — flipping state to 3 up front would make the user
-- fail the login ban check and lock them out of their own grace period.
--
-- Signing in during the window deletes the row (recovered). The sweeper, once
-- purge_at has passed, sets users.state = 3 and stamps purged_at. Nothing is
-- ever hard-deleted: the row stays as the audit trail of who asked and when.
CREATE TABLE IF NOT EXISTS deleted_accounts (
    user_id      BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    requested_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    purge_at     TIMESTAMPTZ NOT NULL,
    requested_ip TEXT NOT NULL DEFAULT '',
    purged_at    TIMESTAMPTZ
);

-- The sweeper's only query: rows that are due and not yet purged.
CREATE INDEX IF NOT EXISTS idx_deleted_accounts_due
    ON deleted_accounts (purge_at)
    WHERE purged_at IS NULL;

-- +goose Down

DROP TABLE IF EXISTS deleted_accounts;

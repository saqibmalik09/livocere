-- +goose Up
-- pk_wins was a silent winner-only log: a Random PK that ended early, drew,
-- lost, or missed the gift gate never appeared, so hosts could not see why
-- a match did not count. Widen it into a per-side match log.
--
-- result:        win | loss | draw | cancelled
-- counted:       true only when the win moved today's ladder
-- skip_reason:   too_short | cancelled | opponent_left | draw | loss | gift_min
-- end_reason:    empty (timer), stopped (End PK), host_left (live closed)
-- elapsed_sec:   wall time the fight actually ran
-- gate_need_*:   the stage gate that rejected a win (0 when unused)

ALTER TABLE pk_wins
    ADD COLUMN IF NOT EXISTS elapsed_sec         INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS result              TEXT    NOT NULL DEFAULT 'win',
    ADD COLUMN IF NOT EXISTS counted             BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS skip_reason         TEXT    NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS end_reason          TEXT    NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS gate_need_received  BIGINT  NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS gate_need_sent      BIGINT  NOT NULL DEFAULT 0;

UPDATE pk_wins SET elapsed_sec = duration_sec WHERE elapsed_sec = 0 AND duration_sec > 0;

-- +goose Down
ALTER TABLE pk_wins
    DROP COLUMN IF EXISTS elapsed_sec,
    DROP COLUMN IF EXISTS result,
    DROP COLUMN IF EXISTS counted,
    DROP COLUMN IF EXISTS skip_reason,
    DROP COLUMN IF EXISTS end_reason,
    DROP COLUMN IF EXISTS gate_need_received,
    DROP COLUMN IF EXISTS gate_need_sent;

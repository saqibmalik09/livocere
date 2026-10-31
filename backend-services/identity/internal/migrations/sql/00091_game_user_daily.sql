-- +goose Up
-- Top Gamers leaderboard: one row per user per UTC day of credited game
-- wins (wallet_entries kind=7). The live trophy board ranks this projection
-- — never the ledger — the same way gifts use gifting.user_daily. Rebuildable
-- from wallet_entries; ApplyEntryTx upserts a row on every new GameWin.

CREATE TABLE IF NOT EXISTS game_user_daily (
    user_id    BIGINT      NOT NULL,
    day        DATE        NOT NULL, -- UTC date of the credit
    coins      BIGINT      NOT NULL DEFAULT 0,
    wins       BIGINT      NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, day)
);
CREATE INDEX IF NOT EXISTS game_user_daily_by_day ON game_user_daily (day);

-- Historical wins already on the ledger. One-time; later days are maintained
-- in the same statement as the wallet credit so retries cannot double-count.
INSERT INTO game_user_daily (user_id, day, coins, wins)
SELECT user_id,
       (created_at AT TIME ZONE 'UTC')::date,
       sum(coins),
       count(*)
  FROM wallet_entries
 WHERE kind = 7 AND coins > 0
 GROUP BY 1, 2
ON CONFLICT (user_id, day) DO UPDATE SET
    coins      = EXCLUDED.coins,
    wins       = EXCLUDED.wins,
    updated_at = now();

-- +goose Down
DROP TABLE IF EXISTS game_user_daily;

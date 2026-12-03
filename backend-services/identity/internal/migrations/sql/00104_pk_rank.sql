-- +goose Up
-- PK winning ranking: an admin-configured ladder on Random-PK wins a host
-- has stacked up, paired with a snap-style daily streak and a monthly
-- leaderboard the profile shows. Only Random PK (server-paired, exactly
-- 5 min) counts. Friend PK (host â†’ host invite, 1 â€“ 60 min, pk.go's
-- existing /pk/invite path) is untouched.
--
-- Shape mirrors game_rank (00098): config â†’ projection â†’ immutable grants,
-- always ending in one wallet_entries row with an idempotency ref. Reward
-- credits go through the existing WalletReward kind (10), so admin
-- accounting, user statements and reversal tooling already surface them.
--
-- Three tables + one event log:
--   pk_rank_levels   â€” the ladder (lowest wins_at_least first)
--   pk_wins          â€” one row per eligible PK win (uniqueness is idempotency)
--   pk_streaks       â€” per-user projection (streak, monthly, lifetime)
--   pk_rank_rewards  â€” immutable grant records, idem_key the wallet ref
--
-- NOTE on scale: the fighting path only INSERTs one pk_wins row and does one
-- upsert into pk_streaks per finished PK; no per-event lookup. The ladder
-- is 50 rows max, cached in-process for a minute (same policy as gamerank).

-- â”€â”€â”€ level config â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€
-- One row = "reach wins_at_least qualifying Random-PK wins â†’ this reward".
-- min_received_coins / min_sent_coins gate per-level in gross coins on the
-- host's side of the PK (coins received by the host is what the PK score
-- bar shows; coins sent is total coin spend from the host's own audience).
-- Default seed uses the spec: 4500 received, 0 sent, so the stage you are
-- in simply raises the win count; admins can raise either gate per level.
CREATE TABLE IF NOT EXISTS pk_rank_levels (
    id                 BIGINT      PRIMARY KEY,
    level_no           INTEGER     NOT NULL,       -- 1 = first rung
    title              TEXT        NOT NULL,
    wins_at_least      INTEGER     NOT NULL,       -- cumulative wins to reach this rung
    reward_coins       BIGINT      NOT NULL,       -- what reaching this rung pays
    min_received_coins BIGINT      NOT NULL DEFAULT 4500,
    min_sent_coins     BIGINT      NOT NULL DEFAULT 0,
    claim_required     BOOLEAN     NOT NULL DEFAULT FALSE,  -- false = direct credit
    claim_expiry_days  INTEGER     NOT NULL DEFAULT 0,
    enabled            BOOLEAN     NOT NULL DEFAULT TRUE,
    archived_at        TIMESTAMPTZ,                             -- soft delete; grants stay
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (level_no >= 1),
    CHECK (wins_at_least >= 1),
    CHECK (reward_coins > 0),
    CHECK (min_received_coins >= 0),
    CHECK (min_sent_coins >= 0),
    CHECK (claim_expiry_days >= 0)
);
-- The ladder read, lowest rung first; live rows only.
CREATE INDEX IF NOT EXISTS pk_rank_levels_ladder
    ON pk_rank_levels (wins_at_least, id) WHERE archived_at IS NULL;
-- Two live rungs cannot share a level_no or threshold: the player's stage
-- is unambiguous and the admin table never shows duplicates.
CREATE UNIQUE INDEX IF NOT EXISTS pk_rank_levels_level_no
    ON pk_rank_levels (level_no) WHERE archived_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS pk_rank_levels_threshold
    ON pk_rank_levels (wins_at_least) WHERE archived_at IS NULL;
-- â”€â”€â”€ per-win record (append-only) â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€
-- Immutable log of every counted win. The UNIQUE on (pk_id, round, user_id)
-- is the idempotency guard: a retried finishPk from a restarted node,
-- a reconnect re-publish, or the admin "replay" tool all insert nothing
-- the second time, so the streak and reward engine see the win exactly once.
--
-- opponent_id / room_id are kept so the dashboard can show "who, where" and
-- so moderators can audit a disputed match without a separate history table.
CREATE TABLE IF NOT EXISTS pk_wins (
    id                 BIGINT      PRIMARY KEY,
    user_id            BIGINT      NOT NULL,
    opponent_id        BIGINT      NOT NULL,
    pk_id              BIGINT      NOT NULL,
    round              INTEGER     NOT NULL,
    room_id            BIGINT      NOT NULL,
    duration_sec       INTEGER     NOT NULL,
    received_coins     BIGINT      NOT NULL,       -- coin value gifted to this host's side during the fight
    sent_coins         BIGINT      NOT NULL,       -- coin value gifted from this host's audience during the fight
    received_diamonds  BIGINT      NOT NULL,       -- what the host actually kept (post-split)
    won_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (duration_sec >= 0),
    CHECK (received_coins >= 0),
    CHECK (sent_coins >= 0),
    CHECK (received_diamonds >= 0)
);
-- Exactly-once per host per PK round: duplicate finishPk inserts nothing.
CREATE UNIQUE INDEX IF NOT EXISTS pk_wins_match
    ON pk_wins (pk_id, round, user_id);
-- History read: newest wins for a user, bounded by id.
CREATE INDEX IF NOT EXISTS pk_wins_by_user ON pk_wins (user_id, id DESC);
-- Monthly aggregation for the public profile badge: date_trunc'month' is
-- an index-only range scan on (user_id, won_at).
CREATE INDEX IF NOT EXISTS pk_wins_user_month ON pk_wins (user_id, won_at);

-- â”€â”€â”€ per-user projection (streak + lifetime) â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€
-- Maintained in the same transaction as the pk_wins INSERT; rebuildable from
-- pk_wins. monthly_month is a DATE pinned to the first of the month that
-- monthly_wins counts; a win in a later month resets monthly_wins to 1 and
-- rolls monthly_month forward.
CREATE TABLE IF NOT EXISTS pk_streaks (
    user_id            BIGINT      PRIMARY KEY,
    streak_days        INTEGER     NOT NULL DEFAULT 0,      -- current consecutive days with â‰¥1 eligible win
    best_streak_days   INTEGER     NOT NULL DEFAULT 0,      -- all-time high, shown on the profile
    last_win_day       DATE,                                -- UTC day of the latest counted win
    monthly_month      DATE,                                -- first of the month that monthly_wins counts
    monthly_wins       INTEGER     NOT NULL DEFAULT 0,
    lifetime_wins      INTEGER     NOT NULL DEFAULT 0,
    level_id           BIGINT      NOT NULL DEFAULT 0,      -- rung the grader last settled on
    level_no           INTEGER     NOT NULL DEFAULT 0,
    level_reached_at   TIMESTAMPTZ,
    rewards_total      BIGINT      NOT NULL DEFAULT 0,      -- lifetime granted coin value
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- Leaderboard order for the console and for monthly "top hosts": by lifetime
-- wins DESC, then user_id for a stable keyset page.
CREATE INDEX IF NOT EXISTS pk_streaks_board
    ON pk_streaks (lifetime_wins DESC, user_id);
-- Daily sweep finds hosts whose streak must break: last_win_day < today-1
-- AND streak_days > 0. This partial index keeps the scan small.
CREATE INDEX IF NOT EXISTS pk_streaks_last_win_day
    ON pk_streaks (last_win_day) WHERE streak_days > 0;

-- â”€â”€â”€ reward grants (immutable) â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€
-- One row per rung a user earned. idem_key is the exactly-once key AND the
-- wallet ref of the direct credit; a retry from the grader (on-demand or
-- from the sweeper) collides here and inserts / pays nothing.
CREATE TABLE IF NOT EXISTS pk_rank_rewards (
    id             BIGINT      PRIMARY KEY,
    user_id        BIGINT      NOT NULL,
    level_id       BIGINT      NOT NULL,
    level_no       INTEGER     NOT NULL,
    title          TEXT        NOT NULL,       -- level title at grant time
    source         TEXT        NOT NULL DEFAULT 'level',  -- level | admin
    wins_at_grant  INTEGER     NOT NULL,                  -- lifetime wins when granted
    amount         BIGINT      NOT NULL,
    currency       TEXT        NOT NULL DEFAULT 'coins',  -- coins | diamonds | beans
    status         TEXT        NOT NULL DEFAULT 'paid',   -- claimable | claimed | paid | expired | void
    idem_key       TEXT        NOT NULL,
    granted_by     BIGINT      NOT NULL DEFAULT 0,        -- admin grants: the admin
    note           TEXT        NOT NULL DEFAULT '',
    granted_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at     TIMESTAMPTZ,
    claimed_at     TIMESTAMPTZ,
    claim_ref      TEXT,
    CHECK (amount > 0),
    CHECK (source IN ('level', 'admin')),
    CHECK (currency IN ('coins', 'diamonds', 'beans')),
    CHECK (status IN ('claimable', 'claimed', 'paid', 'expired', 'void'))
);
-- Exactly-once over both grader and console: 'pkrank:{user}:{level}' from
-- the grader, 'pkrankadm:{admin}:{client_id}' from the console.
CREATE UNIQUE INDEX IF NOT EXISTS pk_rank_rewards_idem
    ON pk_rank_rewards (idem_key);
CREATE INDEX IF NOT EXISTS pk_rank_rewards_by_user
    ON pk_rank_rewards (user_id, id DESC);
CREATE INDEX IF NOT EXISTS pk_rank_rewards_by_level
    ON pk_rank_rewards (level_id, id DESC);
CREATE INDEX IF NOT EXISTS pk_rank_rewards_open
    ON pk_rank_rewards (level_id, id) WHERE status = 'claimable';
CREATE INDEX IF NOT EXISTS pk_rank_rewards_due_expiry
    ON pk_rank_rewards (expires_at) WHERE status = 'claimable' AND expires_at IS NOT NULL;

-- â”€â”€â”€ default seed (the ZEVO LIVE spec) â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€
-- Stage 1: first 3 wins           = 2500 coins
-- Stage 2: next  3 wins (total 6) = 2500 coins
-- Stage 3: next  4 wins (total 10)= 4000 coins
-- Stage 4: next  4 wins (total 14)= 6000 coins
-- Total 14 wins â†’ 15 000 coins. Admins may edit, archive, add more rungs.
-- IDs are inside the dedicated Snowflake-free reserved block 1 100â€¦1 199 so a
-- fresh install keeps them stable and ON CONFLICT skips a replayed migration.
INSERT INTO pk_rank_levels
    (id, level_no, title, wins_at_least, reward_coins, min_received_coins, min_sent_coins, claim_required, enabled)
VALUES
    (1101, 1, 'Stage 1 â€” Starter',   3,  2500, 4500, 0, FALSE, TRUE),
    (1102, 2, 'Stage 2 â€” Challenger', 6,  2500, 4500, 0, FALSE, TRUE),
    (1103, 3, 'Stage 3 â€” Contender', 10,  4000, 4500, 0, FALSE, TRUE),
    (1104, 4, 'Stage 4 â€” Champion',  14,  6000, 4500, 0, FALSE, TRUE)
ON CONFLICT (id) DO NOTHING;

-- â”€â”€â”€ settings seed (dashboard-editable defaults) â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€
INSERT INTO app_settings (key, value) VALUES
    ('pk.rank.enabled',              'true'),
    ('pk.random.duration_sec',       '300'),
    ('pk.random.pair_timeout_sec',   '60'),
    ('pk.random.pool_size',          '20'),
    ('pk.random.candidate_ttl_sec',  '3')
ON CONFLICT (key) DO NOTHING;

-- â”€â”€â”€ permissions â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€
-- Same grant shape as gamerank (195 / 196). Administrator (10) and the
-- platform finance role (9) get the console; other roles are assigned
-- from the Roles screen.
INSERT INTO permissions (id, slug, name, category, is_system)
SELECT v.id, v.slug, v.name, 'finance', TRUE
FROM (VALUES
    (197, 'pkrank.manage', 'Configure PK ranking stages and grant PK rewards'),
    (198, 'pkrank.view',   'View PK ranking progress and rewards')
) AS v(id, slug, name)
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = v.slug);
INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT r.id, p.id, 4
FROM permissions p, (VALUES (9), (10)) AS r(id)
WHERE p.slug IN ('pkrank.manage', 'pkrank.view')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down
DELETE FROM app_settings WHERE key IN (
    'pk.rank.enabled', 'pk.random.duration_sec', 'pk.random.pair_timeout_sec',
    'pk.random.pool_size', 'pk.random.candidate_ttl_sec');
DELETE FROM user_permissions WHERE permission_id IN (197, 198);
DELETE FROM role_permissions WHERE permission_id IN (197, 198);
DELETE FROM permissions WHERE id IN (197, 198);
DROP TABLE IF EXISTS pk_rank_rewards;
DROP TABLE IF EXISTS pk_streaks;
DROP TABLE IF EXISTS pk_wins;
DROP TABLE IF EXISTS pk_rank_levels;

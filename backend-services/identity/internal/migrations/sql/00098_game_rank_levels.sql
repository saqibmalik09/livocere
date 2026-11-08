-- +goose Up
-- Game winning ranking: admin-configured levels on how much a player has
-- WON in games (wallet_entries kind = 7, the same credits game_user_daily
-- already projects). Reaching a level grants one reward, delivered through
-- the same claim / auto-claim / direct machinery role commission uses
-- (commission_programs.claim_required + auto_claim_day + claim_expiry_days)
-- and the same double-entry ledger with an idempotency ref.
--
-- Three tables, same split as commission: config (game_rank_levels),
-- a rebuildable per-user projection (game_rank_progress) and immutable
-- grant records (game_rank_rewards). Money only ever moves in
-- wallet_entries; these rows are the record around it.

-- ─── level config ────────────────────────────────────────────────────────────
-- One row = "win min_winnings coins in games → this reward". The reward is
-- EITHER a percentage of the level's own threshold OR a fixed amount, never
-- both: reward_kind is the discriminator (same shape as
-- creator_reward_rules.reward_kind) and the CHECK below makes the unused
-- column zero, so a row can never carry two prices.
CREATE TABLE IF NOT EXISTS game_rank_levels (
    id                 BIGINT      PRIMARY KEY,
    title              TEXT        NOT NULL,
    min_winnings       BIGINT      NOT NULL,                  -- cumulative game-win coins
    reward_kind        TEXT        NOT NULL DEFAULT 'fixed',   -- fixed | percent_of_winnings
    reward_percent_bps INTEGER     NOT NULL DEFAULT 0,         -- used only by percent_of_winnings
    reward_fixed       BIGINT      NOT NULL DEFAULT 0,         -- used only by fixed
    currency           TEXT        NOT NULL DEFAULT 'coins',   -- coins | diamonds | beans
    -- Payout mode, identical in meaning to commission_programs: claim in the
    -- app, optionally auto-claimed on a business-calendar day of the month,
    -- optionally expiring; claim_required FALSE credits at grant time.
    claim_required     BOOLEAN     NOT NULL DEFAULT TRUE,
    auto_claim_day     SMALLINT    NOT NULL DEFAULT 0,         -- 0 = off
    claim_expiry_days  INTEGER     NOT NULL DEFAULT 0,         -- 0 = never expires
    enabled            BOOLEAN     NOT NULL DEFAULT FALSE,
    archived_at        TIMESTAMPTZ,                            -- soft delete; grants stay
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (min_winnings >= 0),
    CHECK (reward_kind IN ('fixed', 'percent_of_winnings')),
    CHECK (currency IN ('coins', 'diamonds', 'beans')),
    CHECK (auto_claim_day >= 0 AND auto_claim_day <= 31),
    CHECK (claim_expiry_days >= 0),
    CHECK (
        (reward_kind = 'fixed'
            AND reward_fixed > 0 AND reward_percent_bps = 0)
        OR
        (reward_kind = 'percent_of_winnings'
            AND reward_percent_bps > 0 AND reward_percent_bps <= 10000 AND reward_fixed = 0)
    )
);
-- The ladder read: lowest rung first, live rows only.
CREATE INDEX IF NOT EXISTS game_rank_levels_ladder
    ON game_rank_levels (min_winnings, id) WHERE archived_at IS NULL;
-- Two live rungs cannot share a threshold: a player's level is unambiguous.
CREATE UNIQUE INDEX IF NOT EXISTS game_rank_levels_threshold
    ON game_rank_levels (min_winnings) WHERE archived_at IS NULL;

-- ─── per-player progress (projection) ────────────────────────────────────────
-- Lifetime winnings per player. Maintained in the SAME statement as the
-- wallet credit (ApplyEntryTx / applyGameWinSQL), exactly like
-- game_user_daily, so a retried Wave credit cannot double-count and no
-- request pays an extra round trip. Rebuildable from game_user_daily (which
-- is itself rebuildable from wallet_entries). level_* / rewards_total are
-- what the grader last settled; the level a screen SHOWS is always computed
-- from winnings against the live ladder, so a config edit needs no backfill.
CREATE TABLE IF NOT EXISTS game_rank_progress (
    user_id          BIGINT      PRIMARY KEY,
    winnings         BIGINT      NOT NULL DEFAULT 0,
    wins             BIGINT      NOT NULL DEFAULT 0,
    level_id         BIGINT      NOT NULL DEFAULT 0,
    level_no         INTEGER     NOT NULL DEFAULT 0,
    level_reached_at TIMESTAMPTZ,
    rewards_total    BIGINT      NOT NULL DEFAULT 0,   -- granted reward value, all statuses
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- The console's "ongoing players" table: biggest winners first, keyset-paged.
CREATE INDEX IF NOT EXISTS game_rank_progress_board
    ON game_rank_progress (winnings DESC, user_id);

-- ─── reward grants ───────────────────────────────────────────────────────────
-- One row per reward a player earned. source 'level' rows are minted by the
-- grader (one per level, ever); source 'admin' rows are console grants.
-- status mirrors commission_periods: claimable (waiting for the user),
-- claimed (user claimed), paid (credited without a claim), expired, void.
CREATE TABLE IF NOT EXISTS game_rank_rewards (
    id            BIGINT      PRIMARY KEY,
    user_id       BIGINT      NOT NULL,
    level_id      BIGINT      NOT NULL DEFAULT 0,        -- 0 = console grant
    level_no      INTEGER     NOT NULL DEFAULT 0,
    title         TEXT        NOT NULL,                 -- level title at grant time
    source        TEXT        NOT NULL DEFAULT 'level',  -- level | admin
    reward_kind   TEXT        NOT NULL DEFAULT 'fixed',
    base_winnings BIGINT      NOT NULL DEFAULT 0,        -- what a percentage was taken of
    amount        BIGINT      NOT NULL,
    currency      TEXT        NOT NULL DEFAULT 'coins',
    status        TEXT        NOT NULL,
    -- idem_key is the exactly-once key AND the wallet ref of a direct or
    -- auto-claimed credit, the same way creator_rewards.ledger_idem is:
    -- 'grank:{user}:{level}' for a grader grant (a level is earned once
    -- however often grading runs, on demand or from the sweeper), and
    -- 'grankadm:{admin}:{client_id}' for a console grant (a double-click or
    -- a retried request grants once).
    idem_key      TEXT        NOT NULL,
    granted_by    BIGINT      NOT NULL DEFAULT 0,        -- console grants: the admin
    note          TEXT        NOT NULL DEFAULT '',
    granted_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at    TIMESTAMPTZ,
    claimed_at    TIMESTAMPTZ,
    claim_ref     TEXT,
    CHECK (amount > 0),
    CHECK (source IN ('level', 'admin')),
    CHECK (reward_kind IN ('fixed', 'percent_of_winnings')),
    CHECK (currency IN ('coins', 'diamonds', 'beans')),
    CHECK (status IN ('claimable', 'claimed', 'paid', 'expired', 'void'))
);
-- This index IS the exactly-once rule for every grant path: the grader (on
-- demand and from the sweeper) and the console both collide here instead of
-- paying twice.
CREATE UNIQUE INDEX IF NOT EXISTS game_rank_rewards_idem
    ON game_rank_rewards (idem_key);
CREATE INDEX IF NOT EXISTS game_rank_rewards_by_user
    ON game_rank_rewards (user_id, id DESC);
CREATE INDEX IF NOT EXISTS game_rank_rewards_by_level
    ON game_rank_rewards (level_id, id DESC) WHERE level_id > 0;
-- Auto-claim worker pages open rewards per level, keyset on id.
CREATE INDEX IF NOT EXISTS game_rank_rewards_open
    ON game_rank_rewards (level_id, id) WHERE status = 'claimable';
-- Expiry sweeper reads only lapsed claimables.
CREATE INDEX IF NOT EXISTS game_rank_rewards_due_expiry
    ON game_rank_rewards (expires_at) WHERE status = 'claimable' AND expires_at IS NOT NULL;

-- ─── backfill ────────────────────────────────────────────────────────────────
-- Lifetime winnings already on the ledger, from the existing daily
-- projection. One-time; later wins are added in the same statement as the
-- wallet credit, so retries cannot double-count. No rewards are minted here:
-- nothing is owed until an admin configures a level.
INSERT INTO game_rank_progress (user_id, winnings, wins)
SELECT user_id, sum(coins), sum(wins) FROM game_user_daily GROUP BY 1
ON CONFLICT (user_id) DO UPDATE SET
    winnings   = EXCLUDED.winnings,
    wins       = EXCLUDED.wins,
    updated_at = now();

-- ─── permissions ─────────────────────────────────────────────────────────────
-- Same grant shape as commission.manage: Administrator (10) and the
-- platform finance role (9) get it; anything else is assigned from Roles.
INSERT INTO permissions (id, slug, name, category, is_system)
SELECT v.id, v.slug, v.name, 'finance', TRUE
FROM (VALUES
    (195, 'gamerank.manage', 'Configure game winning ranking levels and grant rewards'),
    (196, 'gamerank.view',   'View game winning ranking progress and rewards')
) AS v(id, slug, name)
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = v.slug);

INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT r.id, p.id, 4
FROM permissions p, (VALUES (9), (10)) AS r(id)
WHERE p.slug IN ('gamerank.manage', 'gamerank.view')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down
DELETE FROM user_permissions WHERE permission_id IN (195, 196);
DELETE FROM role_permissions WHERE permission_id IN (195, 196);
DELETE FROM permissions WHERE id IN (195, 196);
DROP TABLE IF EXISTS game_rank_rewards;
DROP TABLE IF EXISTS game_rank_progress;
DROP TABLE IF EXISTS game_rank_levels;

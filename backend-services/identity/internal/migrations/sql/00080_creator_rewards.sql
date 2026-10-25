-- +goose Up
-- Creator rewards: viewers gift feed posts (same gifting engine, new
-- post_id context), creators earn two ways — gift credits and milestone
-- bonuses (reach X views / likes / comments / shares / gift value) — with
-- direct or claim delivery. Projections keep every creator read off the
-- gifting fact table; rules live in creator_reward_rules; the knobs live in
-- app_settings (creator.*) so the hot path never reads config from the
-- database.

-- ─── gifting context ──────────────────────────────────────────────────────────

-- A gift sent on a feed post carries the post id; live gifts keep 0. Separate
-- column, NOT room_id: room ids and post ids share a number space and the
-- room projections must never mix contexts.
ALTER TABLE gifting.gifts ADD COLUMN IF NOT EXISTS post_id BIGINT NOT NULL DEFAULT 0;

-- Senders list for one post ("who gifted this video"), newest first.
CREATE INDEX IF NOT EXISTS gifts_by_post ON gifting.gifts (post_id, created_at DESC) WHERE post_id > 0;

-- Receiver credits can pay out in beans when the console picks that currency;
-- the ledger records the exact asset moved.
ALTER TABLE gifting.distribution_ledger ADD COLUMN IF NOT EXISTS beans BIGINT NOT NULL DEFAULT 0;

-- ─── projections (rebuildable from gifting.gifts) ─────────────────────────────

-- Per post: what it earned. One upsert inside each gift transaction; the
-- "this video earned X" overlay and the admin post view read this row only.
CREATE TABLE IF NOT EXISTS creator_post_stats (
    post_id    BIGINT PRIMARY KEY,
    author_id  BIGINT NOT NULL,
    gift_count BIGINT NOT NULL DEFAULT 0,
    gift_coins BIGINT NOT NULL DEFAULT 0,  -- coins senders spent (stable unit)
    earned     BIGINT NOT NULL DEFAULT 0,  -- credited to the creator, in creator.receive_currency
    bonus      BIGINT NOT NULL DEFAULT 0,  -- milestone bonuses granted on this post
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS creator_post_stats_by_author ON creator_post_stats (author_id, earned DESC);

-- Per creator per day: powers daily / weekly / monthly / total stats and the
-- top-creators leaderboard without ever scanning facts.
CREATE TABLE IF NOT EXISTS creator_user_daily (
    user_id    BIGINT NOT NULL,
    day        DATE   NOT NULL,
    gift_count BIGINT NOT NULL DEFAULT 0,
    gift_coins BIGINT NOT NULL DEFAULT 0,
    earned     BIGINT NOT NULL DEFAULT 0,
    bonus      BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, day)
);
CREATE INDEX IF NOT EXISTS creator_user_daily_by_day ON creator_user_daily (day);

-- Per post per sender: the "who gifted this video" list. An upsert per gift
-- keeps the read a LIMIT-ed index scan instead of a GROUP BY over millions of
-- fact rows on a viral post.
CREATE TABLE IF NOT EXISTS creator_post_senders (
    post_id    BIGINT NOT NULL,
    sender_id  BIGINT NOT NULL,
    gift_count BIGINT NOT NULL DEFAULT 0,
    gift_coins BIGINT NOT NULL DEFAULT 0,
    last_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (post_id, sender_id)
);
CREATE INDEX IF NOT EXISTS creator_post_senders_top ON creator_post_senders (post_id, gift_coins DESC);

-- ─── milestone rules ──────────────────────────────────────────────────────────

-- One row = "reach <threshold> <metric> → <amount> <currency>". scope 1 rules
-- award once per qualifying post; scope 2 rules once per account. Rewards are
-- fixed amounts or a percentage (bps) of gift earnings. delivery 'direct'
-- credits the wallet immediately; 'claim' parks the reward until the creator
-- claims it (window / min / max are global creator.* settings).
CREATE TABLE IF NOT EXISTS creator_reward_rules (
    id             BIGINT PRIMARY KEY,
    name           TEXT NOT NULL,
    enabled        BOOLEAN NOT NULL DEFAULT TRUE,
    post_kind      SMALLINT NOT NULL DEFAULT 0,  -- 0 any · 1 video · 2 photo
    scope          SMALLINT NOT NULL DEFAULT 1,  -- 1 per post · 2 whole account
    metric         TEXT NOT NULL,                -- views|likes|comments|shares|gift_value|followers
    threshold      BIGINT NOT NULL CHECK (threshold > 0),
    reward_kind    TEXT NOT NULL DEFAULT 'fixed', -- fixed | percent_of_gifts
    amount         BIGINT NOT NULL CHECK (amount > 0), -- fixed amount, or bps for percent
    currency       TEXT NOT NULL DEFAULT 'coins',      -- coins | diamonds | beans
    delivery       TEXT NOT NULL DEFAULT 'direct',     -- direct | claim
    min_followers  BIGINT NOT NULL DEFAULT 0,
    min_gift_value BIGINT NOT NULL DEFAULT 0,  -- post/account must also have earned this from gifts
    role_ids       TEXT NOT NULL DEFAULT '',   -- CSV of creator roles; empty = everyone
    sort           INT  NOT NULL DEFAULT 0,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ─── earned rewards ───────────────────────────────────────────────────────────

-- kind 1: a gift credit held for claim (creator.gift_delivery = claim); the
--         money sits in the gifting ledger as settle_state 6 and moves on
--         claim with the allocation's own idempotency key.
-- kind 2: a milestone bonus (direct = already paid, claim = claimable).
CREATE TABLE IF NOT EXISTS creator_rewards (
    id           BIGINT PRIMARY KEY,
    user_id      BIGINT NOT NULL,
    post_id      BIGINT NOT NULL DEFAULT 0,  -- 0 = account-scope bonus
    kind         SMALLINT NOT NULL,          -- 1 gift credit · 2 milestone bonus
    rule_id      BIGINT NOT NULL DEFAULT 0,
    gift_fact_id BIGINT NOT NULL DEFAULT 0,
    amount       BIGINT NOT NULL CHECK (amount > 0),
    currency     TEXT NOT NULL,
    -- 1 paid · 2 claimable · 3 claimed · 4 expired
    status       SMALLINT NOT NULL DEFAULT 2,
    ledger_idem  TEXT NOT NULL,
    note         TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    claimed_at   TIMESTAMPTZ
);

-- One bonus per rule per post (post_id 0 = per account), however often the
-- evaluator runs.
CREATE UNIQUE INDEX IF NOT EXISTS creator_rewards_once ON creator_rewards (rule_id, user_id, post_id) WHERE kind = 2;
-- The ledger idem doubles as the exactly-once key for the wallet move.
CREATE UNIQUE INDEX IF NOT EXISTS creator_rewards_idem ON creator_rewards (ledger_idem);
CREATE INDEX IF NOT EXISTS creator_rewards_by_user ON creator_rewards (user_id, status, id DESC);
CREATE INDEX IF NOT EXISTS creator_rewards_by_post ON creator_rewards (post_id, id DESC) WHERE post_id > 0;

-- ─── shares ───────────────────────────────────────────────────────────────────

-- One counted share per person per post, same honesty rule as post_views;
-- posts.share_count moves only when a row actually appears.
CREATE TABLE IF NOT EXISTS post_shares (
    post_id    BIGINT NOT NULL,
    user_id    BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (post_id, user_id)
);

-- ─── permissions ──────────────────────────────────────────────────────────────
-- Only Administrator (role 10) gets these by default; assign to other roles
-- from Roles → permissions like any other permission.

INSERT INTO permissions (id, slug, name, category, is_system)
SELECT v.id, v.slug, v.name, 'creator', TRUE
FROM (VALUES
    (193, 'creator.manage', 'Configure creator rewards, rules and claims'),
    (194, 'creator.view',   'View creator rewards and post gift records')
) AS v(id, slug, name)
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = v.slug);

INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT 10, p.id, 4
FROM permissions p
WHERE p.slug IN ('creator.manage', 'creator.view')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down
DELETE FROM role_permissions WHERE permission_id IN (
    SELECT id FROM permissions WHERE slug IN ('creator.manage', 'creator.view'));
DELETE FROM permissions WHERE slug IN ('creator.manage', 'creator.view');
DROP TABLE IF EXISTS post_shares;
DROP TABLE IF EXISTS creator_post_senders;
DROP TABLE IF EXISTS creator_rewards;
DROP TABLE IF EXISTS creator_reward_rules;
DROP TABLE IF EXISTS creator_user_daily;
DROP TABLE IF EXISTS creator_post_stats;
DROP INDEX IF EXISTS gifting.gifts_by_post;
ALTER TABLE gifting.gifts DROP COLUMN IF EXISTS post_id;
ALTER TABLE gifting.distribution_ledger DROP COLUMN IF EXISTS beans;

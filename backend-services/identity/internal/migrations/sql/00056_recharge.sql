-- +goose Up

-- ─── Ledger audit columns ────────────────────────────────────────────────────
-- Every wallet movement now records who was on the other side (peer_id: the
-- gift receiver, the sender, a future transfer counterparty), who caused it
-- when it was not the owner (actor_id: the admin who adjusted or approved),
-- and a short human label (note: "Rose ×3", "JazzCash recharge", "Game: X").
-- Together with kind + ref this answers "where did these coins come from and
-- where did they go" for any account without joining five feature tables.
ALTER TABLE wallet_entries
    ADD COLUMN IF NOT EXISTS peer_id  BIGINT,
    ADD COLUMN IF NOT EXISTS actor_id BIGINT,
    ADD COLUMN IF NOT EXISTS note     TEXT NOT NULL DEFAULT '';

-- ─── Recharge packages ───────────────────────────────────────────────────────
-- What a user can buy: a fiat price in one currency, the coins it buys, and
-- optionally which country sees it (NULL = everywhere).
CREATE TABLE IF NOT EXISTS recharge_packages (
    id          BIGINT PRIMARY KEY,
    title       TEXT NOT NULL DEFAULT '',
    country_id  SMALLINT REFERENCES countries(id),
    currency    TEXT NOT NULL,                       -- ISO 4217 code, e.g. PKR, USD
    price_minor BIGINT NOT NULL CHECK (price_minor > 0), -- in minor units (paisa / cents)
    coins       BIGINT NOT NULL CHECK (coins > 0),
    bonus_coins BIGINT NOT NULL DEFAULT 0 CHECK (bonus_coins >= 0),
    status      SMALLINT NOT NULL DEFAULT 1,         -- 1 on, 0 off
    sort_order  INT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS recharge_packages_pick_idx
    ON recharge_packages (status, country_id, sort_order, id);

-- ─── Recharge methods ────────────────────────────────────────────────────────
-- Where the user sends the money: the platform's own receiving account for a
-- channel (bank, JazzCash, Easypaisa, USDT…), with the instructions shown
-- beside it. Optionally per country.
CREATE TABLE IF NOT EXISTS recharge_methods (
    id            BIGINT PRIMARY KEY,
    name          TEXT NOT NULL,                     -- "JazzCash"
    title         TEXT NOT NULL DEFAULT '',          -- short subtitle
    account_title TEXT NOT NULL,                     -- holder name
    account_no    TEXT NOT NULL,                     -- number / IBAN / wallet address
    instructions  TEXT NOT NULL DEFAULT '',          -- message shown to the payer
    country_id    SMALLINT REFERENCES countries(id),
    status        SMALLINT NOT NULL DEFAULT 1,
    sort_order    INT NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS recharge_methods_pick_idx
    ON recharge_methods (status, country_id, sort_order, id);

-- ─── Recharge requests ───────────────────────────────────────────────────────
-- One payment claim: which package, through which method, with the proof
-- screenshot. Package and method fields are snapshotted so the row stays
-- truthful after the catalog changes. Coins are credited only on approval
-- (ledger kind top-up, ref "recharge:<id>", so a retried approve cannot
-- credit twice).
CREATE TABLE IF NOT EXISTS recharge_requests (
    id             BIGINT PRIMARY KEY,
    user_id        BIGINT NOT NULL REFERENCES users(id),
    package_id     BIGINT NOT NULL,
    package_title  TEXT NOT NULL DEFAULT '',
    currency       TEXT NOT NULL,
    price_minor    BIGINT NOT NULL,
    coins          BIGINT NOT NULL,                  -- asked for (package coins + bonus)
    method_id      BIGINT NOT NULL,
    method_name    TEXT NOT NULL,
    account_title  TEXT NOT NULL,
    account_no     TEXT NOT NULL,
    country_id     SMALLINT,
    screenshot_key TEXT NOT NULL,
    user_note      TEXT NOT NULL DEFAULT '',
    status         SMALLINT NOT NULL DEFAULT 0,      -- 0 pending, 1 approved, 2 rejected
    note           TEXT NOT NULL DEFAULT '',         -- reviewer's reason, shown to the user
    credited_coins BIGINT NOT NULL DEFAULT 0,        -- what was actually credited
    decided_by     BIGINT,
    decided_at     TIMESTAMPTZ,
    idem_key       TEXT NOT NULL UNIQUE,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS recharge_requests_queue_idx ON recharge_requests (status, id DESC);
CREATE INDEX IF NOT EXISTS recharge_requests_user_idx  ON recharge_requests (user_id, id DESC);

-- ─── Permissions ─────────────────────────────────────────────────────────────
-- finance.view_ledger already exists (id 50 from 00002); only seed the new one.
INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 163, 'finance.manage_recharge', 'Manage recharge (packages, methods, approvals)', 'finance', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'finance.manage_recharge');

INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT r.id, p.id, 4
FROM permissions p,
     (VALUES (9), (10)) AS r(id)
WHERE p.slug IN ('finance.manage_recharge', 'finance.view_ledger')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down

DELETE FROM user_permissions WHERE permission_id = 163;
DELETE FROM role_permissions WHERE permission_id = 163;
DELETE FROM permissions WHERE id = 163;

DROP TABLE IF EXISTS recharge_requests;
DROP TABLE IF EXISTS recharge_methods;
DROP TABLE IF EXISTS recharge_packages;

ALTER TABLE wallet_entries
    DROP COLUMN IF EXISTS note,
    DROP COLUMN IF EXISTS actor_id,
    DROP COLUMN IF EXISTS peer_id;

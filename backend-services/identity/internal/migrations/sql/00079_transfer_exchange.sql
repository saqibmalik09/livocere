-- +goose Up
-- Transfers (user → user, per-role rules) and Exchange (user ↔ system
-- conversion). Two separate features: separate tables, separate settings
-- (transfer.* / exchange.* in app_settings), separate ledger kinds (21–26),
-- separate histories. Rules live as JSON in app_settings so the hot path
-- never reads config from the database.

-- ─── transfers ────────────────────────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS transfer_records (
    id              BIGINT PRIMARY KEY,
    sender_id       BIGINT NOT NULL REFERENCES users (id),
    receiver_id     BIGINT NOT NULL REFERENCES users (id),
    amount          BIGINT NOT NULL CHECK (amount > 0),
    debit_currency  TEXT   NOT NULL,
    credit_currency TEXT   NOT NULL,
    fee_amount      BIGINT NOT NULL DEFAULT 0 CHECK (fee_amount >= 0),
    fee_receiver_id BIGINT REFERENCES users (id),
    note            TEXT   NOT NULL DEFAULT '',
    -- 1 pending · 2 completed · 3 disputed · 4 failed
    status          SMALLINT NOT NULL DEFAULT 2,
    status_note     TEXT   NOT NULL DEFAULT '',
    idem_key        TEXT   NOT NULL UNIQUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Keyset history pages and the rolling-window limit sums.
CREATE INDEX IF NOT EXISTS transfer_records_by_sender   ON transfer_records (sender_id, id DESC);
CREATE INDEX IF NOT EXISTS transfer_records_by_receiver ON transfer_records (receiver_id, id DESC);
CREATE INDEX IF NOT EXISTS transfer_records_by_status   ON transfer_records (status, id DESC);
CREATE INDEX IF NOT EXISTS transfer_records_sender_window   ON transfer_records (sender_id, created_at);
CREATE INDEX IF NOT EXISTS transfer_records_receiver_window ON transfer_records (receiver_id, created_at);

-- Per-user limit overrides; a missing row means "no override".
CREATE TABLE IF NOT EXISTS transfer_limits (
    user_id          BIGINT PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    send_max         BIGINT NOT NULL DEFAULT 0 CHECK (send_max >= 0),
    send_window_days INT    NOT NULL DEFAULT 1 CHECK (send_window_days >= 1),
    recv_max         BIGINT NOT NULL DEFAULT 0 CHECK (recv_max >= 0),
    recv_window_days INT    NOT NULL DEFAULT 1 CHECK (recv_window_days >= 1),
    note             TEXT   NOT NULL DEFAULT '',
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS transfer_disputes (
    id          BIGINT PRIMARY KEY,
    transfer_id BIGINT NOT NULL REFERENCES transfer_records (id),
    opener_id   BIGINT NOT NULL REFERENCES users (id),
    against_id  BIGINT NOT NULL REFERENCES users (id),
    reason      TEXT   NOT NULL,
    -- 1 open · 2 resolved · 3 dismissed
    status      SMALLINT NOT NULL DEFAULT 1,
    resolution  TEXT   NOT NULL DEFAULT '',
    resolved_by BIGINT,
    resolved_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS transfer_disputes_by_status ON transfer_disputes (status, id DESC);
CREATE INDEX IF NOT EXISTS transfer_disputes_by_opener ON transfer_disputes (opener_id, id DESC);
CREATE INDEX IF NOT EXISTS transfer_disputes_by_against ON transfer_disputes (against_id, id DESC);

-- The chat under each dispute; sender_id 0 = the system / console.
CREATE TABLE IF NOT EXISTS transfer_dispute_messages (
    id         BIGINT PRIMARY KEY,
    dispute_id BIGINT NOT NULL REFERENCES transfer_disputes (id) ON DELETE CASCADE,
    sender_id  BIGINT NOT NULL DEFAULT 0,
    body       TEXT   NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS transfer_dispute_messages_by_dispute
    ON transfer_dispute_messages (dispute_id, id);

-- ─── exchange ─────────────────────────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS exchange_records (
    id              BIGINT PRIMARY KEY,
    user_id         BIGINT NOT NULL REFERENCES users (id),
    from_currency   TEXT   NOT NULL,
    to_currency     TEXT   NOT NULL,
    amount          BIGINT NOT NULL CHECK (amount > 0),      -- spent, in from_currency
    converted       BIGINT NOT NULL CHECK (converted > 0),   -- before fee, in to_currency
    fee_amount      BIGINT NOT NULL DEFAULT 0 CHECK (fee_amount >= 0),
    received        BIGINT NOT NULL CHECK (received > 0),    -- converted − fee
    rate_bps        BIGINT NOT NULL DEFAULT 10000,           -- frozen as priced
    fee_bps         BIGINT NOT NULL DEFAULT 0,
    fee_receiver_id BIGINT REFERENCES users (id),
    idem_key        TEXT   NOT NULL UNIQUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS exchange_records_by_user ON exchange_records (user_id, id DESC);
CREATE INDEX IF NOT EXISTS exchange_records_window
    ON exchange_records (user_id, from_currency, to_currency, created_at);

-- ─── permissions ──────────────────────────────────────────────────────────────
-- manage/view gate the console pages; send/use gate the in-app features.
-- Roles 9 and 10 (Administrator) run the console; the default role (1) and
-- the Administrator can send/use out of the box — all of it reassignable per
-- role in Roles → permissions, since grants are plain role_permissions rows.

INSERT INTO permissions (id, slug, name, category, is_system)
SELECT v.id, v.slug, v.name, 'finance', TRUE
FROM (VALUES
    (187, 'transfer.manage', 'Configure transfers, resolve disputes and set user limits'),
    (188, 'transfer.view',   'View transfer transactions and disputes'),
    (189, 'transfer.send',   'Send balance transfers in the app'),
    (190, 'exchange.manage', 'Configure currency exchange pairs, rates and fees'),
    (191, 'exchange.view',   'View exchange transactions'),
    (192, 'exchange.use',    'Exchange own balance in the app')
) AS v(id, slug, name)
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = v.slug);

INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT r.id, p.id, 4
FROM permissions p, (VALUES (9), (10)) AS r(id)
WHERE p.slug IN ('transfer.manage', 'transfer.view', 'exchange.manage', 'exchange.view')
ON CONFLICT (role_id, permission_id) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT r.id, p.id, 4
FROM permissions p, (VALUES (1), (10)) AS r(id)
WHERE p.slug IN ('transfer.send', 'exchange.use')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down
DELETE FROM role_permissions WHERE permission_id IN (
    SELECT id FROM permissions
    WHERE slug IN ('transfer.manage','transfer.view','transfer.send',
                   'exchange.manage','exchange.view','exchange.use'));
DELETE FROM permissions
WHERE slug IN ('transfer.manage','transfer.view','transfer.send',
               'exchange.manage','exchange.view','exchange.use');
DROP TABLE IF EXISTS exchange_records;
DROP TABLE IF EXISTS transfer_dispute_messages;
DROP TABLE IF EXISTS transfer_disputes;
DROP TABLE IF EXISTS transfer_limits;
DROP TABLE IF EXISTS transfer_records;

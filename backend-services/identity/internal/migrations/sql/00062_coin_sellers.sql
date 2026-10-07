-- +goose Up
-- Coin sellers: members of roles the console flags as "seller roles" hold a
-- float (topped up by the console through the ledger) and send it to users
-- in-app. Every movement is a wallet_entries row (the ledger stays the one
-- truth); these tables are the seller-facing records around those moves —
-- who sent what to whom, what a user asked a seller for (with the payment
-- proof), and any dispute raised over a transfer, with its conversation.

-- One row per seller the console has touched: contact fields the list may
-- show, the on/off switch, and optional per-seller limit overrides
-- (0 = the global setting applies).
CREATE TABLE seller_profiles (
    user_id    BIGINT      PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    whatsapp   TEXT        NOT NULL DEFAULT '',
    account_no TEXT        NOT NULL DEFAULT '',
    active     BOOLEAN     NOT NULL DEFAULT TRUE,
    min_send   BIGINT      NOT NULL DEFAULT 0,
    max_send   BIGINT      NOT NULL DEFAULT 0,
    note       TEXT        NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- One row per seller → user send. The money itself moved in wallet_entries
-- (debit seller / credit receiver / fee / bonus) inside the same transaction;
-- this row is the record every history, total and status reads from.
-- status: 1 pending · 2 completed · 3 disputed · 4 failed
CREATE TABLE seller_transfers (
    id                BIGINT      PRIMARY KEY,
    seller_id         BIGINT      NOT NULL REFERENCES users (id),
    receiver_id       BIGINT      NOT NULL REFERENCES users (id),
    amount            BIGINT      NOT NULL CHECK (amount > 0),
    debit_currency    TEXT        NOT NULL,
    credit_currency   TEXT        NOT NULL,
    fee_amount        BIGINT      NOT NULL DEFAULT 0,
    fee_receiver_id   BIGINT,
    bonus_amount      BIGINT      NOT NULL DEFAULT 0,
    bonus_receiver_id BIGINT,
    note              TEXT        NOT NULL DEFAULT '',
    status            SMALLINT    NOT NULL DEFAULT 2,
    status_note       TEXT        NOT NULL DEFAULT '',
    request_id        BIGINT,
    idem_key          TEXT        NOT NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX seller_transfers_idem ON seller_transfers (idem_key);
CREATE INDEX seller_transfers_by_seller   ON seller_transfers (seller_id, id DESC);
CREATE INDEX seller_transfers_by_receiver ON seller_transfers (receiver_id, id DESC);
CREATE INDEX seller_transfers_by_status   ON seller_transfers (status, id DESC);
-- The per-receiver daily cap reads today's sum for one (seller, receiver).
CREATE INDEX seller_transfers_daily ON seller_transfers (seller_id, receiver_id, created_at);

-- A user asking a seller for a recharge: amount, optional payment screenshot
-- (the console decides whether proof is required), and the seller's decision.
-- status: 1 pending · 2 approved (transfer_id set) · 3 rejected · 4 cancelled
CREATE TABLE seller_requests (
    id             BIGINT      PRIMARY KEY,
    seller_id      BIGINT      NOT NULL REFERENCES users (id),
    user_id        BIGINT      NOT NULL REFERENCES users (id),
    amount         BIGINT      NOT NULL CHECK (amount > 0),
    screenshot_key TEXT        NOT NULL DEFAULT '',
    note           TEXT        NOT NULL DEFAULT '',
    status         SMALLINT    NOT NULL DEFAULT 1,
    decision_note  TEXT        NOT NULL DEFAULT '',
    transfer_id    BIGINT,
    idem_key       TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    decided_at     TIMESTAMPTZ
);
CREATE UNIQUE INDEX seller_requests_idem ON seller_requests (idem_key) WHERE idem_key IS NOT NULL;
CREATE INDEX seller_requests_by_seller ON seller_requests (seller_id, status, id DESC);
CREATE INDEX seller_requests_by_user   ON seller_requests (user_id, id DESC);

-- A dispute one user raises against a seller, usually over one transfer.
-- Who sees it: the filer, the seller, the console (sellers.manage/view) and —
-- when the console allows it — the seller's role upline.
-- status: 1 open · 2 resolved · 3 dismissed
CREATE TABLE seller_disputes (
    id          BIGINT      PRIMARY KEY,
    transfer_id BIGINT      REFERENCES seller_transfers (id),
    seller_id   BIGINT      NOT NULL REFERENCES users (id),
    user_id     BIGINT      NOT NULL REFERENCES users (id),
    reason      TEXT        NOT NULL,
    status      SMALLINT    NOT NULL DEFAULT 1,
    resolution  TEXT        NOT NULL DEFAULT '',
    resolved_by BIGINT,
    resolved_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX seller_disputes_by_seller ON seller_disputes (seller_id, status, id DESC);
CREATE INDEX seller_disputes_by_user   ON seller_disputes (user_id, id DESC);
CREATE INDEX seller_disputes_open      ON seller_disputes (status, id DESC);

-- The dispute's conversation: the filer, the seller, the console and the
-- system (resolution lines) all write here. Append-only.
CREATE TABLE seller_dispute_messages (
    id         BIGINT      PRIMARY KEY,
    dispute_id BIGINT      NOT NULL REFERENCES seller_disputes (id) ON DELETE CASCADE,
    sender_id  BIGINT      NOT NULL DEFAULT 0, -- 0 = the system
    body       TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX seller_dispute_messages_by_dispute ON seller_dispute_messages (dispute_id, id);

-- Permissions: manage (console: configure, top up, toggle, resolve), view
-- (see the sellers section, transactions and disputes — grant to any role
-- from the Roles screen), send (a seller may actually move their float —
-- "cannot cut until the permission is set").
INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 180, 'sellers.manage', 'Manage coin sellers (top up, configure, resolve disputes)', 'finance', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'sellers.manage');
INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 181, 'sellers.view', 'View coin sellers, transactions and disputes', 'finance', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'sellers.view');
INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 182, 'sellers.send', 'Send seller balance to users', 'finance', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'sellers.send');

INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT r.id, p.id, 4
FROM permissions p, (VALUES (9), (10)) AS r(id)
WHERE p.slug IN ('sellers.manage', 'sellers.view')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down
DELETE FROM role_permissions WHERE permission_id IN (180, 181, 182);
DELETE FROM permissions WHERE id IN (180, 181, 182);
DROP TABLE IF EXISTS seller_dispute_messages;
DROP TABLE IF EXISTS seller_disputes;
DROP TABLE IF EXISTS seller_requests;
DROP TABLE IF EXISTS seller_transfers;
DROP TABLE IF EXISTS seller_profiles;

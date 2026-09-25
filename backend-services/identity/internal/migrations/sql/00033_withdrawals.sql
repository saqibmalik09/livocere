-- +goose Up
-- Diamond withdrawals.
--
-- payment_methods: how a creator can be paid (bank, mobile wallet, …), set up
-- from the console. country_id NULL = offered everywhere; otherwise only to
-- accounts from that country. account_label is the caption of the account
-- number field in the app ("IBAN", "Mobile number").
--
-- withdraw_requests: one ask. The diamonds are debited from the wallet the
-- moment the request is written (ledger kind 4 payout, same transaction) so a
-- balance can never be asked for twice; a rejection credits them back.
-- country_id is copied from the user at request time: the console groups the
-- queue by it and it must not move when the user later edits their profile.

CREATE TABLE IF NOT EXISTS payment_methods (
    id            BIGINT      PRIMARY KEY,
    name          TEXT        NOT NULL,
    title         TEXT        NOT NULL DEFAULT '',
    description   TEXT        NOT NULL DEFAULT '',
    message       TEXT        NOT NULL DEFAULT '',
    account_label TEXT        NOT NULL DEFAULT 'Account number',
    country_id    SMALLINT    REFERENCES countries (id),
    min_diamonds  BIGINT      NOT NULL DEFAULT 0, -- 0 = the global minimum
    max_diamonds  BIGINT      NOT NULL DEFAULT 0, -- 0 = the global maximum
    status        SMALLINT    NOT NULL DEFAULT 1, -- 1 active · 0 off
    sort_order    INTEGER     NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (min_diamonds >= 0),
    CHECK (max_diamonds >= 0)
);
CREATE INDEX IF NOT EXISTS payment_methods_order ON payment_methods (status, sort_order, id);

CREATE TABLE IF NOT EXISTS withdraw_requests (
    id            BIGINT      PRIMARY KEY,
    user_id       BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    method_id     BIGINT      NOT NULL REFERENCES payment_methods (id),
    method_name   TEXT        NOT NULL,           -- as shown when asked
    country_id    SMALLINT    REFERENCES countries (id),
    account_title TEXT        NOT NULL,
    account_no    TEXT        NOT NULL,
    diamonds      BIGINT      NOT NULL,
    status        SMALLINT    NOT NULL DEFAULT 0, -- 0 pending · 1 approved · 2 rejected
    note          TEXT        NOT NULL DEFAULT '', -- console remark, shown to the user
    decided_by    BIGINT      REFERENCES users (id),
    decided_at    TIMESTAMPTZ,
    idem_key      TEXT        NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (diamonds > 0),
    CHECK (status IN (0, 1, 2))
);
CREATE UNIQUE INDEX IF NOT EXISTS withdraw_requests_idem      ON withdraw_requests (idem_key);
CREATE INDEX        IF NOT EXISTS withdraw_requests_by_user   ON withdraw_requests (user_id, id DESC);
CREATE INDEX        IF NOT EXISTS withdraw_requests_queue     ON withdraw_requests (status, country_id, id DESC);
CREATE INDEX        IF NOT EXISTS withdraw_requests_created   ON withdraw_requests (created_at DESC, id DESC);

-- Statement screens filter by day; the existing (user_id, id) index cannot.
CREATE INDEX IF NOT EXISTS wallet_entries_user_time ON wallet_entries (user_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS live_gifts_sender_time   ON live_gifts (sender_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS live_gifts_receiver_time ON live_gifts (receiver_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS user_frames_user_time    ON user_frames (user_id, created_at DESC, id DESC);

-- Console policy: bounds per request and the window of the month asks are
-- accepted in (day_from..day_to inclusive; 1..31 = always).
INSERT INTO app_settings (key, value, updated_at) VALUES
    ('withdraw.min_diamonds', '1000'::jsonb, now()),
    ('withdraw.max_diamonds', '1000000'::jsonb, now()),
    ('withdraw.day_from',     '1'::jsonb, now()),
    ('withdraw.day_to',       '31'::jsonb, now()),
    ('withdraw.closed_message', '""'::jsonb, now())
ON CONFLICT (key) DO NOTHING;

INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 77, 'finance.manage_withdrawals', 'Payment methods & withdrawals', 'finance', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'finance.manage_withdrawals');

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM permissions p, (VALUES (8), (9), (10)) AS r(id)
WHERE p.slug = 'finance.manage_withdrawals'
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM role_permissions WHERE permission_id = (SELECT id FROM permissions WHERE slug = 'finance.manage_withdrawals');
DELETE FROM permissions WHERE slug = 'finance.manage_withdrawals';
DELETE FROM app_settings WHERE key IN ('withdraw.min_diamonds', 'withdraw.max_diamonds', 'withdraw.day_from', 'withdraw.day_to', 'withdraw.closed_message');
DROP INDEX IF EXISTS user_frames_user_time;
DROP INDEX IF EXISTS live_gifts_receiver_time;
DROP INDEX IF EXISTS live_gifts_sender_time;
DROP INDEX IF EXISTS wallet_entries_user_time;
DROP TABLE IF EXISTS withdraw_requests;
DROP TABLE IF EXISTS payment_methods;

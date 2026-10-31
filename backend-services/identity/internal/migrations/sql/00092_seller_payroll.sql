-- +goose Up
-- Per-seller payroll: a user holds diamonds and asks a coin seller to pay
-- them fiat (the reverse of a recharge request). Off by default on every
-- seller; the console opts each one in. Approve does not move the seller's
-- float — they pay off-ledger and attach proof. Reject refunds the hold.

ALTER TABLE seller_profiles
    ADD COLUMN IF NOT EXISTS payroll_enabled BOOLEAN NOT NULL DEFAULT FALSE;

-- status: 1 pending · 2 approved · 3 rejected
-- channel: bank | binance | other
CREATE TABLE seller_payroll_requests (
    id                     BIGINT      PRIMARY KEY,
    seller_id              BIGINT      NOT NULL REFERENCES users (id),
    user_id                BIGINT      NOT NULL REFERENCES users (id),
    diamonds               BIGINT      NOT NULL CHECK (diamonds > 0),
    channel                TEXT        NOT NULL,
    extra_method_name      TEXT        NOT NULL DEFAULT '',
    extra_account_no       TEXT        NOT NULL DEFAULT '',
    note                   TEXT        NOT NULL DEFAULT '',
    screenshot_key         TEXT        NOT NULL DEFAULT '',
    payment_screenshot_key TEXT        NOT NULL DEFAULT '',
    status                 SMALLINT    NOT NULL DEFAULT 1,
    decision_note          TEXT        NOT NULL DEFAULT '',
    idem_key               TEXT,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    decided_at             TIMESTAMPTZ,
    CONSTRAINT seller_payroll_channel CHECK (channel IN ('bank', 'binance', 'other')),
    CONSTRAINT seller_payroll_status  CHECK (status IN (1, 2, 3))
);
CREATE UNIQUE INDEX seller_payroll_idem ON seller_payroll_requests (idem_key) WHERE idem_key IS NOT NULL;
CREATE UNIQUE INDEX seller_payroll_one_pending ON seller_payroll_requests (user_id, seller_id) WHERE status = 1;
CREATE INDEX seller_payroll_by_seller ON seller_payroll_requests (seller_id, status, id DESC);
CREATE INDEX seller_payroll_by_user   ON seller_payroll_requests (user_id, id DESC);
CREATE INDEX seller_payroll_by_status ON seller_payroll_requests (status, id DESC);

CREATE TABLE seller_payroll_messages (
    id             BIGINT      PRIMARY KEY,
    request_id     BIGINT      NOT NULL REFERENCES seller_payroll_requests (id) ON DELETE CASCADE,
    sender_id      BIGINT      NOT NULL DEFAULT 0,
    body           TEXT        NOT NULL DEFAULT '',
    screenshot_key TEXT        NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX seller_payroll_messages_by_req ON seller_payroll_messages (request_id, id);

-- +goose Down
DROP TABLE IF EXISTS seller_payroll_messages;
DROP TABLE IF EXISTS seller_payroll_requests;
ALTER TABLE seller_profiles DROP COLUMN IF EXISTS payroll_enabled;

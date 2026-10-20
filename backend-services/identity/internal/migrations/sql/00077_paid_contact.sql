-- +goose Up
-- Paid chat & calls: a sender can be charged for messaging or calling a
-- receiver. Rates come from admin role-to-role rules or, when the console
-- allows it, from the receiver's own price. Every charge is one row here
-- plus wallet ledger entries (refs pcpay:/pcearn:/pcfee:/pcclaim:), so the
-- money and its record commit or roll back together.

-- Admin rules: sender holding any from_role (empty = anyone) paying a
-- receiver holding any to_role (empty = anyone). Highest priority wins.
-- Price 0 = that channel is free under this rule.
CREATE TABLE IF NOT EXISTS paid_contact_rates (
    id             BIGINT       PRIMARY KEY,
    label          TEXT         NOT NULL,
    enabled        BOOLEAN      NOT NULL DEFAULT TRUE,
    from_role_ids  SMALLINT[]   NOT NULL DEFAULT '{}',
    to_role_ids    SMALLINT[]   NOT NULL DEFAULT '{}',
    message_price  BIGINT       NOT NULL DEFAULT 0,
    message_unit   TEXT         NOT NULL DEFAULT 'message',
    audio_price    BIGINT       NOT NULL DEFAULT 0,
    audio_unit     TEXT         NOT NULL DEFAULT 'minute',
    video_price    BIGINT       NOT NULL DEFAULT 0,
    video_unit     TEXT         NOT NULL DEFAULT 'minute',
    priority       INTEGER      NOT NULL DEFAULT 0,
    archived_at    TIMESTAMPTZ,
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CHECK (message_price >= 0 AND audio_price >= 0 AND video_price >= 0),
    CHECK (message_unit IN ('message', 'conversation')),
    CHECK (audio_unit IN ('call', 'minute')),
    CHECK (video_unit IN ('call', 'minute'))
);

-- A receiver's own prices (only honoured while the console allows user
-- rates and the receiver holds an allowed role).
CREATE TABLE IF NOT EXISTS paid_contact_user_rates (
    user_id        BIGINT       PRIMARY KEY,
    message_price  BIGINT       NOT NULL DEFAULT 0,
    message_unit   TEXT         NOT NULL DEFAULT 'message',
    audio_price    BIGINT       NOT NULL DEFAULT 0,
    audio_unit     TEXT         NOT NULL DEFAULT 'minute',
    video_price    BIGINT       NOT NULL DEFAULT 0,
    video_unit     TEXT         NOT NULL DEFAULT 'minute',
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CHECK (message_price >= 0 AND audio_price >= 0 AND video_price >= 0),
    CHECK (message_unit IN ('message', 'conversation')),
    CHECK (audio_unit IN ('call', 'minute')),
    CHECK (video_unit IN ('call', 'minute'))
);

-- One row per charged unit (a message, a conversation unlock, a call, or
-- one minute of a call). promo rows consumed a free promotional unit:
-- nothing moved in any wallet. status: paid (earner credited at once),
-- claimable (waiting for the earner), claimed, expired.
CREATE TABLE IF NOT EXISTS paid_contact_charges (
    id               BIGINT      PRIMARY KEY,
    channel          TEXT        NOT NULL,
    unit             TEXT        NOT NULL,
    conversation_id  BIGINT      NOT NULL,
    call_id          BIGINT      NOT NULL DEFAULT 0,
    message_id       BIGINT      NOT NULL DEFAULT 0,
    minute           INTEGER     NOT NULL DEFAULT 0,
    payer_id         BIGINT      NOT NULL,
    earner_id        BIGINT      NOT NULL,
    debit_currency   TEXT        NOT NULL,
    credit_currency  TEXT        NOT NULL,
    amount           BIGINT      NOT NULL,
    fee              BIGINT      NOT NULL DEFAULT 0,
    net              BIGINT      NOT NULL,
    promo            BOOLEAN     NOT NULL DEFAULT FALSE,
    status           TEXT        NOT NULL,
    idem_key         TEXT        NOT NULL UNIQUE,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at       TIMESTAMPTZ,
    claimed_at       TIMESTAMPTZ,
    claim_ref        TEXT,
    balance_before   BIGINT,
    balance_after    BIGINT,
    CHECK (channel IN ('message', 'audio', 'video')),
    CHECK (unit IN ('message', 'conversation', 'call', 'minute')),
    CHECK (status IN ('paid', 'claimable', 'claimed', 'expired')),
    CHECK (amount >= 0 AND fee >= 0 AND net >= 0)
);
CREATE INDEX IF NOT EXISTS paid_contact_charges_earner ON paid_contact_charges (earner_id, id DESC);
CREATE INDEX IF NOT EXISTS paid_contact_charges_payer ON paid_contact_charges (payer_id, id DESC);
CREATE INDEX IF NOT EXISTS paid_contact_charges_conv_unlock ON paid_contact_charges (conversation_id, payer_id)
    WHERE unit = 'conversation';
CREATE INDEX IF NOT EXISTS paid_contact_charges_claimable ON paid_contact_charges (earner_id, id)
    WHERE status = 'claimable';
CREATE INDEX IF NOT EXISTS paid_contact_charges_expiry ON paid_contact_charges (expires_at)
    WHERE status = 'claimable';
CREATE INDEX IF NOT EXISTS paid_contact_charges_call ON paid_contact_charges (call_id) WHERE call_id <> 0;

-- Earner net per business day: the commission base for programs whose
-- source includes paid contact (mirrors gifting.user_daily).
CREATE TABLE IF NOT EXISTS paid_contact_daily (
    user_id  BIGINT NOT NULL,
    day      DATE   NOT NULL,
    amount   BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, day)
);

-- Promotional free units a payer consumed in one period (d:/w:/m: keys).
CREATE TABLE IF NOT EXISTS paid_contact_promo_usage (
    user_id        BIGINT  NOT NULL,
    period_key     TEXT    NOT NULL,
    messages_used  INTEGER NOT NULL DEFAULT 0,
    minutes_used   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, period_key)
);

-- Role commission programs can count paid-contact earnings as their base.
ALTER TABLE commission_programs ADD COLUMN IF NOT EXISTS source TEXT NOT NULL DEFAULT 'gifts';
ALTER TABLE commission_programs DROP CONSTRAINT IF EXISTS commission_programs_source_check;
ALTER TABLE commission_programs ADD CONSTRAINT commission_programs_source_check
    CHECK (source IN ('gifts', 'paid_contact', 'both'));

INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 186, 'paid_contact.manage', 'Configure paid chat and call rates and view charges', 'finance', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'paid_contact.manage');

INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT r.id, p.id, 4
FROM permissions p, (VALUES (9), (10)) AS r(id)
WHERE p.slug = 'paid_contact.manage'
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down
DELETE FROM role_permissions WHERE permission_id = 186;
DELETE FROM permissions WHERE id = 186;
ALTER TABLE commission_programs DROP CONSTRAINT IF EXISTS commission_programs_source_check;
ALTER TABLE commission_programs DROP COLUMN IF EXISTS source;
DROP TABLE IF EXISTS paid_contact_promo_usage;
DROP TABLE IF EXISTS paid_contact_daily;
DROP TABLE IF EXISTS paid_contact_charges;
DROP TABLE IF EXISTS paid_contact_user_rates;
DROP TABLE IF EXISTS paid_contact_rates;

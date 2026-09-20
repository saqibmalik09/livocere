-- +goose Up
-- Identity plane, cell-local. Design rules applied throughout:
--   * BIGINT snowflake PKs (time-sortable, shard-addressable)
--   * users table stays LEAN: only login identifiers + state (hot lookups);
--     everything else lives in satellite tables keyed by user_id
--   * every index exists for a named query; no speculative indexes
--   * keyset pagination only (id DESC), never OFFSET

CREATE EXTENSION IF NOT EXISTS citext;

-- ─── users: one row per account, identifiers only ───────────────────────────
-- Queries: by id (PK) | by username | by email | by phone. All O(1) index hits.
CREATE TABLE users (
    id         BIGINT PRIMARY KEY,
    username   CITEXT      NOT NULL,
    email      CITEXT,
    phone      TEXT,
    country    CHAR(2),
    state      SMALLINT    NOT NULL DEFAULT 1, -- 1 active · 2 banned · 3 deleted
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_username_key ON users (username);
CREATE UNIQUE INDEX users_email_key    ON users (email) WHERE email IS NOT NULL;
CREATE UNIQUE INDEX users_phone_key    ON users (phone) WHERE phone IS NOT NULL;

-- ─── profiles: display data, read on profile screens not on auth hot path ───
CREATE TABLE profiles (
    user_id    BIGINT PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    full_name  TEXT        NOT NULL DEFAULT '',
    location   TEXT,
    bio        TEXT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ─── credentials: password hash isolated from profile/identifier reads ──────
-- Row ABSENT = social-only account (password login not activated yet).
CREATE TABLE credentials (
    user_id         BIGINT PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    password_hash   TEXT        NOT NULL,
    password_set_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ─── oauth_identities: Google/Apple/Facebook links ───────────────────────────
CREATE TABLE oauth_identities (
    provider     SMALLINT    NOT NULL, -- 1 google · 2 apple · 3 facebook
    provider_uid TEXT        NOT NULL,
    user_id      BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    email        CITEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (provider, provider_uid)
);
CREATE INDEX oauth_identities_user ON oauth_identities (user_id);

-- ─── devices: one row per physical device (client-stable key, hashed) ────────
CREATE TABLE devices (
    id         BIGINT PRIMARY KEY,
    device_key TEXT        NOT NULL,
    platform   SMALLINT    NOT NULL DEFAULT 0, -- 0 unknown · 1 android · 2 ios · 3 web
    model      TEXT,
    first_seen TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX devices_key ON devices (device_key);

-- ─── user_devices: which accounts used which device ──────────────────────────
-- PK is (device_id, user_id) so "how many accounts on this device" — the
-- max-ids-per-device enforcement — is a single bounded index range scan.
CREATE TABLE user_devices (
    device_id  BIGINT      NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    first_seen TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (device_id, user_id)
);
CREATE INDEX user_devices_user ON user_devices (user_id);

-- ─── bans: one enforcement table for user / device / email / ip / country ────
-- Checked (fail closed) on signup AND login AND refresh.
CREATE TABLE bans (
    id           BIGINT PRIMARY KEY,
    subject_type SMALLINT    NOT NULL, -- 1 user · 2 device · 3 email · 4 ip · 5 country
    subject_key  TEXT        NOT NULL, -- user id / device key hash / email / ip / ISO2
    reason       TEXT        NOT NULL DEFAULT '',
    until        TIMESTAMPTZ,          -- NULL = permanent
    created_by   BIGINT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    lifted_at    TIMESTAMPTZ
);
-- Active-ban lookup is a partial unique index: one active ban per subject,
-- and the check never scans lifted history.
CREATE UNIQUE INDEX bans_active_key ON bans (subject_type, subject_key) WHERE lifted_at IS NULL;

-- ─── refresh_tokens: rotating families with reuse detection ──────────────────
CREATE TABLE refresh_tokens (
    id         BIGINT PRIMARY KEY,
    family_id  BIGINT      NOT NULL, -- one family per login session
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    device_id  BIGINT      NOT NULL,
    token_hash BYTEA       NOT NULL, -- sha256(token); raw token never stored
    issued_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    rotated_to BIGINT,               -- non-null once rotated (reuse => theft signal)
    revoked_at TIMESTAMPTZ
);
CREATE UNIQUE INDEX refresh_tokens_hash   ON refresh_tokens (token_hash);
CREATE INDEX refresh_tokens_family        ON refresh_tokens (family_id);
CREATE INDEX refresh_tokens_user_device   ON refresh_tokens (user_id, device_id);

-- ─── auth_attempts: the security audit log (every signup/login/refresh) ──────
-- Append-only. Reads are keyset pages by device / user / identifier.
CREATE TABLE auth_attempts (
    id         BIGINT PRIMARY KEY,
    kind       SMALLINT    NOT NULL, -- 1 signup_email · 2 google · 3 login · 4 refresh · 5 password_activate · 6 logout
    identifier TEXT,
    user_id    BIGINT,
    device_id  BIGINT,
    ip         TEXT,
    outcome    SMALLINT    NOT NULL, -- see auth.Outcome* constants
    message    TEXT        NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX auth_attempts_device     ON auth_attempts (device_id, id DESC) WHERE device_id IS NOT NULL;
CREATE INDEX auth_attempts_user       ON auth_attempts (user_id, id DESC) WHERE user_id IS NOT NULL;
CREATE INDEX auth_attempts_identifier ON auth_attempts (identifier, id DESC) WHERE identifier IS NOT NULL;

-- ─── app_settings: dashboard-editable config (app name, limits, keys) ────────
-- The service caches these in-process and refreshes in the background;
-- changing app name or device limits later is an UPDATE, not a deploy.
CREATE TABLE app_settings (
    key        TEXT PRIMARY KEY,
    value      JSONB       NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO app_settings (key, value) VALUES
    ('app.name',                     '"Xani"'),
    ('auth.max_accounts_per_device', '3'),
    ('auth.signup_enabled',          'true'),
    ('auth.google_enabled',          'true'),
    ('auth.google_client_ids',       '[]')
ON CONFLICT (key) DO NOTHING;

-- +goose Down
DROP TABLE IF EXISTS app_settings;
DROP TABLE IF EXISTS auth_attempts;
DROP TABLE IF EXISTS refresh_tokens;
DROP TABLE IF EXISTS bans;
DROP TABLE IF EXISTS user_devices;
DROP TABLE IF EXISTS devices;
DROP TABLE IF EXISTS oauth_identities;
DROP TABLE IF EXISTS credentials;
DROP TABLE IF EXISTS profiles;
DROP TABLE IF EXISTS users;

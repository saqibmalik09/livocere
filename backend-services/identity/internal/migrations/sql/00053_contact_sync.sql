CREATE TABLE IF NOT EXISTS contact_sync (

    user_id         BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,

    enabled         BOOLEAN NOT NULL DEFAULT FALSE,     -- find-friends consent
    gallery_allowed BOOLEAN NOT NULL DEFAULT FALSE,     -- OS gallery permission, reported
    contacts_count  INTEGER NOT NULL DEFAULT 0,         -- raw numbers currently stored
    matched_count   INTEGER NOT NULL DEFAULT 0,         -- registered users matched

    enabled_at      TIMESTAMPTZ,
    last_synced_at  TIMESTAMPTZ,

    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Raw numbers from the user's address book.
-- No normalization, no hashing, no names.
CREATE TABLE IF NOT EXISTS contact_numbers (

    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    phone      TEXT   NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    PRIMARY KEY (user_id, phone)
);

-- Reverse lookup for matching:
-- "which registered users have this exact raw number?"
CREATE INDEX IF NOT EXISTS idx_contact_numbers_phone
    ON contact_numbers (phone);

-- Each registered user's own raw phone number.
-- It is stored exactly as it exists on the user account.
CREATE TABLE IF NOT EXISTS user_phone_number (

    user_id    BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    phone      TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_user_phone_number_phone
    ON user_phone_number (phone);

-- Who may see the find-friends dashboard (status + counts only, never
-- contacts). A normal permission, so administrator can delegate it.
INSERT INTO permissions (id, slug, name, category, is_system) VALUES
    (157, 'contacts.view_sync', 'See contact-sync status', 'admin', TRUE)
ON CONFLICT (id) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT r.id, p.id, 4
FROM permissions p, (VALUES (9), (10)) AS r(id)
WHERE p.slug = 'contacts.view_sync'
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down

DELETE FROM user_permissions WHERE permission_id = 157;

DELETE FROM role_permissions WHERE permission_id = 157;

DELETE FROM permissions WHERE id = 157;

DROP TABLE IF EXISTS user_phone_number;

DROP TABLE IF EXISTS contact_numbers;

DROP TABLE IF EXISTS contact_sync;
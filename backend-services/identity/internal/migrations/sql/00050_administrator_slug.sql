-- +goose Up
-- Platform owner role is "administrator" only — no reserved "superadmin" alias,
-- so a separate custom "Super Admin" role can use that slug if needed.

UPDATE roles
SET slug = 'administrator',
    name = 'Administrator',
    title = 'Administrator',
    updated_at = now()
WHERE id = 10 AND slug IN ('superadmin', 'administrator');

UPDATE role_aliases SET is_primary = FALSE WHERE role_id = 10;

INSERT INTO role_aliases (slug, role_id, is_primary)
VALUES ('administrator', 10, TRUE)
ON CONFLICT (slug) DO UPDATE
SET role_id = EXCLUDED.role_id, is_primary = TRUE;

-- Free the old slug so it is not tied to Administrator.
DELETE FROM role_aliases WHERE slug = 'superadmin' AND role_id = 10;

-- +goose Down
UPDATE roles
SET slug = 'superadmin',
    updated_at = now()
WHERE id = 10 AND slug = 'administrator';

UPDATE role_aliases SET is_primary = FALSE WHERE role_id = 10;

INSERT INTO role_aliases (slug, role_id, is_primary)
VALUES ('superadmin', 10, TRUE)
ON CONFLICT (slug) DO UPDATE
SET role_id = EXCLUDED.role_id, is_primary = TRUE;

DELETE FROM role_aliases WHERE slug = 'administrator' AND role_id = 10;

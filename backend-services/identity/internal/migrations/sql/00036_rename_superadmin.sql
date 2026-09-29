-- +goose Up
-- Rename the seeded platform role for console display.
UPDATE roles SET name = 'Administrator' WHERE slug = 'superadmin' AND name <> 'Administrator';
UPDATE profiles SET full_name = 'Administrator'
 WHERE user_id = (SELECT id FROM users WHERE username = 'superadmin' LIMIT 1)
   AND full_name IN ('Super Administrator', 'Super Admin');

-- +goose Down
UPDATE roles SET name = 'Super Admin' WHERE slug = 'superadmin' AND name = 'Administrator';

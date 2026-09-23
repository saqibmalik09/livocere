-- +goose Up
-- FCM service-account JSON lives in app_settings so ops can rotate from the
-- dashboard / admin API without scp'ing a file onto the box. Value shape:
--   • single Firebase SA object ({"type":"service_account",...}), or
--   • {"default":"id","accounts":[{"id":"...","service_account":{...}}]}
-- null means "not configured yet".

INSERT INTO app_settings (key, value) VALUES
    ('push.fcm_credentials', 'null')
ON CONFLICT (key) DO NOTHING;

-- +goose Down
DELETE FROM app_settings WHERE key = 'push.fcm_credentials';

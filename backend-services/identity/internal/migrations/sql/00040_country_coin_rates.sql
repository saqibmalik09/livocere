-- +goose Up
-- Per-country USD → coins price. The client never invents this: the console
-- sets “$1 = N coins” (and any other dollar amount) per country. One row
-- per country; expiry is not a thing here — edit or delete the rate.

CREATE TABLE IF NOT EXISTS country_coin_rates (
    country_id SMALLINT    PRIMARY KEY REFERENCES countries (id) ON DELETE CASCADE,
    usd_cents  BIGINT      NOT NULL,
    coins      BIGINT      NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (usd_cents > 0 AND usd_cents <= 1000000000),
    CHECK (coins > 0 AND coins <= 1000000000000)
);
CREATE INDEX IF NOT EXISTS country_coin_rates_updated ON country_coin_rates (updated_at DESC);

INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 79, 'finance.manage_coin_rates', 'Country dollar to coin rates', 'finance', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'finance.manage_coin_rates');

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM permissions p, (VALUES (9), (10)) AS r(id)
WHERE p.slug = 'finance.manage_coin_rates'
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM role_permissions WHERE permission_id = (SELECT id FROM permissions WHERE slug = 'finance.manage_coin_rates');
DELETE FROM permissions WHERE slug = 'finance.manage_coin_rates';
DROP TABLE IF EXISTS country_coin_rates;

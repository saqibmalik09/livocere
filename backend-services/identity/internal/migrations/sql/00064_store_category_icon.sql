-- +goose Up
-- Store categories carry an icon name so the profile shelf can draw a
-- distinct glyph per category (frame · badge · entrance · vip · bubble ·
-- crown · star · gift · diamond · bag). Empty = derive from the dominant item
-- kind inside the category.
ALTER TABLE store_categories ADD COLUMN IF NOT EXISTS icon TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE store_categories DROP COLUMN IF EXISTS icon;

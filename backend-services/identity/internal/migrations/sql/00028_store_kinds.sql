-- +goose Up
-- The store sells more than frames: badges (worn next to the name) and
-- entrance effects (played to the room when the owner walks in). One item of
-- EACH kind can be active at a time — a frame and a badge and an entrance
-- together, but never two badges — so the one-active rule moves from
-- (user_id) to (user_id, kind). The ownership row remembers its kind so the
-- people queries that decorate every list never add a join for it.
ALTER TABLE user_frames ADD COLUMN kind TEXT NOT NULL DEFAULT 'frame';
UPDATE user_frames f SET kind = i.kind
FROM store_items i WHERE i.id = f.item_id AND f.kind <> i.kind;

DROP INDEX IF EXISTS user_frames_one_active;
CREATE UNIQUE INDEX user_frames_one_active ON user_frames (user_id, kind) WHERE active;

-- The app's shop lists per kind; give that read its own path.
CREATE INDEX store_items_by_kind ON store_items (kind, status, sort_order, id);

-- +goose Down
DROP INDEX IF EXISTS store_items_by_kind;
DROP INDEX IF EXISTS user_frames_one_active;
CREATE UNIQUE INDEX user_frames_one_active ON user_frames (user_id) WHERE active;
ALTER TABLE user_frames DROP COLUMN IF EXISTS kind;

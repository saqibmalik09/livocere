-- +goose Up
-- An admin can pin an open broadcast so it surfaces first in the live
-- directory (app discovery) and in the console listing. The flag lives on the
-- room and survives a restart so a pin is not lost on deploy; it clears on its
-- own when the broadcast ends (the row is finalised with ended_at). Ordering
-- is an in-memory sort over the warm open-room set, not a SQL ORDER BY, so no
-- index is needed: the column is read only by the boot-time OpenLiveRooms scan.
ALTER TABLE live_rooms ADD COLUMN IF NOT EXISTS pinned BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE live_rooms DROP COLUMN IF EXISTS pinned;

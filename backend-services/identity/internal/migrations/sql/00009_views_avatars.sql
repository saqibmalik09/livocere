-- +goose Up
-- ─── watched views ───────────────────────────────────────────────────────────
-- A view is "this account watched enough of this post to count", recorded once
-- per (post, viewer) for life. The row is the truth and the reason the counter
-- cannot be farmed: replaying the same clip, or re-opening the app, hits the
-- primary key and changes nothing.
--
-- No index beyond the primary key: the only questions asked are "has this
-- viewer counted for this post" (the PK) and "how many" (the counter on the
-- post row). Nothing reads this table by viewer, so nothing needs that index.
CREATE TABLE IF NOT EXISTS post_views (
    post_id    BIGINT      NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (post_id, user_id)
);

-- ─── avatars ─────────────────────────────────────────────────────────────────
-- avatar_rev is a per-account counter that names the storage folder for the
-- current picture (av/<user>/<rev>/). A new upload is a new folder, so the key
-- changes with the image: the CDN and every device cache are correct with no
-- purge and no cache-busting query string, and the previous folder can be
-- deleted once the row points at the new one.
ALTER TABLE profiles
    ADD COLUMN IF NOT EXISTS avatar_rev INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE profiles DROP COLUMN IF EXISTS avatar_rev;
DROP TABLE IF EXISTS post_views;

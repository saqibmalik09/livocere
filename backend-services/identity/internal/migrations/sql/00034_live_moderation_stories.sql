-- +goose Up
-- Live-room moderation, stories, and the activity lane.
--
-- live_moderators: people a host trusts to keep their room in order, for a
-- while (1 / 7 / 30 days or a custom span). A moderator follows the host
-- across broadcasts, so this is keyed by host, not by room.
--
-- live_bans: "cannot join this host's live until …". Written by the host or
-- a moderator (mute is in-memory per room; a ban outlives the room so a
-- kicked viewer cannot walk back in through the next broadcast).
--
-- stories: a picture, clip or text card that lives 24 hours. audience is
-- 1 public · 2 friends (the poster follows the viewer) · 3 only me. Rows
-- are kept past expiry for a day (the viewer list of a just-expired story
-- is still asked for) and then swept.
--
-- story_views: one row per viewer per story; the poster's "seen by" list.
--
-- activities: the person's own lane of things that happened to them
-- ("x viewed your story"). kind is a short slug; ref_id names the thing.

CREATE TABLE IF NOT EXISTS live_moderators (
    host_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (host_id, user_id)
);

CREATE TABLE IF NOT EXISTS live_bans (
    host_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    until_at   TIMESTAMPTZ NOT NULL,
    by_user_id BIGINT      NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (host_id, user_id)
);

CREATE TABLE IF NOT EXISTS stories (
    id         BIGINT      PRIMARY KEY,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind       SMALLINT    NOT NULL,             -- 1 image · 2 video · 3 text
    media_key  TEXT        NOT NULL DEFAULT '',
    text       TEXT        NOT NULL DEFAULT '',
    bg         TEXT        NOT NULL DEFAULT '',  -- text card tint, "#rrggbb"
    audience   SMALLINT    NOT NULL DEFAULT 1,   -- 1 public · 2 friends · 3 only me
    view_count INTEGER     NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    deleted_at TIMESTAMPTZ,
    CHECK (kind IN (1, 2, 3)),
    CHECK (audience IN (1, 2, 3))
);
CREATE INDEX IF NOT EXISTS stories_live ON stories (user_id, expires_at, id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS stories_sweep ON stories (expires_at);

CREATE TABLE IF NOT EXISTS story_views (
    story_id  BIGINT      NOT NULL REFERENCES stories (id) ON DELETE CASCADE,
    viewer_id BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    viewed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (story_id, viewer_id)
);

CREATE TABLE IF NOT EXISTS activities (
    id         BIGINT      PRIMARY KEY,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind       TEXT        NOT NULL,
    actor_id   BIGINT      NOT NULL,
    ref_id     BIGINT      NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS activities_by_user ON activities (user_id, id DESC);
-- One "x viewed your story" per viewer per story, however many times they replay it.
CREATE UNIQUE INDEX IF NOT EXISTS activities_once ON activities (user_id, kind, actor_id, ref_id);

-- +goose Down
DROP TABLE IF EXISTS activities;
DROP TABLE IF EXISTS story_views;
DROP TABLE IF EXISTS stories;
DROP TABLE IF EXISTS live_bans;
DROP TABLE IF EXISTS live_moderators;

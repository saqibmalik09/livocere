-- +goose Up
-- ─── Media pipeline ──────────────────────────────────────────────────────────
-- Bytes never live in Postgres. Every table below stores a *relative* storage
-- key (e.g. "m/2026/09/1234/720p.mp4"); the public host/CDN prefix comes from
-- config so the same rows serve from a droplet today and a CDN tomorrow, and a
-- bucket move is a config change, not a data migration.
--
-- Flow:  media_uploads (resumable session) ─complete─▶ media_assets + posts
--        + media_jobs (outbox, same tx) ─worker─▶ media_renditions, asset ready

-- ─── media_uploads: one resumable upload session ─────────────────────────────
-- `idem` is the client's key for the session so an app that is killed and
-- relaunched re-attaches to the same session instead of starting over.
CREATE TABLE IF NOT EXISTS media_uploads (
    id          BIGINT PRIMARY KEY,
    user_id     BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    idem        TEXT        NOT NULL,
    kind        SMALLINT    NOT NULL,             -- 1 video · 2 image
    mime        TEXT        NOT NULL,
    size        BIGINT      NOT NULL CHECK (size > 0),
    chunk_size  INTEGER     NOT NULL CHECK (chunk_size > 0),
    parts       INTEGER     NOT NULL CHECK (parts > 0),
    received    INTEGER     NOT NULL DEFAULT 0,
    state       SMALLINT    NOT NULL DEFAULT 1,   -- 1 open · 2 completing · 3 done · 4 aborted
    asset_id    BIGINT,                           -- set on complete
    width       INTEGER     NOT NULL DEFAULT 0,
    height      INTEGER     NOT NULL DEFAULT 0,
    duration_ms INTEGER     NOT NULL DEFAULT 0,
    captured_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at  TIMESTAMPTZ NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS media_uploads_idem_uidx ON media_uploads (user_id, idem);
-- Sweeper: abandoned sessions by expiry.
CREATE INDEX IF NOT EXISTS media_uploads_expiry_idx ON media_uploads (expires_at) WHERE state IN (1, 2);

-- ─── media_upload_parts: which chunks have landed ────────────────────────────
-- Primary key on (upload_id, n) is the resume bitmap and the idempotency guard:
-- re-sending a part the server already has is a no-op.
CREATE TABLE IF NOT EXISTS media_upload_parts (
    upload_id   BIGINT   NOT NULL REFERENCES media_uploads (id) ON DELETE CASCADE,
    n           INTEGER  NOT NULL,
    size        INTEGER  NOT NULL,
    sha256      BYTEA    NOT NULL,
    PRIMARY KEY (upload_id, n)
);

-- ─── media_assets: one original, its probe result and processing state ───────
CREATE TABLE IF NOT EXISTS media_assets (
    id           BIGINT PRIMARY KEY,
    owner_id     BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind         SMALLINT    NOT NULL,            -- 1 video · 2 image
    state        SMALLINT    NOT NULL DEFAULT 1,  -- 1 pending · 2 processing · 3 ready · 4 failed
    source_key   TEXT        NOT NULL,            -- relative key of the assembled original
    source_bytes BIGINT      NOT NULL,
    mime         TEXT        NOT NULL,
    width        INTEGER     NOT NULL DEFAULT 0,
    height       INTEGER     NOT NULL DEFAULT 0,
    duration_ms  INTEGER     NOT NULL DEFAULT 0,
    sha256       BYTEA,
    captured_at  TIMESTAMPTZ,
    attempts     INTEGER     NOT NULL DEFAULT 0,
    error        TEXT        NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    ready_at     TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS media_assets_owner_idx ON media_assets (owner_id, id DESC);

-- ─── media_renditions: every file the pipeline produced for an asset ─────────
-- name: video "1080p" "720p" "480p" "360p" "240p" "144p" "audio" "preview"
--       "poster" "thumb"; image "full" "md" "thumb".
CREATE TABLE IF NOT EXISTS media_renditions (
    asset_id   BIGINT   NOT NULL REFERENCES media_assets (id) ON DELETE CASCADE,
    name       TEXT     NOT NULL,
    key        TEXT     NOT NULL,                 -- relative storage key
    mime       TEXT     NOT NULL,
    width      INTEGER  NOT NULL DEFAULT 0,
    height     INTEGER  NOT NULL DEFAULT 0,
    bytes      BIGINT   NOT NULL DEFAULT 0,
    bitrate    INTEGER  NOT NULL DEFAULT 0,       -- kbit/s, 0 for stills
    PRIMARY KEY (asset_id, name)
);

-- ─── posts: what a user published ────────────────────────────────────────────
-- A post exists from the moment the upload completes, in `processing`, so the
-- app can show "Posting…" and the profile grid can reserve the slot. The worker
-- flips it to `live` when the ladder is ready. Feed fan-out reads from here.
CREATE TABLE IF NOT EXISTS posts (
    id             BIGINT PRIMARY KEY,
    author_id      BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind           SMALLINT    NOT NULL,          -- 1 video · 2 photo · 3 text
    asset_id       BIGINT      REFERENCES media_assets (id) ON DELETE SET NULL,
    caption        TEXT        NOT NULL DEFAULT '',
    visibility     SMALLINT    NOT NULL DEFAULT 1, -- 1 public · 2 friends · 3 private
    allow_comments BOOLEAN     NOT NULL DEFAULT true,
    allow_duet     BOOLEAN     NOT NULL DEFAULT true,
    state          SMALLINT    NOT NULL DEFAULT 1, -- 1 processing · 2 live · 3 failed · 4 hidden · 5 removed
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at   TIMESTAMPTZ
);
-- Profile grid: newest first per author, keyset on id.
CREATE INDEX IF NOT EXISTS posts_author_idx ON posts (author_id, id DESC);

-- ─── media_jobs: transactional outbox for processing work ────────────────────
-- Inserted in the same transaction as the asset and post; claimed by workers
-- with FOR UPDATE SKIP LOCKED. A crash between claim and finish leaves a stale
-- lock the sweeper releases, so no upload is ever lost or processed twice.
CREATE TABLE IF NOT EXISTS media_jobs (
    id          BIGINT PRIMARY KEY,
    asset_id    BIGINT      NOT NULL REFERENCES media_assets (id) ON DELETE CASCADE,
    post_id     BIGINT      REFERENCES posts (id) ON DELETE CASCADE,
    kind        SMALLINT    NOT NULL,            -- 1 transcode_video · 2 process_image
    state       SMALLINT    NOT NULL DEFAULT 1,  -- 1 queued · 2 running · 3 done · 4 failed
    attempts    INTEGER     NOT NULL DEFAULT 0,
    run_after   TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_by   TEXT        NOT NULL DEFAULT '',
    locked_at   TIMESTAMPTZ,
    error       TEXT        NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS media_jobs_claim_idx ON media_jobs (run_after, id) WHERE state IN (1, 2);
CREATE UNIQUE INDEX IF NOT EXISTS media_jobs_asset_uidx ON media_jobs (asset_id);

-- +goose Down
DROP TABLE IF EXISTS media_jobs;
DROP TABLE IF EXISTS posts;
DROP TABLE IF EXISTS media_renditions;
DROP TABLE IF EXISTS media_assets;
DROP TABLE IF EXISTS media_upload_parts;
DROP TABLE IF EXISTS media_uploads;

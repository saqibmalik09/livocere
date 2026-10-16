-- +goose Up
-- Face verification: one canonical face identity per account, embeddings in
-- pgvector (cosine HNSW), an append-only attempt log, and server-issued
-- single-use liveness challenges. Images live in the object store under the
-- private o/ prefix; rows hold keys only.
--
-- Requires the pgvector extension package on the database host
-- (Ubuntu 24.04: apt-get install postgresql-16-pgvector).
-- update-server.sh / deploy-server.sh create the extension as the postgres
-- OS user BEFORE this migration (noble does not trust CREATE EXTENSION for
-- the app role). IF NOT EXISTS is then a no-op here.
CREATE EXTENSION IF NOT EXISTS vector;

-- One row per account. status: 1 pending (processing / awaiting review),
-- 2 verified, 3 review (ambiguous match — a human decides), 4 duplicate
-- (over the per-face account cap — anomaly), 5 rejected.
CREATE TABLE face_identities (
    id            BIGINT PRIMARY KEY,
    user_id       BIGINT NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    embedding     vector(512) NOT NULL,
    -- Embeddings from different models are incompatible. The version makes a
    -- future model swap a re-embed job instead of silent mismatching.
    model_version TEXT        NOT NULL,
    image_key     TEXT        NOT NULL,
    thumb_key     TEXT        NOT NULL DEFAULT '',
    status        SMALLINT    NOT NULL DEFAULT 1,
    quality       REAL        NOT NULL DEFAULT 0,
    -- Top-k nearest neighbours at decision time: [{user_id, score}] for the
    -- reviewer; empty array when the face was clearly new.
    matches       JSONB       NOT NULL DEFAULT '[]',
    device_id     BIGINT      NOT NULL DEFAULT 0,
    verified_by   BIGINT      NOT NULL DEFAULT 0, -- 0 = automatic
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- Approximate cosine search over everyone. m/ef defaults hold millions of
-- rows at single-digit-ms lookups on this droplet class.
CREATE INDEX face_identities_embedding ON face_identities
    USING hnsw (embedding vector_cosine_ops);
CREATE INDEX face_identities_by_status ON face_identities (status, id DESC);

-- Append-only log: every capture, pass or fail, with the scores that decided
-- it. Admin lists page by id DESC; per-user history by (user_id, id DESC).
CREATE TABLE face_attempts (
    id              BIGINT PRIMARY KEY,
    user_id         BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    -- ok | duplicate | review | spoof | challenge_failed | no_face |
    -- multi_face | low_quality | mismatch | error
    outcome         TEXT        NOT NULL DEFAULT '',
    score           REAL        NOT NULL DEFAULT 0, -- best neighbour similarity
    matches         JSONB       NOT NULL DEFAULT '[]',
    model_version   TEXT        NOT NULL DEFAULT '',
    image_key       TEXT        NOT NULL DEFAULT '',
    thumb_key       TEXT        NOT NULL DEFAULT '',
    reason          TEXT        NOT NULL DEFAULT '', -- short operator-readable detail
    device_id       BIGINT      NOT NULL DEFAULT 0,
    idempotency_key TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX face_attempts_idem ON face_attempts (user_id, idempotency_key)
    WHERE idempotency_key IS NOT NULL;
CREATE INDEX face_attempts_by_user ON face_attempts (user_id, id DESC);
CREATE INDEX face_attempts_recent  ON face_attempts (id DESC);
CREATE INDEX face_attempts_rate    ON face_attempts (user_id, created_at DESC);

-- Server-issued liveness challenges: short-lived, single-use. The client's
-- on-screen guidance is UX; only this row makes a capture acceptable.
CREATE TABLE face_challenges (
    id          BIGINT PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    sequence    JSONB       NOT NULL, -- e.g. ["turn_left"]
    expires_at  TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX face_challenges_by_user ON face_challenges (user_id, id DESC);

-- Reviewing faces (list, inspect images, approve/reject) is its own
-- permission, granted to the same roles that approve requests by default.
INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 183, 'faces.review', 'Review face verifications (view images, approve, reject)', 'requests', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'faces.review');

INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT r.id, p.id, 4
FROM permissions p, (VALUES (9), (10)) AS r(id)
WHERE p.slug = 'faces.review'
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- +goose Down
DELETE FROM role_permissions WHERE permission_id = 183;
DELETE FROM permissions WHERE id = 183;
DROP TABLE IF EXISTS face_challenges;
DROP TABLE IF EXISTS face_attempts;
DROP TABLE IF EXISTS face_identities;

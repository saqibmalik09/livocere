-- +goose Up
-- Console push campaigns: one job, many recipients. Sending is a background
-- worker (never on the HTTP thread). Recipients are keyset-paged in the UI.

CREATE TABLE IF NOT EXISTS admin_push_jobs (
    id          BIGINT      PRIMARY KEY,
    created_by  BIGINT      NOT NULL REFERENCES users (id),
    title       TEXT        NOT NULL,
    body        TEXT        NOT NULL,
    audience    TEXT        NOT NULL, -- all | users | roles
    status      SMALLINT    NOT NULL DEFAULT 1, -- 1 queued · 2 sending · 3 done · 4 failed
    total       INTEGER     NOT NULL DEFAULT 0,
    sent        INTEGER     NOT NULL DEFAULT 0,
    failed      INTEGER     NOT NULL DEFAULT 0,
    skipped     INTEGER     NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at  TIMESTAMPTZ,
    finished_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS admin_push_jobs_created ON admin_push_jobs (id DESC);

CREATE TABLE IF NOT EXISTS admin_push_recipients (
    job_id     BIGINT      NOT NULL REFERENCES admin_push_jobs (id) ON DELETE CASCADE,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    username   TEXT        NOT NULL DEFAULT '',
    full_name  TEXT        NOT NULL DEFAULT '',
    avatar_url TEXT        NOT NULL DEFAULT '',
    status     SMALLINT    NOT NULL DEFAULT 0, -- 0 pending · 1 sent · 2 failed · 3 skipped
    PRIMARY KEY (job_id, user_id)
);
CREATE INDEX IF NOT EXISTS admin_push_recipients_job_status
    ON admin_push_recipients (job_id, status, user_id);

INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 78, 'admin.send_push', 'Send push notifications', 'admin', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'admin.send_push');

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM permissions p, (VALUES (9), (10)) AS r(id)
WHERE p.slug = 'admin.send_push'
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM role_permissions WHERE permission_id = (SELECT id FROM permissions WHERE slug = 'admin.send_push');
DELETE FROM permissions WHERE slug = 'admin.send_push';
DROP TABLE IF EXISTS admin_push_recipients;
DROP TABLE IF EXISTS admin_push_jobs;

-- +goose Up
-- Help Centre: CMS articles (like/dislike) + support tickets (report a problem + replies).

CREATE TABLE IF NOT EXISTS help_articles (
    id          BIGINT PRIMARY KEY,
    title       TEXT        NOT NULL,
    body        TEXT        NOT NULL DEFAULT '',
    status      SMALLINT    NOT NULL DEFAULT 1, -- 0 inactive, 1 published
    sort_order  INT         NOT NULL DEFAULT 0,
    like_count  INT         NOT NULL DEFAULT 0,
    dislike_count INT       NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (char_length(title) BETWEEN 1 AND 200),
    CHECK (char_length(body) <= 100000),
    CHECK (status IN (0, 1)),
    CHECK (like_count >= 0 AND dislike_count >= 0)
);
CREATE INDEX IF NOT EXISTS help_articles_list ON help_articles (status, sort_order, id);

-- One vote per user per article: 1 = like, -1 = dislike.
CREATE TABLE IF NOT EXISTS help_article_votes (
    article_id BIGINT      NOT NULL REFERENCES help_articles (id) ON DELETE CASCADE,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    vote       SMALLINT    NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (article_id, user_id),
    CHECK (vote IN (-1, 1))
);

-- Support tickets from "Report a problem".
CREATE TABLE IF NOT EXISTS support_tickets (
    id               BIGINT PRIMARY KEY,
    user_id          BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    subject          TEXT        NOT NULL,
    body             TEXT        NOT NULL,
    status           TEXT        NOT NULL DEFAULT 'pending', -- pending | ongoing | completed
    attachment_keys  TEXT[]      NOT NULL DEFAULT '{}',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (char_length(subject) BETWEEN 1 AND 200),
    CHECK (char_length(body) BETWEEN 1 AND 5000),
    CHECK (status IN ('pending', 'ongoing', 'completed')),
    CHECK (cardinality(attachment_keys) <= 3)
);
CREATE INDEX IF NOT EXISTS support_tickets_user ON support_tickets (user_id, updated_at DESC);
CREATE INDEX IF NOT EXISTS support_tickets_admin ON support_tickets (status, updated_at DESC);

CREATE TABLE IF NOT EXISTS support_ticket_replies (
    id         BIGINT PRIMARY KEY,
    ticket_id  BIGINT      NOT NULL REFERENCES support_tickets (id) ON DELETE CASCADE,
    author_id  BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    body       TEXT        NOT NULL,
    is_staff   BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (char_length(body) BETWEEN 1 AND 5000)
);
CREATE INDEX IF NOT EXISTS support_ticket_replies_ticket ON support_ticket_replies (ticket_id, id);

INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 80, 'admin.manage_help', 'Manage help centre', 'admin', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'admin.manage_help');

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM permissions p, (VALUES (9), (10)) AS r(id)
WHERE p.slug = 'admin.manage_help'
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM role_permissions WHERE permission_id = (SELECT id FROM permissions WHERE slug = 'admin.manage_help');
DELETE FROM permissions WHERE slug = 'admin.manage_help';
DROP TABLE IF EXISTS support_ticket_replies;
DROP TABLE IF EXISTS support_tickets;
DROP TABLE IF EXISTS help_article_votes;
DROP TABLE IF EXISTS help_articles;

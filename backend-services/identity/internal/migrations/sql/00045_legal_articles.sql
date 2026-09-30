-- +goose Up
-- Terms & Policies: CMS articles (same pattern as Help Centre topics).

CREATE TABLE IF NOT EXISTS legal_articles (
    id            BIGINT PRIMARY KEY,
    title         TEXT        NOT NULL,
    body          TEXT        NOT NULL DEFAULT '',
    status        SMALLINT    NOT NULL DEFAULT 1, -- 0 inactive, 1 published
    sort_order    INT         NOT NULL DEFAULT 0,
    like_count    INT         NOT NULL DEFAULT 0,
    dislike_count INT         NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (char_length(title) BETWEEN 1 AND 200),
    CHECK (char_length(body) <= 100000),
    CHECK (status IN (0, 1)),
    CHECK (like_count >= 0 AND dislike_count >= 0)
);
CREATE INDEX IF NOT EXISTS legal_articles_list ON legal_articles (status, sort_order, id);

CREATE TABLE IF NOT EXISTS legal_article_votes (
    article_id BIGINT      NOT NULL REFERENCES legal_articles (id) ON DELETE CASCADE,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    vote       SMALLINT    NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (article_id, user_id),
    CHECK (vote IN (-1, 1))
);

-- Reuse admin.manage_help under the Support parent in the dashboard.

-- +goose Down
DROP TABLE IF EXISTS legal_article_votes;
DROP TABLE IF EXISTS legal_articles;

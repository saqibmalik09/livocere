-- +goose Up
-- Role engine: immutable role identity, memberships as the organisational
-- unit (parent = another MEMBERSHIP, not a user), closure-table hierarchy for
-- O(page) downline reads, pending-by-default requests, delegations, and an
-- append-only audit trail.
--
-- Design rules kept from 00001/00002:
--   * every index backs a named query; no index on a column nothing filters by
--   * keyset pagination only (id DESC cursors) — never OFFSET
--   * role catalog stays small and cached in-process; memberships / paths /
--     requests are the hot tables and are read by PK or one composite index
--
-- The default role (id 1, 'user') is NOT materialised as a membership: two
-- billion rows saying "is a user" would be pure waste. It stays in user_roles
-- and authz treats it as always held. Every other role lives in memberships.

-- ─── roles: three identifiers ────────────────────────────────────────────────
--   uid   immutable, machine identity (never shown as the primary handle)
--   code  permanent, human readable, unique per deployment, never reused
--   slug  editable handle; renames keep old slugs resolving via role_aliases
ALTER TABLE roles
    ADD COLUMN IF NOT EXISTS uid                   UUID        NOT NULL DEFAULT gen_random_uuid(),
    ADD COLUMN IF NOT EXISTS code                  TEXT,
    ADD COLUMN IF NOT EXISTS title                 TEXT,
    ADD COLUMN IF NOT EXISTS description           TEXT        NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS status                SMALLINT    NOT NULL DEFAULT 2, -- 1 draft · 2 active · 3 suspended · 4 retired
    ADD COLUMN IF NOT EXISTS version               INT         NOT NULL DEFAULT 1,
    ADD COLUMN IF NOT EXISTS policy                JSONB       NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS allow_same_role_child BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS updated_at            TIMESTAMPTZ NOT NULL DEFAULT now();

CREATE SEQUENCE IF NOT EXISTS role_code_seq START 100;
UPDATE roles SET code = 'ROLE-' || lpad(nextval('role_code_seq')::text, 6, '0') WHERE code IS NULL;
UPDATE roles SET title = name WHERE title IS NULL;
ALTER TABLE roles ALTER COLUMN code  SET NOT NULL;
ALTER TABLE roles ALTER COLUMN title SET NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS roles_uid_key  ON roles (uid);
CREATE UNIQUE INDEX IF NOT EXISTS roles_code_key ON roles (code);

-- Role ids come from a sequence from now on: a retired role keeps its id, and
-- MAX(id)+1 can no longer hand a new role the identity of a deleted one.
CREATE SEQUENCE IF NOT EXISTS roles_id_seq AS SMALLINT MINVALUE 1 MAXVALUE 32000;
SELECT setval('roles_id_seq', GREATEST((SELECT COALESCE(MAX(id), 0) FROM roles), 10), true);

-- Aliases: the current slug plus every previous one. Lookups by any alias
-- resolve to the same role, so a rename never breaks a client or a link.
CREATE TABLE IF NOT EXISTS role_aliases (
    slug       TEXT     PRIMARY KEY,
    role_id    SMALLINT NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    is_primary BOOLEAN  NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS role_aliases_role ON role_aliases (role_id);
INSERT INTO role_aliases (slug, role_id, is_primary)
SELECT slug, id, TRUE FROM roles
ON CONFLICT (slug) DO NOTHING;

-- Versions: append-only snapshot per change, read on the role's History tab.
CREATE TABLE IF NOT EXISTS role_versions (
    role_id    SMALLINT NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    version    INT      NOT NULL,
    snapshot   JSONB    NOT NULL,
    changed_by BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (role_id, version)
);

-- Reach: how far a permission held through a role extends in the tree.
--   1 self · 2 direct downlines · 3 all descendants · 4 platform
-- Existing rows behaved platform-wide, so they are pinned to 4 — no behaviour
-- change for anyone already granted.
ALTER TABLE role_permissions ADD COLUMN IF NOT EXISTS reach SMALLINT NOT NULL DEFAULT 4;

-- ─── permission catalog: the engine's stable slugs ───────────────────────────
INSERT INTO permissions (id, slug, name, category, is_system) VALUES
    (100, 'roles.view',                 'View role definitions',               'roles', TRUE),
    (101, 'roles.create',               'Create roles',                        'roles', TRUE),
    (102, 'roles.update',               'Edit role title, slug and policy',    'roles', TRUE),
    (103, 'roles.manage_permissions',   'Set role permissions and reach',      'roles', TRUE),
    (104, 'roles.manage_hierarchy',     'Set which roles report to which',     'roles', TRUE),
    (105, 'roles.manage_recruitment',   'Set how a role is applied for',       'roles', TRUE),
    (106, 'roles.suspend',              'Suspend / reactivate a role',         'roles', TRUE),
    (107, 'roles.retire',               'Retire a role',                       'roles', TRUE),
    (110, 'memberships.view',           'View memberships',                    'memberships', TRUE),
    (111, 'memberships.create',         'Assign a role (creates a request)',   'memberships', TRUE),
    (112, 'memberships.transfer',       'Move a member to another upline',     'memberships', TRUE),
    (113, 'memberships.revoke',         'Remove a member from a role',         'memberships', TRUE),
    (114, 'memberships.suspend',        'Suspend / reactivate a membership',   'memberships', TRUE),
    (115, 'memberships.block',          'Block / unblock a member',            'memberships', TRUE),
    (116, 'memberships.delegate',       'Delegate own permissions downward',   'memberships', TRUE),
    (120, 'hierarchy.view_direct',      'See direct downlines',                'hierarchy', TRUE),
    (121, 'hierarchy.view_descendants', 'See the whole downline tree',         'hierarchy', TRUE),
    (122, 'hierarchy.view_upline',      'See upline chain',                    'hierarchy', TRUE),
    (130, 'requests.view',              'See role requests',                   'requests', TRUE),
    (131, 'requests.approve',           'Approve or reject role requests',     'requests', TRUE),
    (132, 'requests.cancel_any',        'Cancel anyone''s pending request',    'requests', TRUE),
    (140, 'audit.view',                 'Read the role audit trail',           'audit', TRUE)
ON CONFLICT (id) DO NOTHING;

-- Admin (9) and Administrator (10) get the whole engine at platform reach.
INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT r.id, p.id, 4 FROM roles r CROSS JOIN permissions p
WHERE r.id IN (9, 10) AND p.id BETWEEN 100 AND 140
ON CONFLICT (role_id, permission_id) DO UPDATE SET reach = 4;

-- Agency (4) and Agency Admin (5) manage their own tree; Country Head (7) sees
-- everything beneath and approves.
INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT r.id, p.id, 3 FROM roles r CROSS JOIN permissions p
WHERE r.id IN (4, 5, 7) AND p.slug IN
    ('memberships.view', 'memberships.create', 'memberships.transfer', 'memberships.revoke',
     'memberships.suspend', 'memberships.block', 'hierarchy.view_direct', 'hierarchy.view_descendants',
     'hierarchy.view_upline', 'requests.view', 'requests.approve', 'roles.view')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- Host (2) sees its own upline and can apply / see own requests (self reach).
INSERT INTO role_permissions (role_id, permission_id, reach)
SELECT 2, p.id, 1 FROM permissions p WHERE p.slug IN ('hierarchy.view_upline', 'roles.view')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- Default per-role policy. Roles with an upline are approved by the parent
-- chain; top-level roles by the platform. Requests expire after 14 days.
UPDATE roles SET policy = jsonb_build_object(
    'approval',    jsonb_build_object('mode', CASE WHEN parent_role_id IS NULL THEN 'platform' ELSE 'parent' END, 'ttl_hours', 336),
    'recruitment', jsonb_build_object('self_apply', id IN (2, 4), 'referral_apply', TRUE)
) WHERE policy = '{}'::jsonb;

-- ─── memberships: one row per (person, role, placement in the tree) ──────────
CREATE TABLE IF NOT EXISTS memberships (
    id           BIGINT   PRIMARY KEY,
    code         TEXT     NOT NULL,
    user_id      BIGINT   NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role_id      SMALLINT NOT NULL REFERENCES roles (id),
    parent_id    BIGINT   REFERENCES memberships (id),
    root_id      BIGINT   NOT NULL,
    depth        SMALLINT NOT NULL DEFAULT 0,
    scope_type   SMALLINT NOT NULL DEFAULT 1,
    scope_id     BIGINT   NOT NULL DEFAULT 0,
    status       SMALLINT NOT NULL DEFAULT 2, -- 2 active · 3 suspended · 4 revoked · 5 blocked
    request_id   BIGINT,
    approved_by  BIGINT,
    approved_at  TIMESTAMPTZ,
    ended_at     TIMESTAMPTZ,
    ended_reason TEXT     NOT NULL DEFAULT '',
    version      INT      NOT NULL DEFAULT 1,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE SEQUENCE IF NOT EXISTS membership_code_seq START 1000;
CREATE UNIQUE INDEX IF NOT EXISTS memberships_code_key ON memberships (code);
-- One live membership per (person, role, scope). Ended rows keep history.
CREATE UNIQUE INDEX IF NOT EXISTS memberships_live_key
    ON memberships (user_id, role_id, scope_type, scope_id) WHERE status IN (2, 3);
-- "what does this person hold" (authz resolve) and "who is under X" (tree).
CREATE INDEX IF NOT EXISTS memberships_by_user   ON memberships (user_id, status);
CREATE INDEX IF NOT EXISTS memberships_by_parent ON memberships (parent_id, status, id DESC);
CREATE INDEX IF NOT EXISTS memberships_by_role   ON memberships (role_id, status, id DESC);

-- Closure table: every (ancestor, descendant) pair incl. self (depth 0).
-- Downline pages are `WHERE ancestor_id = $1 AND descendant_id < $cursor
-- ORDER BY descendant_id DESC LIMIT n` — a single PK range scan regardless of
-- tree size. Upline chain is the (descendant_id) index.
CREATE TABLE IF NOT EXISTS membership_paths (
    ancestor_id   BIGINT   NOT NULL,
    descendant_id BIGINT   NOT NULL,
    depth         SMALLINT NOT NULL,
    PRIMARY KEY (ancestor_id, descendant_id)
);
CREATE INDEX IF NOT EXISTS membership_paths_by_descendant ON membership_paths (descendant_id, depth);

-- Referral codes belong to a membership now (one code per placement).
ALTER TABLE referral_codes ADD COLUMN IF NOT EXISTS membership_id BIGINT;
CREATE INDEX IF NOT EXISTS referral_codes_by_membership ON referral_codes (membership_id) WHERE membership_id IS NOT NULL;

-- ─── requests: every role change starts here, Pending by default ─────────────
CREATE TABLE IF NOT EXISTS role_requests (
    id              BIGINT   PRIMARY KEY,
    code            TEXT     NOT NULL,
    kind            SMALLINT NOT NULL, -- 1 assign · 2 apply · 3 transfer · 4 revoke · 5 reactivate
    status          SMALLINT NOT NULL DEFAULT 2, -- 1 draft · 2 pending · 3 approved · 4 rejected · 5 cancelled · 6 expired
    subject_user_id BIGINT   NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role_id         SMALLINT NOT NULL REFERENCES roles (id),
    membership_id   BIGINT,   -- transfer / revoke / reactivate: the membership acted on
    parent_id       BIGINT,   -- assign / apply: requested upline · transfer: destination upline
    children_only   BOOLEAN  NOT NULL DEFAULT FALSE, -- transfer: move the member's children, not the member
    disposition     SMALLINT NOT NULL DEFAULT 1, -- revoke: 1 keep children · 2 reparent to grandparent · 3 suspend children
    scope_type      SMALLINT NOT NULL DEFAULT 1,
    scope_id        BIGINT   NOT NULL DEFAULT 0,
    referral_code_id BIGINT,
    note            TEXT     NOT NULL DEFAULT '',
    reason          TEXT     NOT NULL DEFAULT '',
    requested_by    BIGINT   NOT NULL,
    decided_by      BIGINT,
    decided_at      TIMESTAMPTZ,
    expires_at      TIMESTAMPTZ,
    idempotency_key TEXT,
    version         INT      NOT NULL DEFAULT 1,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE SEQUENCE IF NOT EXISTS role_request_code_seq START 1000;
CREATE UNIQUE INDEX IF NOT EXISTS role_requests_code_key ON role_requests (code);
CREATE UNIQUE INDEX IF NOT EXISTS role_requests_idem_key ON role_requests (idempotency_key) WHERE idempotency_key IS NOT NULL;
-- One open assign/apply per (person, role): the second click is a no-op.
CREATE UNIQUE INDEX IF NOT EXISTS role_requests_open_key
    ON role_requests (subject_user_id, role_id) WHERE status = 2 AND kind IN (1, 2);
-- Approver inbox: pending under a parent, newest first (joined to paths).
CREATE INDEX IF NOT EXISTS role_requests_inbox    ON role_requests (status, parent_id, id DESC);
CREATE INDEX IF NOT EXISTS role_requests_pending  ON role_requests (status, id DESC);
CREATE INDEX IF NOT EXISTS role_requests_subject  ON role_requests (subject_user_id, id DESC);
CREATE INDEX IF NOT EXISTS role_requests_by_actor ON role_requests (requested_by, id DESC);
CREATE INDEX IF NOT EXISTS role_requests_expiry   ON role_requests (expires_at) WHERE status = 2 AND expires_at IS NOT NULL;

-- ─── delegations: bounded, one hop, never re-delegable ───────────────────────
CREATE TABLE IF NOT EXISTS delegations (
    id                 BIGINT   PRIMARY KEY,
    from_membership_id BIGINT   NOT NULL REFERENCES memberships (id) ON DELETE CASCADE,
    to_membership_id   BIGINT   NOT NULL REFERENCES memberships (id) ON DELETE CASCADE,
    permission_ids     SMALLINT[] NOT NULL,
    reach              SMALLINT NOT NULL DEFAULT 1,
    expires_at         TIMESTAMPTZ,
    revoked_at         TIMESTAMPTZ,
    created_by         BIGINT   NOT NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS delegations_to   ON delegations (to_membership_id) WHERE revoked_at IS NULL;
CREATE INDEX IF NOT EXISTS delegations_from ON delegations (from_membership_id, id DESC);

-- ─── audit: append-only, structured before/after ─────────────────────────────
CREATE TABLE IF NOT EXISTS role_audit_events (
    id              BIGINT   PRIMARY KEY,
    actor_user_id   BIGINT,
    subject_user_id BIGINT,
    action          TEXT     NOT NULL, -- 'role.create', 'membership.approve', 'membership.transfer', ...
    entity_type     SMALLINT NOT NULL, -- 1 role · 2 membership · 3 request · 4 delegation
    entity_id       BIGINT   NOT NULL,
    request_id      BIGINT,
    before          JSONB,
    after           JSONB,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS role_audit_by_entity  ON role_audit_events (entity_type, entity_id, id DESC);
CREATE INDEX IF NOT EXISTS role_audit_by_subject ON role_audit_events (subject_user_id, id DESC) WHERE subject_user_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS role_audit_by_actor   ON role_audit_events (actor_user_id, id DESC) WHERE actor_user_id IS NOT NULL;

-- ─── backfill: user_roles (non-default) + user_referrals → memberships ────────
-- Backfilled rows take small sequential ids (never colliding with the
-- snowflakes the engine mints later); the NOT EXISTS guard makes a re-run a
-- no-op.
CREATE SEQUENCE IF NOT EXISTS membership_backfill_id_seq START 1;
INSERT INTO memberships (id, code, user_id, role_id, scope_type, scope_id, status, approved_by, approved_at, created_at, root_id)
SELECT nextval('membership_backfill_id_seq'),
       'MBR-' || lpad(nextval('membership_code_seq')::text, 7, '0'),
       ur.user_id, ur.role_id, ur.scope_type, ur.scope_id, 2, ur.granted_by, ur.granted_at, ur.granted_at,
       0
FROM user_roles ur
WHERE ur.role_id <> 1
  AND (ur.expires_at IS NULL OR ur.expires_at > now())
  AND NOT EXISTS (SELECT 1 FROM memberships m WHERE m.user_id = ur.user_id AND m.role_id = ur.role_id
                    AND m.scope_type = ur.scope_type AND m.scope_id = ur.scope_id AND m.status IN (2, 3));
UPDATE memberships SET root_id = id WHERE root_id = 0;

-- Upline: user_referrals says "user X (role R) joined under user Y". Y's
-- membership of R's parent role becomes X's parent membership.
UPDATE memberships child
SET parent_id = par.id, root_id = par.root_id, depth = par.depth + 1
FROM user_referrals rf
JOIN roles r        ON r.id = rf.role_id
JOIN memberships par ON par.user_id = rf.referred_by AND par.role_id = r.parent_role_id AND par.status IN (2, 3)
WHERE child.user_id = rf.user_id AND child.role_id = rf.role_id AND child.parent_id IS NULL AND child.status IN (2, 3);

-- Closure rows: self + one hop up. Deeper chains are resolved by walking the
-- parent pointers; bounded to 12 levels which covers any real org chart.
INSERT INTO membership_paths (ancestor_id, descendant_id, depth)
SELECT id, id, 0 FROM memberships
ON CONFLICT DO NOTHING;

WITH RECURSIVE up AS (
    SELECT m.id AS descendant_id, m.parent_id AS ancestor_id, 1 AS depth
    FROM memberships m WHERE m.parent_id IS NOT NULL
    UNION ALL
    SELECT up.descendant_id, m.parent_id, up.depth + 1
    FROM up JOIN memberships m ON m.id = up.ancestor_id
    WHERE m.parent_id IS NOT NULL AND up.depth < 12
)
INSERT INTO membership_paths (ancestor_id, descendant_id, depth)
SELECT ancestor_id, descendant_id, depth FROM up
ON CONFLICT DO NOTHING;

-- Fix root/depth for chains deeper than one hop.
UPDATE memberships m SET
    depth   = sub.depth,
    root_id = sub.root_id
FROM (
    SELECT p.descendant_id, MAX(p.depth) AS depth,
           (ARRAY_AGG(p.ancestor_id ORDER BY p.depth DESC))[1] AS root_id
    FROM membership_paths p GROUP BY p.descendant_id
) sub
WHERE sub.descendant_id = m.id AND (m.depth <> sub.depth OR m.root_id <> sub.root_id);

-- Referral codes → the membership they belong to.
UPDATE referral_codes rc SET membership_id = m.id
FROM memberships m
WHERE rc.membership_id IS NULL AND m.user_id = rc.user_id AND m.role_id = rc.role_id AND m.status IN (2, 3);

-- Non-default grants now live in memberships; user_roles keeps only the
-- default role so the two never disagree.
DELETE FROM user_roles WHERE role_id <> 1;

INSERT INTO app_settings (key, value) VALUES
    ('roles.transfer_max_subtree', '200000'),
    ('roles.request_ttl_hours',    '336')
ON CONFLICT (key) DO NOTHING;

-- +goose Down
-- Restore user_roles as the source of truth from live memberships.
INSERT INTO user_roles (user_id, role_id, scope_type, scope_id, granted_by, granted_at)
SELECT user_id, role_id, scope_type, scope_id, approved_by, COALESCE(approved_at, created_at)
FROM memberships WHERE status IN (2, 3)
ON CONFLICT DO NOTHING;

DELETE FROM app_settings WHERE key IN ('roles.transfer_max_subtree', 'roles.request_ttl_hours');
DROP TABLE IF EXISTS role_audit_events;
DROP TABLE IF EXISTS delegations;
DROP TABLE IF EXISTS role_requests;
DROP SEQUENCE IF EXISTS role_request_code_seq;
ALTER TABLE referral_codes DROP COLUMN IF EXISTS membership_id;
DROP TABLE IF EXISTS membership_paths;
DROP TABLE IF EXISTS memberships;
DROP SEQUENCE IF EXISTS membership_code_seq;
DROP SEQUENCE IF EXISTS membership_backfill_id_seq;
DELETE FROM role_permissions WHERE permission_id BETWEEN 100 AND 140;
DELETE FROM permissions WHERE id BETWEEN 100 AND 140;
ALTER TABLE role_permissions DROP COLUMN IF EXISTS reach;
DROP TABLE IF EXISTS role_versions;
DROP TABLE IF EXISTS role_aliases;
DROP SEQUENCE IF EXISTS roles_id_seq;
DROP INDEX IF EXISTS roles_code_key;
DROP INDEX IF EXISTS roles_uid_key;
ALTER TABLE roles
    DROP COLUMN IF EXISTS updated_at,
    DROP COLUMN IF EXISTS allow_same_role_child,
    DROP COLUMN IF EXISTS policy,
    DROP COLUMN IF EXISTS version,
    DROP COLUMN IF EXISTS status,
    DROP COLUMN IF EXISTS description,
    DROP COLUMN IF EXISTS title,
    DROP COLUMN IF EXISTS code,
    DROP COLUMN IF EXISTS uid;
DROP SEQUENCE IF EXISTS role_code_seq;

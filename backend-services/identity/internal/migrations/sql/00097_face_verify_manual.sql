-- +goose Up
-- Face verification can be granted by an administrator without the user
-- ever submitting a selfie — a human-in-the-loop override used when the
-- face flow is unavailable to the user (e.g. verified offline / KYC on
-- paper). A manual row carries NULL embedding/image/model_version and
-- model_version = 'manual' in the identity-level fields below is set by
-- the Go caller. NULL embeddings are excluded from the 1:N duplicate
-- search queries (see store/face.go).
--
-- Making embedding/model_version/image_key nullable is expand-only: every
-- existing row keeps its value, and the Go callers that write real
-- captures still supply all three. Only the new manual path writes NULL.
ALTER TABLE face_identities ALTER COLUMN embedding     DROP NOT NULL;
ALTER TABLE face_identities ALTER COLUMN model_version DROP NOT NULL;
ALTER TABLE face_identities ALTER COLUMN image_key     DROP NOT NULL;

-- A separate permission from faces.review (which covers list / approve /
-- reject of already-submitted captures). Manual verification creates a
-- verified identity from nothing, so only the platform owner should hold
-- it. NO row inserted into role_permissions on purpose — migration 00089
-- (administrator_all_permissions) plus authz.expandPlatformAdministrator
-- grant every new permission to role 10 (administrator) automatically,
-- and nothing else.
INSERT INTO permissions (id, slug, name, category, is_system)
SELECT 184, 'faces.verify_manual',
       'Verify a user''s face without a submission (administrator only)',
       'requests', TRUE
WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE slug = 'faces.verify_manual');

-- +goose Down
DELETE FROM role_permissions WHERE permission_id = 184;
DELETE FROM permissions WHERE id = 184;
-- Restoring NOT NULL would fail if any manual rows exist; leave the
-- columns nullable on rollback. The app continues to supply values on
-- the normal submission path, so there is no behaviour change.

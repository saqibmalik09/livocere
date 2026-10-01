package store

import (
	"context"
	"errors"
	"log/slog"

	"xani.dev/pkg/password"
)

// SuperAdminSeed is the bootstrap console operator. Idempotent: a redeploy
// never resets the password or creates a second account.
const (
	SuperAdminEmail    = "superadministrator@gmail.com"
	SuperAdminUsername = "superadmin"
	SuperAdminName     = "Administrator"
	superAdminPassword = "simple123password"
)

// SeedSuperAdmin creates the platform console account when it is missing.
// Password is hashed with Argon2id; the plaintext never leaves this function
// and is never logged.
func (s *Store) SeedSuperAdmin(ctx context.Context, nextID func() int64) error {
	_, err := s.GetUserByIdentifier(ctx, ByEmail, SuperAdminEmail)
	if err == nil {
		slog.Info("seed: superadmin already present")
		return nil
	}
	if !errors.Is(err, ErrNotFound) {
		return err
	}

	hash, err := password.Hash(superAdminPassword)
	if err != nil {
		return err
	}
	id := nextID()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx,
		`INSERT INTO users (id, username, email, email_verified_at)
		 VALUES ($1, $2, $3, now())`,
		id, SuperAdminUsername, SuperAdminEmail,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO profiles (user_id, full_name) VALUES ($1, $2)`,
		id, SuperAdminName,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO credentials (user_id, password_hash) VALUES ($1, $2)`,
		id, hash,
	); err != nil {
		return err
	}
	// Default role in user_roles; the administrator role is a membership at
	// the top of the tree so every later placement has a root to hang from.
	if _, err := tx.Exec(ctx,
		`INSERT INTO user_roles (user_id, role_id, scope_type, scope_id) VALUES ($1, $2, $3, 0)`,
		id, DefaultRoleID, ScopeGlobal,
	); err != nil {
		return err
	}
	if _, err := s.CreateMembershipTx(ctx, tx, CreateMembershipInput{
		ID: nextID(), UserID: id, RoleID: RoleSuperAdmin, ScopeType: ScopeGlobal, ApprovedBy: id,
	}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	slog.Info("seed: superadmin ready", "email", SuperAdminEmail, "username", SuperAdminUsername)
	return nil
}

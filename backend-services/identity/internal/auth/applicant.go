package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// EnsureApplicantInput is the contact payload from an unauthenticated join form.
type EnsureApplicantInput struct {
	Email     string
	FullName  string
	Phone     string
	DeviceKey string
}

// EnsureApplicant finds an active account by email or creates a passwordless
// one so a public join form can open a role application without signing in.
// Email is not treated as verified — the applicant only declared it.
func (s *Service) EnsureApplicant(ctx context.Context, in EnsureApplicantInput) (int64, error) {
	email := strings.ToLower(strings.TrimSpace(in.Email))
	fullName := strings.TrimSpace(in.FullName)
	phone := strings.TrimSpace(in.Phone)
	deviceKey := strings.TrimSpace(in.DeviceKey)

	switch {
	case !ValidEmail(email):
		return 0, httpx.E(http.StatusBadRequest, "invalid_email", "Enter a valid email address.")
	case fullName == "" || len(fullName) > 80:
		return 0, httpx.E(http.StatusBadRequest, "invalid_full_name", "Enter your full name (max 80 characters).")
	case phone != "" && !phoneRe.MatchString(phone):
		return 0, httpx.E(http.StatusBadRequest, "invalid_phone", "Enter a valid phone number, or leave it blank.")
	}
	if deviceKey == "" {
		deviceKey = "web-join:" + email
	}
	if len(deviceKey) < 8 {
		deviceKey = "web-join:" + deviceKey + ":" + email
	}
	if len(deviceKey) > 128 {
		deviceKey = deviceKey[:128]
	}

	if reason, banned, err := s.store.ActiveBan(ctx, store.BanEmail, email); err != nil {
		return 0, fmt.Errorf("ban check: %w", err)
	} else if banned {
		_ = reason
		return 0, httpx.E(http.StatusForbidden, "blocked", "This email cannot apply right now.")
	}

	existing, err := s.store.GetUserByIdentifier(ctx, store.ByEmail, email)
	if err == nil {
		if existing.State != store.UserActive {
			return 0, httpx.E(http.StatusUnprocessableEntity, "user_inactive", "That account is not active.")
		}
		return existing.ID, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return 0, fmt.Errorf("email lookup: %w", err)
	}

	deviceID, err := s.registerDevice(ctx, DeviceInfo{
		Key: deviceKey, Platform: store.PlatformWeb, Model: "web-join",
	})
	if err != nil {
		return 0, err
	}

	username, err := s.availableUsername(ctx, UsernameFromEmail(email))
	if err != nil {
		return 0, err
	}
	userID := s.newUserID(ctx)
	createErr := s.store.CreateUser(ctx, store.NewUser{
		ID: userID, Username: username, Email: email, Phone: phone,
		FullName: fullName, DeviceID: deviceID, RoleID: s.defaultRoleID(),
	})
	if createErr != nil {
		if constraint, ok := store.UniqueViolation(createErr); ok {
			if constraint == "users_email_key" {
				// Race: another request created the row; re-read.
				u, rerr := s.store.GetUserByIdentifier(ctx, store.ByEmail, email)
				if rerr == nil && u.State == store.UserActive {
					return u.ID, nil
				}
			}
			return 0, duplicateError(constraint)
		}
		return 0, fmt.Errorf("create applicant: %w", createErr)
	}
	return userID, nil
}

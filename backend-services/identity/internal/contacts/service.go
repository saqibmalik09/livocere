package contacts

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"xani.dev/identity/internal/store"
)

// ErrNotEnabled is returned when a user uploads contacts before opting in.
var ErrNotEnabled = errors.New("contacts: find friends is not enabled")

// Store is the persistence surface this service needs.
type Store interface {
	GetContactSync(ctx context.Context, userID int64) (store.ContactSync, error)
	SetContactSyncEnabled(ctx context.Context, userID int64, enabled bool) error
	SetGalleryAllowed(ctx context.Context, userID int64, allowed bool) error

	AddContactNumbers(ctx context.Context, userID int64, numbers []string) (int, error)
	RefreshContactCounts(ctx context.Context, userID int64) (int, int, error)
	PurgeContactNumbers(ctx context.Context, userID int64) error
	ContactMatchIDs(ctx context.Context, userID int64, limit int) ([]int64, error)

	UpsertUserPhoneNumber(ctx context.Context, userID int64, phone string) error
	PhonesMissingNumber(ctx context.Context, afterID int64, limit int) ([]store.PhoneBackfillRow, error)
	UserPhone(ctx context.Context, userID int64) (string, error)

	LoadAdminSearchHits(ctx context.Context, ids []int64) ([]store.AdminSearchHit, error)
}

// Service owns the find-friends orchestration.
type Service struct {
	store Store
}

// New builds the service.
func New(st Store) *Service {
	return &Service{store: st}
}

// State returns the user's find-friends state.
func (s *Service) State(ctx context.Context, userID int64) (store.ContactSync, error) {
	return s.store.GetContactSync(ctx, userID)
}

// SetEnabled records find-friends consent.
//
// Turning it off purges every raw contact number the user uploaded.
// The user's own phone record is kept so they can still be discovered
// by other users who have that number in their contacts.
func (s *Service) SetEnabled(ctx context.Context, userID int64, enabled bool) (store.ContactSync, error) {
	if err := s.store.SetContactSyncEnabled(ctx, userID, enabled); err != nil {
		return store.ContactSync{}, err
	}

	if enabled {
		// Make the opting-in user's own number discoverable immediately.
		if err := s.ensureSelfNumber(ctx, userID); err != nil {
			slog.Warn(
				"contacts: self-number on enable failed",
				"user_id", userID,
				"err", err,
			)
		}
	} else {
		if err := s.store.PurgeContactNumbers(ctx, userID); err != nil {
			return store.ContactSync{}, err
		}

		if _, _, err := s.store.RefreshContactCounts(ctx, userID); err != nil {
			return store.ContactSync{}, err
		}
	}

	return s.store.GetContactSync(ctx, userID)
}

// SetGallery records the OS gallery permission the device reported.
func (s *Service) SetGallery(ctx context.Context, userID int64, allowed bool) (store.ContactSync, error) {
	if err := s.store.SetGalleryAllowed(ctx, userID, allowed); err != nil {
		return store.ContactSync{}, err
	}

	return s.store.GetContactSync(ctx, userID)
}

// Upload stores raw contact numbers exactly as received.
//
// No normalization.
// No E.164 conversion.
// No hashing.
// No pepper.
// No trimming.
//
// Duplicate raw strings in the same batch are ignored.
func (s *Service) Upload(
	ctx context.Context,
	userID int64,
	numbers []string,
) (added, total, matched int, err error) {
	state, err := s.store.GetContactSync(ctx, userID)
	if err != nil {
		return 0, 0, 0, err
	}

	if !state.Enabled {
		return 0, 0, 0, ErrNotEnabled
	}

	seen := make(map[string]struct{}, len(numbers))
	rawNumbers := make([]string, 0, len(numbers))

	for _, raw := range numbers {
		// Keep the raw value exactly as received.
		if raw == "" {
			continue
		}

		if _, dup := seen[raw]; dup {
			continue
		}

		seen[raw] = struct{}{}
		rawNumbers = append(rawNumbers, raw)
	}

	added, err = s.store.AddContactNumbers(ctx, userID, rawNumbers)
	if err != nil {
		return 0, 0, 0, err
	}

	total, matched, err = s.store.RefreshContactCounts(ctx, userID)
	if err != nil {
		return 0, 0, 0, err
	}

	return added, total, matched, nil
}

// Matches returns the registered users found in the caller's contacts.
func (s *Service) Matches(
	ctx context.Context,
	userID int64,
	limit int,
) ([]store.AdminSearchHit, error) {
	ids, err := s.store.ContactMatchIDs(ctx, userID, limit)
	if err != nil {
		return nil, err
	}

	if len(ids) == 0 {
		return nil, nil
	}

	return s.store.LoadAdminSearchHits(ctx, ids)
}

// ensureSelfNumber stores the user's own phone exactly as it exists
// in the users table.
//
// No normalization or hashing is performed.
func (s *Service) ensureSelfNumber(ctx context.Context, userID int64) error {
	phone, err := s.store.UserPhone(ctx, userID)
	if err != nil || phone == "" {
		return err
	}

	return s.store.UpsertUserPhoneNumber(ctx, userID, phone)
}

// Backfill walks every account that has a phone but does not yet have
// an own-number record.
//
// The phone is copied exactly from users.phone.
// No normalization or hashing is performed.
func (s *Service) Backfill(ctx context.Context) {
	const batch = 500

	var afterID int64
	var done int

	for {
		if ctx.Err() != nil {
			return
		}

		rows, err := s.store.PhonesMissingNumber(ctx, afterID, batch)
		if err != nil {
			slog.Warn(
				"contacts: backfill batch failed",
				"after_id", afterID,
				"err", err,
			)
			return
		}

		if len(rows) == 0 {
			if done > 0 {
				slog.Info(
					"contacts: phone-number backfill complete",
					"filled", done,
				)
			}
			return
		}

		for _, row := range rows {
			if row.Phone == "" {
				afterID = row.ID
				continue
			}

			if err := s.store.UpsertUserPhoneNumber(
				ctx,
				row.ID,
				row.Phone,
			); err != nil {
				slog.Warn(
					"contacts: backfill upsert failed",
					"user_id", row.ID,
					"err", err,
				)
			} else {
				done++
			}

			afterID = row.ID
		}

		// Yield so the backfill never competes heavily with live traffic.
		select {
		case <-ctx.Done():
			return

		case <-time.After(200 * time.Millisecond):
		}
	}
}
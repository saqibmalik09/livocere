
package contacts

import (
	"context"
	"crypto/sha256"
	"errors"
	"log/slog"
	"strings"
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
	AddContactHashes(ctx context.Context, userID int64, hashes [][]byte) (int, error)
	RefreshContactCounts(ctx context.Context, userID int64) (int, int, error)
	PurgeContactHashes(ctx context.Context, userID int64) error
	ContactMatchIDs(ctx context.Context, userID int64, limit int) ([]int64, error)
	UpsertUserPhoneHash(ctx context.Context, userID int64, hash []byte) error
	PhonesMissingHash(ctx context.Context, afterID int64, limit int) ([]store.PhoneBackfillRow, error)
	UserCallingCode(ctx context.Context, userID int64) (int, error)
	UserPhone(ctx context.Context, userID int64) (string, error)
	LoadAdminSearchHits(ctx context.Context, ids []int64) ([]store.AdminSearchHit, error)
}

// Service owns normalization, hashing, and the match orchestration.
type Service struct {
	store  Store
	pepper []byte
}

// New builds the service. pepper must be non-empty and stable across the
// deployment; it is what keeps a leaked hash table from being brute-forced.
func New(st Store, pepper []byte) *Service {
	return &Service{store: st, pepper: pepper}
}

// hash is sha256(pepper || e164). Returns nil for an unusable number so the
// caller drops it rather than storing a hash of "".
func (s *Service) hash(e164 string) []byte {
	if e164 == "" {
		return nil
	}
	h := sha256.New()
	h.Write(s.pepper)
	h.Write([]byte(e164))
	return h.Sum(nil)
}

// Normalize turns a raw contact string into E.164 ("+<digits>"), using the
// account's calling code for local numbers. Returns "" when it cannot — the
// dominant real-world shapes only; exotic numbering plans simply will not
// match, which is safe (a miss, never a wrong person).
func Normalize(raw string, defaultCallingCode int) string {
	var digits strings.Builder
	plus := false
	for i, r := range raw {
		switch {
		case r >= '0' && r <= '9':
			digits.WriteRune(r)
		case r == '+' && i == 0:
			plus = true
		}
	}
	d := digits.String()
	switch {
	case plus:
		// Already international: "+<cc><national>".
		d = strings.TrimLeft(d, "0")
	case strings.HasPrefix(d, "00"):
		// 00 international prefix → drop it, the rest is "<cc><national>".
		d = strings.TrimLeft(d[2:], "0")
	case strings.HasPrefix(d, "0"):
		// National trunk 0 → replace with the account's country code.
		if defaultCallingCode <= 0 {
			return ""
		}
		d = itoa(defaultCallingCode) + strings.TrimLeft(d, "0")
	default:
		// Bare national number with no trunk 0.
		if defaultCallingCode <= 0 {
			return ""
		}
		d = itoa(defaultCallingCode) + d
	}
	if len(d) < 7 || len(d) > 15 {
		return ""
	}
	return "+" + d
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [4]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// State returns the user's find-friends state (zeroed when untouched).
func (s *Service) State(ctx context.Context, userID int64) (store.ContactSync, error) {
	return s.store.GetContactSync(ctx, userID)
}

// SetEnabled records find-friends consent. Turning it off purges every hash
// the user uploaded and zeroes the counts — opt-out means the data is gone.
func (s *Service) SetEnabled(ctx context.Context, userID int64, enabled bool) (store.ContactSync, error) {
	if err := s.store.SetContactSyncEnabled(ctx, userID, enabled); err != nil {
		return store.ContactSync{}, err
	}
	if enabled {
		// Make the opting-in user discoverable to others straight away.
		if err := s.ensureSelfHash(ctx, userID); err != nil {
			slog.Warn("contacts: self-hash on enable failed", "user_id", userID, "err", err)
		}
	} else {
		if err := s.store.PurgeContactHashes(ctx, userID); err != nil {
			return store.ContactSync{}, err
		}
		if _, _, err := s.store.RefreshContactCounts(ctx, userID); err != nil {
			return store.ContactSync{}, err
		}
	}
	return s.store.GetContactSync(ctx, userID)
}

// SetGallery records the OS gallery permission the device reported. This is a
// status flag only — the app never reads or uploads gallery media.
func (s *Service) SetGallery(ctx context.Context, userID int64, allowed bool) (store.ContactSync, error) {
	if err := s.store.SetGalleryAllowed(ctx, userID, allowed); err != nil {
		return store.ContactSync{}, err
	}
	return s.store.GetContactSync(ctx, userID)
}

// Upload hashes a batch of raw numbers and stores the ones not seen before,
// then refreshes the counts. Returns how many were newly added and the fresh
// totals. Requires the user to have opted in.
func (s *Service) Upload(ctx context.Context, userID int64, numbers []string) (added, total, matched int, err error) {
	state, err := s.store.GetContactSync(ctx, userID)
	if err != nil {
		return 0, 0, 0, err
	}
	if !state.Enabled {
		return 0, 0, 0, ErrNotEnabled
	}
	cc, err := s.store.UserCallingCode(ctx, userID)
	if err != nil {
		return 0, 0, 0, err
	}
	seen := make(map[string]struct{}, len(numbers))
	hashes := make([][]byte, 0, len(numbers))
	for _, raw := range numbers {
		e164 := Normalize(raw, cc)
		if e164 == "" {
			continue
		}
		if _, dup := seen[e164]; dup {
			continue
		}
		seen[e164] = struct{}{}
		if h := s.hash(e164); h != nil {
			hashes = append(hashes, h)
		}
	}
	added, err = s.store.AddContactHashes(ctx, userID, hashes)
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
func (s *Service) Matches(ctx context.Context, userID int64, limit int) ([]store.AdminSearchHit, error) {
	ids, err := s.store.ContactMatchIDs(ctx, userID, limit)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}
	return s.store.LoadAdminSearchHits(ctx, ids)
}

// ensureSelfHash computes and stores the user's own-number hash from their
// account phone, so other people's contacts can match them.
func (s *Service) ensureSelfHash(ctx context.Context, userID int64) error {
	phone, err := s.store.UserPhone(ctx, userID)
	if err != nil || phone == "" {
		return err
	}
	e164 := Normalize(phone, 0)
	h := s.hash(e164)
	if h == nil {
		return nil
	}
	return s.store.UpsertUserPhoneHash(ctx, userID, h)
}

// Backfill walks every verified-phone account missing an own-number hash and
// fills it in bounded keyset batches, pausing between them. It runs in the
// background at boot so existing users become discoverable without a full
// load or a request-path cost. Idempotent and safe to re-run.
func (s *Service) Backfill(ctx context.Context) {
	const batch = 500
	var afterID int64
	var done int
	for {
		if ctx.Err() != nil {
			return
		}
		rows, err := s.store.PhonesMissingHash(ctx, afterID, batch)
		if err != nil {
			slog.Warn("contacts: backfill batch failed", "after_id", afterID, "err", err)
			return
		}
		if len(rows) == 0 {
			if done > 0 {
				slog.Info("contacts: phone-hash backfill complete", "filled", done)
			}
			return
		}
		for _, row := range rows {
			e164 := Normalize(row.Phone, 0)
			h := s.hash(e164)
			if h == nil {
				afterID = row.ID
				continue
			}
			if err := s.store.UpsertUserPhoneHash(ctx, row.ID, h); err != nil {
				slog.Warn("contacts: backfill upsert failed", "user_id", row.ID, "err", err)
			} else {
				done++
			}
			afterID = row.ID
		}
		// Yield so the backfill never competes with live traffic.
		select {
		case <-ctx.Done():
			return
		case <-time.After(200 * time.Millisecond):
		}
	}
}

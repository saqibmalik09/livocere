package auth

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// DeletionGrace is how long a deleted account stays recoverable. The user is
// signed out immediately but the account is only closed after this window, and
// signing in again inside it cancels the deletion.
const DeletionGrace = 24 * time.Hour

const (
	purgeEvery = 5 * time.Minute
	purgeBatch = 200
)

// AccountDeletionView is what the app renders after asking to delete: when the
// account closes, and how long is left to change its mind.
type AccountDeletionView struct {
	Pending     bool      `json:"pending"`
	RequestedAt time.Time `json:"requested_at"`
	PurgeAt     time.Time `json:"purge_at"`
	GraceHours  int       `json:"grace_hours"`
}

// RequestAccountDeletion parks the account for deletion and revokes every
// session, so the app lands back on the sign-in wall.
//
// Soft only, and never immediate: nothing is removed here. The sweeper closes
// the account once the window has passed, and signing back in before then
// cancels it — which is the whole point of the window.
func (s *Service) RequestAccountDeletion(ctx context.Context, userID int64, ip string) (AccountDeletionView, error) {
	log := func(outcome int16, msg string) {
		s.attempts.Log(store.Attempt{
			Kind: store.KindAccountDelete, UserID: userID, IP: ip, Outcome: outcome, Message: msg,
		})
	}

	user, err := s.store.GetUserByID(ctx, userID)
	if err != nil {
		return AccountDeletionView{}, httpx.E(http.StatusNotFound, "user_not_found", "No such account.")
	}
	if user.State == store.UserDeleted {
		return AccountDeletionView{}, httpx.E(http.StatusConflict, "already_deleted",
			"This account is already closed.")
	}

	row, err := s.store.RequestAccountDeletion(ctx, userID, time.Now().Add(DeletionGrace), ip)
	if err != nil {
		return AccountDeletionView{}, err
	}
	// Sessions go last: if revoking fails the request is still recorded, and
	// the sweeper will close the account on time regardless.
	if err := s.store.RevokeAllSessions(ctx, userID); err != nil {
		slog.Warn("account deletion: revoke sessions", "user", userID, "err", err)
	}
	log(store.OutcomeOK, "deletion requested; purge at "+row.PurgeAt.UTC().Format(time.RFC3339))

	return AccountDeletionView{
		Pending:     true,
		RequestedAt: row.RequestedAt,
		PurgeAt:     row.PurgeAt,
		GraceHours:  int(DeletionGrace / time.Hour),
	}, nil
}

// cancelDeletionOnSignIn is the recovery path: signing in during the grace
// window calls off the deletion. One primary-key delete on a table that only
// holds pending requests, and never fatal — a user who just proved who they
// are must not be denied a session because this cleanup failed.
func (s *Service) cancelDeletionOnSignIn(ctx context.Context, userID int64) {
	cancelled, err := s.store.CancelAccountDeletion(ctx, userID)
	if err != nil {
		slog.Warn("account deletion: cancel on sign-in", "user", userID, "err", err)
		return
	}
	if cancelled {
		s.attempts.Log(store.Attempt{
			Kind: store.KindAccountDelete, UserID: userID, Outcome: store.OutcomeOK,
			Message: "deletion cancelled by sign-in",
		})
	}
}

// RunDeletionPurge closes accounts whose grace window has passed. Returns when
// ctx ends.
//
// Bounded per pass and idempotent: a row already purged is filtered out by the
// query, so a second sweeper (or a restart mid-batch) cannot double-apply.
func (s *Service) RunDeletionPurge(ctx context.Context) {
	t := time.NewTicker(purgeEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if n := s.purgeDue(ctx); n > 0 {
				slog.Info("account deletion purge", "accounts", n)
			}
		}
	}
}

func (s *Service) purgeDue(ctx context.Context) int {
	due, err := s.store.DueAccountDeletions(ctx, time.Now(), purgeBatch)
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("account deletion: list due", "err", err)
		}
		return 0
	}
	done := 0
	for _, id := range due {
		if ctx.Err() != nil {
			return done
		}
		if err := s.store.PurgeAccount(ctx, id); err != nil {
			slog.Warn("account deletion: purge", "user", id, "err", err)
			continue
		}
		done++
	}
	return done
}

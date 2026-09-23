package push

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/call"
	"xani.dev/identity/internal/store"
)

// Bridge turns a call.CallView into FCM sends for every registered device of
// the callee. Implements call.Pusher.
type Bridge struct {
	Store  *store.Store
	Sender *Sender
}

// PushCallInvite fans out to every token for the user. Runs async so the
// invite HTTP path never waits on Google.
func (b *Bridge) PushCallInvite(ctx context.Context, userID int64, view call.CallView) {
	if b == nil || b.Sender == nil || !b.Sender.Ready() || b.Store == nil {
		return
	}
	go b.send(userID, view)
}

func (b *Bridge) send(userID int64, view call.CallView) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	tokens, err := b.Store.PushTokensForUsers(ctx, []int64{userID})
	if err != nil {
		slog.Warn("push: list tokens", "user", userID, "err", err)
		return
	}
	if len(tokens) == 0 {
		return
	}
	inv := CallInvite{
		CallID:   view.ID,
		Kind:     string(view.Kind),
		CallerID: view.CallerID,
		Name:     view.Caller.FullName,
		Avatar:   view.Caller.AvatarURL,
	}
	if inv.Name == "" {
		inv.Name = view.Caller.Username
	}
	for _, t := range tokens {
		inv.Token = t.Token
		if err := b.Sender.SendCallInvite(ctx, inv); err != nil {
			slog.Warn("push: send failed", "device", strconv.FormatInt(t.DeviceID, 10), "err", err)
			if strings.Contains(err.Error(), "dead token") ||
				strings.Contains(err.Error(), "UNREGISTERED") ||
				strings.Contains(err.Error(), "INVALID_ARGUMENT") {
				_ = b.Store.ClearPushToken(ctx, t.Token)
			}
		}
	}
}

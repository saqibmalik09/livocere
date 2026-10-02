package push

import (
	"context"
	"log/slog"
	"strconv"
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
	if b == nil || b.Sender == nil || b.Store == nil {
		return
	}
	if !b.Sender.Ready() {
		slog.Warn("push: call invite skipped — FCM not configured")
		return
	}
	go b.send(userID, view)
}

func (b *Bridge) send(userID int64, view call.CallView) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cat := CatAudioCalls
	if view.Kind == "video" {
		cat = CatVideoCalls
	}
	muted, err := b.Store.NotificationMuted(ctx, userID)
	if err != nil {
		slog.Warn("push: call prefs", "user", userID, "err", err)
	} else if !Allowed(cat, muted) {
		return
	}
	tokens, err := b.Store.PushTokensForUsers(ctx, []int64{userID})
	if err != nil {
		slog.Warn("push: list tokens", "user", userID, "err", err)
		return
	}
	if len(tokens) == 0 {
		slog.Warn("push: call invite — no device tokens", "user", userID, "call", view.ID)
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
	var okDev, badDev []int64
	for _, t := range tokens {
		inv.Token = t.Token
		if err := b.Sender.SendCallInvite(ctx, inv); err != nil {
			badDev = append(badDev, t.DeviceID)
			slog.Warn("push: call send failed", "device", strconv.FormatInt(t.DeviceID, 10), "err", err)
			if IsDeadToken(err) {
				_ = b.Store.ClearPushToken(ctx, t.Token)
			}
			continue
		}
		okDev = append(okDev, t.DeviceID)
	}
	_ = b.Store.MarkPushTokens(ctx, okDev, badDev)
}

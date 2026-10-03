package games

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"xani.dev/identity/internal/profile"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Player is the Wave userInfo / submitFlow payload. Balance is the caller's
// coins — Wave treats one number as spendable currency.
type Player struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Balance        int64  `json:"balance"`
	ProfilePicture string `json:"profilePicture"`
}

// Service is the tenant half of Wave Games.
type Service struct {
	Profiles  *profile.Service
	Catalog   *CatalogSource
	MediaBase string
}

// UserInfo builds the Wave player card for the signed-in account.
func (s *Service) UserInfo(ctx context.Context, userID int64) (Player, error) {
	v, err := s.Profiles.Me(ctx, userID)
	if err != nil {
		return Player{}, err
	}
	return s.playerOf(v), nil
}

// SubmitFlow debit (type=1) or credit (type=2) coins. transactionId is the
// idempotency key Wave retries with — the ledger records it once.
func (s *Service) SubmitFlow(ctx context.Context, userID int64, betAmount int64, typ int, transactionID, gameName string) (Player, error) {
	if betAmount <= 0 {
		return Player{}, httpx.E(http.StatusUnprocessableEntity, "invalid_amount",
			"betAmount must be a positive number.")
	}
	ref := gameRef(transactionID, gameName)
	if ref == "" {
		return Player{}, httpx.E(http.StatusUnprocessableEntity, "missing_transaction",
			"transactionId is required.")
	}

	var coins int64
	var kind int16
	switch typ {
	case 1: // debit bet
		coins = -betAmount
		kind = store.WalletGameBet
	case 2: // credit win
		coins = betAmount
		kind = store.WalletGameWin
	default:
		return Player{}, httpx.E(http.StatusUnprocessableEntity, "invalid_type",
			"type must be 1 (debit) or 2 (credit).")
	}

	note := "Game"
	if g := strings.TrimSpace(gameName); g != "" {
		note = "Game: " + g
	}
	_, err := s.Profiles.Move(ctx, profile.EntryInput{
		UserID: userID, Kind: kind, Coins: coins, Ref: ref, Note: note,
	})
	if err != nil {
		return Player{}, err
	}
	return s.UserInfo(ctx, userID)
}

func (s *Service) playerOf(v profile.View) Player {
	name := strings.TrimSpace(v.FullName)
	if name == "" {
		name = v.Username
	}
	return Player{
		ID:             v.ID,
		Name:           name,
		Balance:        v.Balance.Coins,
		ProfilePicture: absoluteMedia(s.MediaBase, v.AvatarURL),
	}
}

func absoluteMedia(base, key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	if strings.HasPrefix(key, "http://") || strings.HasPrefix(key, "https://") {
		return key
	}
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return key
	}
	return base + "/" + strings.TrimLeft(key, "/")
}

// gameRef keeps wallet_entries.ref ≤ profile.MaxRef while staying unique per
// Wave transaction (and optional game name).
func gameRef(transactionID, gameName string) string {
	tx := strings.TrimSpace(transactionID)
	if tx == "" {
		return ""
	}
	raw := "g:" + tx
	if g := strings.TrimSpace(gameName); g != "" {
		raw = "g:" + g + ":" + tx
	}
	if len(raw) <= profile.MaxRef {
		return raw
	}
	sum := sha256.Sum256([]byte(raw))
	return "g:" + hex.EncodeToString(sum[:16])
}

// Insufficient reports an overdraft Wave should map to success:false with the
// current balance still attached (soft fail, not a 409 envelope).
func Insufficient(err error) bool {
	var api *httpx.Error
	return errors.As(err, &api) && api.Code == "insufficient_funds"
}

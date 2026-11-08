package gamerank

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// minGradedWinnings: a player must actually have won something before any
// level is granted. A level configured at a 0 threshold still needs one real
// win, so simply opening the app can never mint money.
const minGradedWinnings = 1

// maxGrantAmount bounds a single console grant, so a typo cannot move a
// fortune. Level rewards are priced from their own configuration and never
// pass through here.
const maxGrantAmount int64 = 1_000_000_000_000

// Grade grants every level this player has cleared and not been paid for,
// then records the rung they stand on. Safe to call concurrently with itself
// and with the sweeper: each grant is one transaction keyed on idem_key, so
// the loser of a race inserts nothing and pays nothing.
func (s *Service) Grade(ctx context.Context, userID int64) error {
	ladder, err := s.Ladder(ctx)
	if err != nil || len(ladder) == 0 {
		return err
	}
	progress, err := s.st.GetGameRankProgress(ctx, userID)
	if err != nil {
		return err
	}
	if progress.Winnings < minGradedWinnings {
		return nil
	}
	standing := StandingOf(ladder, progress.Winnings)
	if standing.Level == 0 {
		return nil // below the first rung: nothing earned, nothing to record
	}
	granted, err := s.st.GrantedGameRankLevelIDs(ctx, s.st.Pool(), userID)
	if err != nil {
		return err
	}
	now, err := s.st.DBNow(ctx)
	if err != nil {
		return err
	}
	// Every cleared rung, lowest first: someone whose winnings jump past
	// three levels at once earns all three, not only the top one.
	for i := 0; i < standing.Level; i++ {
		level := ladder[i]
		if _, done := granted[level.ID]; done {
			continue
		}
		if err := s.grantLevel(ctx, level, i+1, userID, now); err != nil {
			return err
		}
	}
	return s.st.SetGameRankLevelReached(ctx, s.st.Pool(), userID, standing.LevelID, standing.Level)
}

// grantLevel writes one level's reward and, when the level pays without a
// claim, credits the wallet in the same transaction so the money and its
// record commit or roll back together.
func (s *Service) grantLevel(ctx context.Context, level store.GameRankLevel, levelNo int, userID int64, now time.Time) error {
	amount := level.RewardAmount()
	if amount <= 0 {
		return nil // configured to pay nothing: record nothing
	}
	row := store.GameRankReward{
		ID: s.ids(), UserID: userID, LevelID: level.ID, LevelNo: levelNo,
		Title: level.Title, Source: store.GameRankSourceLevel,
		RewardKind: level.RewardKind, BaseWinnings: level.MinWinnings,
		Amount: amount, Currency: level.Currency,
		IdemKey: store.GameRankLevelIdem(userID, level.ID),
	}
	if level.ClaimRequired {
		row.Status = store.GameRankClaimable
		if level.ClaimExpiryDays > 0 {
			exp := now.Add(time.Duration(level.ClaimExpiryDays) * 24 * time.Hour)
			row.ExpiresAt = &exp
		}
	} else {
		row.Status = store.GameRankPaid
	}
	bal, inserted, err := s.insertAndMaybePay(ctx, row)
	if err != nil || !inserted {
		return err
	}
	if !level.ClaimRequired {
		s.balanceMoved(userID, bal)
	}
	s.notifyGranted(ctx, row, level.ClaimRequired)
	return nil
}

// insertAndMaybePay is the one write path every grant takes. The reward row
// and (for a status of paid) the ledger entry land in a single transaction.
func (s *Service) insertAndMaybePay(ctx context.Context, row store.GameRankReward) (store.Balance, bool, error) {
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return store.Balance{}, false, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	inserted, err := s.st.InsertGameRankReward(ctx, tx, row)
	if err != nil || !inserted {
		return store.Balance{}, false, err
	}
	var bal store.Balance
	if row.Status == store.GameRankPaid {
		// The row's idempotency key is the wallet ref, so a retry of this
		// whole grant credits nothing twice.
		bal, _, err = s.st.ApplyEntryTx(ctx, tx, walletEntry(s.ids(), row, row.IdemKey))
		if err != nil {
			return store.Balance{}, false, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return store.Balance{}, false, err
	}
	return bal, true, nil
}

// walletEntry turns one reward into its ledger row, putting the amount in
// the currency the level (or the admin) chose.
func walletEntry(id int64, row store.GameRankReward, ref string) store.WalletEntry {
	e := store.WalletEntry{
		ID: id, UserID: row.UserID, Kind: store.WalletGameRankReward,
		Ref: ref, Note: row.Title, ActorID: row.GrantedBy,
	}
	switch row.Currency {
	case "diamonds":
		e.Diamonds = row.Amount
	case "beans":
		e.Beans = row.Amount
	default:
		e.Coins = row.Amount
	}
	return e
}

func (s *Service) balanceMoved(userID int64, b store.Balance) {
	if s.wallets != nil {
		s.wallets.BalanceMoved(userID, b)
	}
}

func (s *Service) notifyGranted(ctx context.Context, row store.GameRankReward, claimRequired bool) {
	if s.notifier == nil {
		return
	}
	amount := fmtID(row.Amount) + " " + row.Currency
	body := amount + " credited to your wallet"
	if claimRequired {
		body = amount + " is ready to claim"
	}
	logErr("notify push", s.notifier.Push(ctx, row.UserID, row.Title, body,
		map[string]string{"type": "game_rank", "reward_id": fmtID(row.ID)}, "game_rank"))
	logErr("notify notice", s.notifier.Notice(ctx, row.UserID, s.ids(), row.Title, body, row.ID))
}

// ─── console grant ───────────────────────────────────────────────────────────

// AdminGrantInput is an operator-issued reward. It is paid through the same
// reward row, ledger kind and idempotency rules a level grant uses, so the
// player's history and the auditor's ledger read identically either way.
type AdminGrantInput struct {
	UserID     int64
	Amount     int64
	Currency   string
	Delivery   string // claim (default) | direct
	ExpiryDays int
	Title      string
	Note       string
	// ClientID makes the grant exactly-once per admin: a double-click or a
	// retried request grants and pays once.
	ClientID string
}

// AdminGrant records (and, for direct delivery, pays) one manual reward.
func (s *Service) AdminGrant(ctx context.Context, adminID int64, in AdminGrantInput) (store.GameRankReward, error) {
	in.Currency = strings.TrimSpace(in.Currency)
	in.Delivery = strings.TrimSpace(in.Delivery)
	in.ClientID = strings.TrimSpace(in.ClientID)
	in.Title = strings.TrimSpace(in.Title)
	in.Note = strings.TrimSpace(in.Note)
	switch {
	case in.UserID < 1:
		return store.GameRankReward{}, httpx.E(http.StatusBadRequest, "invalid_user", "Pick the account to reward.")
	case in.ClientID == "" || len(in.ClientID) > 64:
		return store.GameRankReward{}, httpx.E(http.StatusBadRequest, "invalid_client_id", "client_id is required.")
	case in.Amount <= 0 || in.Amount > maxGrantAmount:
		return store.GameRankReward{}, httpx.E(http.StatusBadRequest, "invalid_amount", "Enter a reward amount above zero.")
	case in.ExpiryDays < 0 || in.ExpiryDays > 3650:
		return store.GameRankReward{}, httpx.E(http.StatusBadRequest, "invalid_expiry", "Expiry must be 0 (never) to 3650 days.")
	case len(in.Title) > 80 || len(in.Note) > 160:
		return store.GameRankReward{}, httpx.E(http.StatusBadRequest, "invalid_note", "Keep the title under 80 and the note under 160 characters.")
	}
	if !validCurrency(in.Currency) {
		return store.GameRankReward{}, httpx.E(http.StatusBadRequest, "invalid_currency", "Currency must be coins, diamonds or beans.")
	}
	if in.Title == "" {
		in.Title = "Ranking reward"
	}
	now, err := s.st.DBNow(ctx)
	if err != nil {
		return store.GameRankReward{}, err
	}
	row := store.GameRankReward{
		ID: s.ids(), UserID: in.UserID, Source: store.GameRankSourceAdmin,
		Title: in.Title, RewardKind: store.GameRankRewardFixed,
		Amount: in.Amount, Currency: in.Currency,
		IdemKey:   store.GameRankAdminIdem(adminID, in.ClientID),
		GrantedBy: adminID, Note: in.Note,
	}
	if in.Delivery == "direct" {
		row.Status = store.GameRankPaid
	} else {
		row.Status = store.GameRankClaimable
		if in.ExpiryDays > 0 {
			exp := now.Add(time.Duration(in.ExpiryDays) * 24 * time.Hour)
			row.ExpiresAt = &exp
		}
	}
	bal, inserted, err := s.insertAndMaybePay(ctx, row)
	if err != nil {
		return store.GameRankReward{}, err
	}
	if !inserted {
		// Same client_id as an earlier grant: report that one, pay nothing.
		return store.GameRankReward{}, ErrDuplicateGrant
	}
	if row.Status == store.GameRankPaid {
		s.balanceMoved(row.UserID, bal)
	}
	s.notifyGranted(ctx, row, row.Status == store.GameRankClaimable)
	return row, nil
}

// ErrDuplicateGrant: this admin already used that client_id.
var ErrDuplicateGrant = errors.New("gamerank: duplicate grant")

func validCurrency(c string) bool {
	return c == "coins" || c == "diamonds" || c == "beans"
}

// ─── workers ─────────────────────────────────────────────────────────────────

// autoClaimTick credits open rewards of levels whose auto-claim day has
// arrived this month (business calendar). Each reward is settled in its own
// transaction under its own wallet ref, so re-runs cannot pay twice.
func (s *Service) autoClaimTick(ctx context.Context) {
	ladder, err := s.Ladder(ctx)
	if err != nil || len(ladder) == 0 {
		return
	}
	now, err := s.st.DBNow(ctx)
	if err != nil {
		logErr("db now", err)
		return
	}
	today := s.time.Calendar().DayOf(now)
	for _, level := range ladder {
		if !level.ClaimRequired || level.AutoClaimDay <= 0 || today.D < int(level.AutoClaimDay) {
			continue
		}
		after := int64(0)
		for {
			rows, err := s.st.AutoClaimGameRankRewards(ctx, level.ID, after, 200)
			if err != nil {
				logErr("autoclaim page", err)
				break
			}
			if len(rows) == 0 {
				break
			}
			for _, row := range rows {
				logErr("autoclaim pay", s.payReward(ctx, row, now))
			}
			after = rows[len(rows)-1].ID
			if ctx.Err() != nil {
				return
			}
		}
	}
}

// payReward credits one open reward and flips it to paid, atomically.
func (s *Service) payReward(ctx context.Context, row store.GameRankReward, now time.Time) error {
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	locked, err := s.st.ClaimableGameRankRewards(ctx, tx, row.UserID, []int64{row.ID}, now)
	if err != nil || len(locked) == 0 {
		return err // already claimed, expired, or gone — nothing to do
	}
	ref := locked[0].IdemKey
	bal, _, err := s.st.ApplyEntryTx(ctx, tx, walletEntry(s.ids(), locked[0], ref))
	if err != nil {
		return err
	}
	if _, err := s.st.SetGameRankRewardsClaimed(ctx, tx, []int64{row.ID}, store.GameRankPaid, ref, now); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.balanceMoved(row.UserID, bal)
	return nil
}

// expireTick sweeps lapsed claimables in bounded batches.
func (s *Service) expireTick(ctx context.Context) {
	now, err := s.st.DBNow(ctx)
	if err != nil {
		logErr("db now", err)
		return
	}
	for {
		n, err := s.st.ExpireGameRankRewards(ctx, now, 500)
		if err != nil {
			logErr("expire", err)
			return
		}
		if n < 500 {
			return
		}
	}
}

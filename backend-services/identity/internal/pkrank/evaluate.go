package pkrank

import (
	"context"
	"log/slog"
	"time"

	"xani.dev/identity/internal/broadcast"
	"xani.dev/identity/internal/store"
)

// PkFinished is the hook broadcast.Service installs onto its PkSink. It must
// not block the broadcast goroutine; the engine does the DB work inside a
// bounded context in a separate goroutine.
//
// The PkOutcome struct lives in `broadcast` so the two packages share one
// type (no redeclaration, no conversion layer). broadcast does not import
// pkrank — only main.go wires the two together, so the dependency is
// one-directional.
func (s *Service) PkFinished(parent context.Context, o broadcast.PkOutcome) {
	if s == nil || !s.Enabled() {
		return
	}
	// Decouple from the caller's deadline: broadcast is holding a short
	// timer-fired context; the ledger write needs a fresh one.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := s.record(ctx, o); err != nil {
			logErr("record pk "+fmtID(o.PkID), err)
		}
	}()
}

// record is the server-side win pipeline:
//  1. Drop Friend PK and mis-duration PKs.
//  2. For the loser side, break the streak (loss breaks it).
//  3. For a draw, both sides see no win; neither streak breaks (a PK that ended
//     in a draw is not a loss per the product spec).
//  4. For the winner side, validate the per-level thresholds against the live
//     ladder. If a gate fails, the win is still recorded (for analytics and
//     the eventual grading) but the streak advances only on an eligible win.
//  5. Insert pk_wins row (unique on pk_id+round+user), roll the streak,
//     and call grantLevels to pay any newly cleared rungs.
func (s *Service) record(ctx context.Context, o broadcast.PkOutcome) error {
	if !o.Random {
		return nil
	}
	// Minimum duration guard: a Random PK ends at the 5-minute timer; we
	// tolerate a 2 s wobble but refuse anything shorter (e.g. /pk/end at 30 s).
	minDur := s.RandomDurationSec() - MinRandomDurationGrace
	if o.DurationSec < minDur || o.EndedAt.Sub(o.StartedAt) < time.Duration(minDur)*time.Second {
		return nil
	}

	// Streak-break for the loser is always safe to do here: it is a direct
	// UPDATE, idempotent, no projection drift.
	switch o.Winner {
	case 1:
		if o.RightHost != 0 {
			if err := s.st.BreakPkStreak(ctx, o.RightHost); err != nil {
				logErr("break streak "+fmtID(o.RightHost), err)
			}
		}
		return s.recordSide(ctx, o, true)
	case 2:
		if o.LeftHost != 0 {
			if err := s.st.BreakPkStreak(ctx, o.LeftHost); err != nil {
				logErr("break streak "+fmtID(o.LeftHost), err)
			}
		}
		return s.recordSide(ctx, o, false)
	}
	// Draw: nobody won, nobody lost; no streak movement.
	return nil
}

// recordSide writes the win row + streak roll + any owed rungs for one host.
// All in one transaction so a failure past the point of the insert cannot
// leave a pk_wins row without the streak bump.
func (s *Service) recordSide(ctx context.Context, o broadcast.PkOutcome, leftWon bool) error {
	var win store.PkWin
	if leftWon {
		win = store.PkWin{
			ID: s.ids(), UserID: o.LeftHost, OpponentID: o.RightHost,
			PkID: o.PkID, Round: o.Round, RoomID: o.LeftRoomID,
			DurationSec:      o.DurationSec,
			ReceivedCoins:    o.LeftReceivedCoins,
			SentCoins:        o.LeftSentCoins,
			ReceivedDiamonds: o.LeftReceivedDiamonds,
		}
	} else {
		win = store.PkWin{
			ID: s.ids(), UserID: o.RightHost, OpponentID: o.LeftHost,
			PkID: o.PkID, Round: o.Round, RoomID: o.RightRoomID,
			DurationSec:      o.DurationSec,
			ReceivedCoins:    o.RightReceivedCoins,
			SentCoins:        o.RightSentCoins,
			ReceivedDiamonds: o.RightReceivedDiamonds,
		}
	}
	if win.UserID == 0 {
		return nil
	}
	win.WonAt = time.Now().UTC()

	// Check the eligibility gates against the live ladder. The gate test is
	// the one for the stage the host is WORKING ON (the next rung up); once
	// a win is counted, grantLevels decides how many rungs to pay out.
	ladder, err := s.Ladder(ctx)
	if err != nil {
		return err
	}
	cur, err := s.st.GetPkStreak(ctx, win.UserID)
	if err != nil {
		return err
	}
	nextRung := nextStageGate(ladder, cur.LifetimeWins)
	eligible := true
	if nextRung != nil {
		if win.ReceivedCoins < nextRung.MinReceivedCoins {
			eligible = false
		}
		if nextRung.MinSentCoins > 0 && win.SentCoins < nextRung.MinSentCoins {
			eligible = false
		}
	}

	tx, err := s.st.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	inserted, err := s.st.InsertPkWin(ctx, tx, win)
	if err != nil {
		return err
	}
	if !inserted {
		// Replay of finishPk after a restart. Everything below ran the first
		// time, so leave it alone.
		return tx.Commit(ctx)
	}
	if !eligible {
		// Win kept in the log for audit but streak/grading skipped.
		return tx.Commit(ctx)
	}
	fresh, err := s.st.ApplyPkWinStreak(ctx, tx, win.UserID, win.WonAt)
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	// Grading runs outside the win transaction so a ladder bug cannot stop
	// the win from being recorded. Idempotency keys collide if a parallel
	// sweeper gets here first — nothing pays twice.
	if err := s.gradeTo(ctx, ladder, win.UserID, fresh.LifetimeWins); err != nil {
		logErr("grade after win "+fmtID(win.UserID), err)
	}
	return nil
}

// nextStageGate returns the lowest rung the host has NOT yet cleared, so the
// min_received_coins / min_sent_coins on that rung is the gate the next win
// has to pass. Returns nil when the top is reached (no further gate; the
// win still records, but nothing new pays).
func nextStageGate(ladder []store.PkRankLevel, wins int) *store.PkRankLevel {
	for i := range ladder {
		if wins < ladder[i].WinsAtLeast {
			return &ladder[i]
		}
	}
	return nil
}

// Grade grants every rung this host has cleared and not been paid for, then
// records the rung they stand on. Safe to call from anywhere: each grant is
// one transaction keyed on idem_key, so the loser of a race inserts nothing
// and pays nothing.
func (s *Service) Grade(ctx context.Context, userID int64) error {
	ladder, err := s.Ladder(ctx)
	if err != nil || len(ladder) == 0 {
		return err
	}
	cur, err := s.st.GetPkStreak(ctx, userID)
	if err != nil {
		return err
	}
	return s.gradeTo(ctx, ladder, userID, cur.LifetimeWins)
}

// gradeTo runs grantLevel for every rung `wins` has cleared.
func (s *Service) gradeTo(ctx context.Context, ladder []store.PkRankLevel, userID int64, wins int) error {
	if wins < 1 {
		return nil
	}
	standing := StandingOf(ladder, wins)
	if standing.Level == 0 {
		return nil
	}
	granted, err := s.st.GrantedPkRankLevelIDs(ctx, s.st.Pool(), userID)
	if err != nil {
		return err
	}
	now, err := s.st.DBNow(ctx)
	if err != nil {
		return err
	}
	for i := 0; i < standing.Level; i++ {
		level := ladder[i]
		if _, done := granted[level.ID]; done {
			continue
		}
		if err := s.grantLevel(ctx, level, i+1, userID, wins, now); err != nil {
			return err
		}
	}
	// Only moves forward: a ladder edit that lowers someone's computed level
	// never rewrites the "reached" stamp of a level they already cleared.
	return s.st.SetPkStreakLevel(ctx, s.st.Pool(), userID, standing.LevelID, standing.Level)
}

// Logger shim so the slog import stays referenced by this file even when
// trimmed by vet; evaluate.go uses logErr everywhere real.
var _ = slog.Default

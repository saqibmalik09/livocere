package pkrank

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"xani.dev/identity/internal/broadcast"
	"xani.dev/identity/internal/store"
)

// Result / skip_reason / end_reason values persisted on pk_wins and shown
// on the host profile and the admin match log. Keep the strings stable —
// the app paints them as-is when it does not have a copy key.
const (
	ResultWin        = "win"
	ResultLoss       = "loss"
	ResultDraw       = "draw"
	ResultCancelled  = "cancelled"
	SkipTooShort     = "too_short"
	SkipCancelled    = "cancelled"
	SkipOpponentLeft = "opponent_left"
	SkipDraw         = "draw"
	SkipLoss         = "loss"
	SkipGiftMin      = "gift_min"
	SkipNotRandom    = "not_random"
	SkipDisabled     = "disabled"
	EndStopped       = "stopped"
	EndHostLeft      = "host_left"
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
	if s == nil {
		return
	}
	// Decouple from the caller's deadline: broadcast is holding a short
	// timer-fired context; the ledger write needs a fresh one.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := s.record(ctx, o); err != nil {
			logErr("record pk "+fmtID(o.PkID), err)
		}
	}()
}

// record writes BOTH sides of every finished PK into the match log, then
// advances the winner's streak only when the fight was a full-duration
// eligible Random PK win. Friend PK, End PK, opponent left, draw, loss and
// gift-gate miss are stored with a skip_reason so Hosts in progress and the
// profile can show why a match did not count.
func (s *Service) record(ctx context.Context, o broadcast.PkOutcome) error {
	elapsed := o.ElapsedSec
	if elapsed <= 0 && !o.StartedAt.IsZero() && !o.EndedAt.IsZero() {
		elapsed = int(o.EndedAt.Sub(o.StartedAt) / time.Second)
	}
	if elapsed < 0 {
		elapsed = 0
	}
	minDur := s.RandomDurationSec() - MinRandomDurationGrace
	if minDur < 1 {
		minDur = 1
	}
	full := elapsed >= minDur

	ladder, err := s.Ladder(ctx)
	if err != nil {
		return err
	}

	// A cancelled / too-short / friend fight is not a ranked loss, so it
	// must not break the daily streak. Only a full-duration Random defeat does.
	if o.Random && full {
		switch o.Winner {
		case 1:
			if o.RightHost != 0 {
				if err := s.st.BreakPkStreak(ctx, o.RightHost); err != nil {
					logErr("break streak "+fmtID(o.RightHost), err)
				}
			}
		case 2:
			if o.LeftHost != 0 {
				if err := s.st.BreakPkStreak(ctx, o.LeftHost); err != nil {
					logErr("break streak "+fmtID(o.LeftHost), err)
				}
			}
		}
	}

	if err := s.recordHost(ctx, o, true, elapsed, full, ladder); err != nil {
		return err
	}
	return s.recordHost(ctx, o, false, elapsed, full, ladder)
}

func (s *Service) recordHost(ctx context.Context, o broadcast.PkOutcome, left bool, elapsed int, full bool, ladder []store.PkRankLevel) error {
	var win store.PkWin
	if left {
		win = store.PkWin{
			ID: s.ids(), UserID: o.LeftHost, OpponentID: o.RightHost,
			PkID: o.PkID, Round: o.Round, RoomID: o.LeftRoomID,
			DurationSec:      o.DurationSec,
			ElapsedSec:       elapsed,
			ReceivedCoins:    o.LeftReceivedCoins,
			SentCoins:        o.LeftSentCoins,
			ReceivedDiamonds: o.LeftReceivedDiamonds,
			EndReason:        o.EndReason,
		}
	} else {
		win = store.PkWin{
			ID: s.ids(), UserID: o.RightHost, OpponentID: o.LeftHost,
			PkID: o.PkID, Round: o.Round, RoomID: o.RightRoomID,
			DurationSec:      o.DurationSec,
			ElapsedSec:       elapsed,
			ReceivedCoins:    o.RightReceivedCoins,
			SentCoins:        o.RightSentCoins,
			ReceivedDiamonds: o.RightReceivedDiamonds,
			EndReason:        o.EndReason,
		}
	}
	if win.UserID == 0 {
		return nil
	}
	win.WonAt = time.Now().UTC()

	cycle := s.CurrentCycle()
	cur, err := s.st.GetPkStreak(ctx, win.UserID)
	if err != nil {
		return err
	}
	// Settle a parked previous cycle before we classify this fight, so a
	// win is graded against today's ladder, not yesterday's leftover.
	if cur.CycleNo < cycle && cur.LifetimeWins > 0 {
		if err := s.SettleUser(ctx, win.UserID, cycle); err != nil {
			return err
		}
		if cur, err = s.st.GetPkStreak(ctx, win.UserID); err != nil {
			return err
		}
	}

	won := (o.Winner == 1 && left) || (o.Winner == 2 && !left)
	var gate *store.PkRankLevel
	if o.Random && full && won {
		gate = nextStageGate(ladder, cur.LifetimeWins)
	}
	cl := classifySide(full, o.EndReason, o.Winner, left, win.ReceivedDiamonds, win.SentCoins, gate)
	if !o.Random {
		cl.counted = false
		cl.skip = SkipNotRandom
		cl.needRecv, cl.needSent = 0, 0
	} else if cl.counted && !s.Enabled() {
		cl.counted = false
		cl.skip = SkipDisabled
	}
	win.Result = cl.result
	win.Counted = cl.counted
	win.SkipReason = cl.skip
	win.GateNeedReceived = cl.needRecv
	win.GateNeedSent = cl.needSent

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
		return tx.Commit(ctx)
	}
	if err := s.st.EnsurePkStreak(ctx, tx, win.UserID); err != nil {
		return err
	}
	if !win.Counted {
		return tx.Commit(ctx)
	}
	fresh, err := s.st.ApplyPkWinStreak(ctx, tx, win.UserID, win.WonAt, cycle)
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	if err := s.gradeTo(ctx, ladder, win.UserID, fresh.LifetimeWins); err != nil {
		logErr("grade after win "+fmtID(win.UserID), err)
	}
	return nil
}

type classed struct {
	result   string
	skip     string
	counted  bool
	needRecv int64
	needSent int64
}

func classifySide(full bool, endReason string, winner int, left bool, recv, sent int64, gate *store.PkRankLevel) classed {
	if !full {
		out := classed{result: ResultCancelled, skip: SkipTooShort}
		switch endReason {
		case EndStopped:
			out.skip = SkipCancelled
		case EndHostLeft:
			out.skip = SkipOpponentLeft
		}
		return out
	}
	won := (winner == 1 && left) || (winner == 2 && !left)
	if !won {
		if winner == 0 {
			return classed{result: ResultDraw, skip: SkipDraw}
		}
		return classed{result: ResultLoss, skip: SkipLoss}
	}
	out := classed{result: ResultWin, counted: true}
	if gate == nil {
		return out
	}
	if recv < gate.MinReceivedCoins {
		out.counted = false
		out.skip = SkipGiftMin
		out.needRecv = gate.MinReceivedCoins
	}
	if gate.MinSentCoins > 0 && sent < gate.MinSentCoins {
		out.counted = false
		out.skip = SkipGiftMin
		out.needSent = gate.MinSentCoins
	}
	return out
}

func matchReasonText(w store.PkWin, configuredDur int) string {
	need := w.DurationSec
	if need <= 0 {
		need = configuredDur
	}
	if w.Counted {
		return "Counted as a win."
	}
	switch w.SkipReason {
	case SkipTooShort:
		return "Ended after " + fmtDur(w.ElapsedSec) + "; Random PK must run " + fmtDur(need) + "."
	case SkipCancelled:
		return "Ended early (End PK) after " + fmtDur(w.ElapsedSec) + "; Random PK must run " + fmtDur(need) + "."
	case SkipOpponentLeft:
		return "Opponent left the live after " + fmtDur(w.ElapsedSec) + "; Random PK must run " + fmtDur(need) + "."
	case SkipDraw:
		return "Draw — only a win counts."
	case SkipLoss:
		return "Loss — only a win counts."
	case SkipNotRandom:
		return "Friend PK — only Random PK counts toward ranking."
	case SkipDisabled:
		return "PK ranking is turned off — match recorded, not counted."
	case SkipGiftMin:
		parts := make([]string, 0, 2)
		if w.GateNeedReceived > 0 {
			parts = append(parts, "need "+fmtInt(w.GateNeedReceived)+" diamonds received (got "+fmtInt(w.ReceivedDiamonds)+")")
		}
		if w.GateNeedSent > 0 {
			parts = append(parts, "need "+fmtInt(w.GateNeedSent)+" coins sent (got "+fmtInt(w.SentCoins)+")")
		}
		if len(parts) == 0 {
			return "Win did not meet this stage's gift gate."
		}
		out := "Win not counted: " + parts[0]
		if len(parts) > 1 {
			out += "; " + parts[1]
		}
		return out + "."
	}
	if w.Result == ResultCancelled {
		return "Match cancelled — not counted."
	}
	return "Not counted."
}

func fmtDur(sec int) string {
	if sec < 0 {
		sec = 0
	}
	if sec < 60 {
		return strconv.Itoa(sec) + "s"
	}
	m, r := sec/60, sec%60
	if r == 0 {
		return strconv.Itoa(m) + "m"
	}
	return strconv.Itoa(m) + "m " + strconv.Itoa(r) + "s"
}

func fmtInt(n int64) string {
	return strconv.FormatInt(n, 10)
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

// Grade settles any finished cycle this host is still parked on, then records
// the stage they currently stand on. Safe to call from anywhere and safe to
// race: the settlement grant is keyed per cycle, so the loser inserts nothing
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
	// A host who stopped playing mid-cycle is paid here the first time
	// anything touches them again (their own dashboard read, or the sweeper).
	if cycle := s.CurrentCycle(); cur.CycleNo < cycle && cur.LifetimeWins > 0 {
		if err := s.SettleUser(ctx, userID, cycle); err != nil {
			return err
		}
		if cur, err = s.st.GetPkStreak(ctx, userID); err != nil {
			return err
		}
	}
	return s.gradeTo(ctx, ladder, userID, cur.LifetimeWins)
}

// gradeTo records the stage `wins` has reached. It pays nothing: under cycle
// settlement a stage is worth one reward at the end of the cycle, so the only
// job here is keeping the standing the app draws in step with the wins.
func (s *Service) gradeTo(ctx context.Context, ladder []store.PkRankLevel, userID int64, wins int) error {
	if wins < 1 {
		return nil
	}
	standing := StandingOf(ladder, wins)
	if standing.Level == 0 {
		return nil
	}
	// Only moves forward within a cycle: a ladder edit that lowers someone's
	// computed level never rewrites the "reached" stamp of a stage they
	// already cleared. The cycle reset puts level_no back to 0.
	return s.st.SetPkStreakLevel(ctx, s.st.Pool(), userID, standing.LevelID, standing.Level)
}

// Logger shim so the slog import stays referenced by this file even when
// trimmed by vet; evaluate.go uses logErr everywhere real.
var _ = slog.Default

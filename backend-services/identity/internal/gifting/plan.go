package gifting

import (
	"encoding/json"
	"fmt"

	gstore "xani.dev/identity/internal/gifting/store"
	idstore "xani.dev/identity/internal/store"
)

// Plan is the fully computed distribution of one gift: every row the ledger
// will carry plus the totals the fact records.
type Plan struct {
	Value            int64 // distributable value (conversion applied to coins)
	ReceiverDiamonds int64
	PlatformDiamonds int64
	// PlatformValue is PlatformDiamonds before the floor-to-diamonds
	// conversion: the exact Value-unit slice the platform was given, so a
	// random-reward draw can clamp against it without a lossy inverse
	// conversion.
	PlatformValue int64
	ShareDiamonds int64
	CashbackCoins int64
	Rows          []gstore.Allocation
	// Participants is the receiver chain snapshot (depth 0 = receiver).
	Participants []gstore.Participant
}

// Money conversions. Integer math, floor at every step; the remainder row
// absorbs rounding so the plan always sums to Value exactly.
func coinsToValue(coins int64, c gstore.Conversion) int64 {
	return coins * c.CoinValueNum / c.CoinValueDen
}

func valueToDiamonds(v int64, c gstore.Conversion) int64 {
	return v * c.ValueDiamondNum / c.ValueDiamondDen
}

func valueToCoins(v int64, c gstore.Conversion) int64 {
	return v * c.CoinValueDen / c.CoinValueNum
}

// calcNote is the per-row explanation stored in distribution_ledger.calc.
type calcNote struct {
	Rule     string `json:"rule,omitempty"`
	Reason   string `json:"reason,omitempty"`
	Fallback string `json:"fallback,omitempty"`
	Depth    int    `json:"depth,omitempty"`
	RoleID   int16  `json:"role_id,omitempty"`
	Capped   bool   `json:"capped,omitempty"`
	Original int64  `json:"original,omitempty"`
}

func calc(n calcNote) json.RawMessage {
	b, _ := json.Marshal(n)
	return b
}

// BuildPlan turns the resolved distribution into ledger rows for this
// context. platformID is the platform account (0 = unassigned: the row is
// still written so the money is accounted; the settler pays it when an
// account exists).
func BuildPlan(c Context, d ResolvedDistribution, conv gstore.Conversion, platformID int64, idem string, chainFacts map[int64]Party) Plan {
	p := Plan{Value: coinsToValue(c.Coins, conv)}
	remaining := p.Value
	receiverRole := c.Receiver.PrimaryRole
	chain := c.Receiver.Chain

	// Chain snapshot (depth 0 = receiver, then uplines nearest first).
	p.Participants = append(p.Participants, gstore.Participant{Side: 1, Depth: 0, UserID: c.Receiver.ID, RoleID: receiverRole, MembershipID: c.Receiver.MembershipID})
	for _, n := range chain {
		p.Participants = append(p.Participants, gstore.Participant{Side: 1, Depth: int16(n.Depth), UserID: n.UserID, RoleID: n.RoleID, MembershipID: n.MembershipID})
	}
	p.Participants = append(p.Participants, gstore.Participant{Side: 2, Depth: 0, UserID: c.Sender.ID, RoleID: c.Sender.PrimaryRole, MembershipID: c.Sender.MembershipID})

	take := func(a Allocation, bps int) int64 {
		var v int64
		if a.Fixed > 0 {
			v = a.Fixed
		} else {
			v = p.Value * int64(bps) / 10_000
		}
		if v > remaining {
			v = remaining
		}
		if v < 0 {
			v = 0
		}
		return v
	}

	addReceiver := func(v int64, a Allocation, note calcNote) {
		if v <= 0 {
			return
		}
		dia := valueToDiamonds(v, conv)
		if a.MaxDiamonds > 0 && dia > a.MaxDiamonds {
			note.Capped, note.Original = true, dia
			dia = a.MaxDiamonds
		}
		p.ReceiverDiamonds += dia
		remaining -= v
		p.Rows = append(p.Rows, gstore.Allocation{
			Target: a.Target, Relation: RelationSelf, BeneficiaryID: c.Receiver.ID, BeneficiaryRoleID: receiverRole,
			Bps: a.Bps, Fixed: a.Fixed, Value: v, Diamonds: dia, Idem: fmt.Sprintf("giftr:%s:%d", idem, len(p.Rows)),
			Inline: true, WalletKind: idstore.WalletGiftReceived, Note: "Gift received", Calc: calc(note),
		})
	}
	addPlatform := func(v int64, a Allocation, note calcNote) {
		if v <= 0 {
			return
		}
		dia := valueToDiamonds(v, conv)
		p.PlatformDiamonds += dia
		p.PlatformValue += v
		remaining -= v
		p.Rows = append(p.Rows, gstore.Allocation{
			Target: a.Target, Relation: RelationPlatform, BeneficiaryID: platformID,
			Bps: a.Bps, Fixed: a.Fixed, Value: v, Diamonds: dia, Idem: fmt.Sprintf("giftp:%s:%d", idem, len(p.Rows)),
			Inline: platformID > 0, LedgerOnly: true, WalletKind: idstore.WalletPlatformCut, Note: "Platform share", Calc: calc(note),
		})
	}
	skip := func(a Allocation, v int64, note calcNote) {
		p.Rows = append(p.Rows, gstore.Allocation{
			Target: a.Target, Relation: RelationUpline, Bps: a.Bps, Fixed: a.Fixed, Value: v, Skipped: true,
			Idem: fmt.Sprintf("gifts:%s:%d", idem, len(p.Rows)), Calc: calc(note),
		})
	}
	fallback := func(a Allocation, v int64, reason string) {
		note := calcNote{Rule: a.Target, Reason: reason, Fallback: a.Fallback}
		switch a.Fallback {
		case FallbackReceiver:
			addReceiver(v, a, note)
		case FallbackSkip:
			skip(a, v, note)
		default:
			note.Fallback = FallbackPlatform
			addPlatform(v, a, note)
		}
	}
	addUpline := func(a Allocation, n ChainNode, v int64, note calcNote) {
		if v <= 0 {
			return
		}
		if f, ok := chainFacts[n.UserID]; ok && len(a.Qualify) > 0 && !qualifies(a.Qualify, c, f) {
			fallback(a, v, ReasonUplineUnqualified)
			return
		}
		dia := valueToDiamonds(v, conv)
		if a.MaxDiamonds > 0 && dia > a.MaxDiamonds {
			note.Capped, note.Original = true, dia
			dia = a.MaxDiamonds
		}
		p.ShareDiamonds += dia
		remaining -= v
		rel := RelationUpline
		if n.Depth == 1 {
			rel = RelationDirect
		}
		note.Depth, note.RoleID = n.Depth, n.RoleID
		p.Rows = append(p.Rows, gstore.Allocation{
			Target: a.Target, Relation: rel, Depth: int16(n.Depth), BeneficiaryID: n.UserID, BeneficiaryRoleID: n.RoleID,
			Bps: a.Bps, Fixed: a.Fixed, Value: v, Diamonds: dia, Idem: fmt.Sprintf("gifta:%s:%d", idem, len(p.Rows)),
			Inline: false, WalletKind: WalletGiftShare, Calc: calc(note),
		})
	}

	for _, a := range d.Allocations {
		switch a.Target {
		case TargetReceiver:
			addReceiver(take(a, a.Bps), a, calcNote{Rule: a.Target})
		case TargetPlatform:
			addPlatform(take(a, a.Bps), a, calcNote{Rule: a.Target})
		case TargetSender:
			v := take(a, a.Bps)
			if v <= 0 {
				continue
			}
			coins := valueToCoins(v, conv)
			remaining -= v
			p.CashbackCoins += coins
			p.Rows = append(p.Rows, gstore.Allocation{
				Target: a.Target, Relation: RelationSelf, BeneficiaryID: c.Sender.ID, BeneficiaryRoleID: c.Sender.PrimaryRole,
				Bps: a.Bps, Fixed: a.Fixed, Value: v, Coins: coins, Idem: fmt.Sprintf("giftc:%s:%d", idem, len(p.Rows)),
				Inline: true, WalletKind: WalletGiftCashback, Note: "Gift cashback", Calc: calc(calcNote{Rule: a.Target}),
			})
		case TargetDirectUpline:
			v := take(a, a.Bps)
			if len(chain) == 0 {
				fallback(a, v, ReasonNoUpline)
				continue
			}
			addUpline(a, chain[0], v, calcNote{Rule: a.Target})
		case TargetUplineRole:
			v := take(a, a.Bps)
			var hit *ChainNode
			for i := range chain {
				if chain[i].RoleID == a.RoleID {
					hit = &chain[i]
					break
				}
			}
			if hit == nil {
				fallback(a, v, ReasonNoUpline)
				continue
			}
			addUpline(a, *hit, v, calcNote{Rule: a.Target})
		case TargetUplineDepth:
			v := take(a, a.Bps)
			if a.Depth < 1 || a.Depth > len(chain) {
				fallback(a, v, ReasonNoUpline)
				continue
			}
			addUpline(a, chain[a.Depth-1], v, calcNote{Rule: a.Target})
		case TargetAnyUpline:
			for i, bps := range a.BpsByDepth {
				if bps <= 0 {
					continue
				}
				slice := Allocation{Target: a.Target, Bps: bps, Asset: a.Asset, Fallback: a.Fallback, Qualify: a.Qualify, MaxDiamonds: a.MaxDiamonds}
				v := take(slice, bps)
				if i >= len(chain) {
					fallback(slice, v, ReasonNoUpline)
					continue
				}
				addUpline(slice, chain[i], v, calcNote{Rule: a.Target})
			}
		case TargetPkWinner, TargetPkLoser:
			// P1: the PK result is not known at send time; the slice follows
			// the fallback and the row records why. P3 settles at PK end.
			v := take(a, a.Bps)
			fallback(a, v, "PK_RESULT_PENDING")
		}
	}

	// Remainder absorbs rounding and unallocated value.
	if remaining > 0 {
		rem := Allocation{Target: TargetPlatform}
		note := calcNote{Rule: "remainder"}
		if d.Remainder == FallbackReceiver {
			rem.Target = TargetReceiver
			addReceiver(remaining, rem, note)
		} else {
			addPlatform(remaining, rem, note)
		}
	}
	return p
}

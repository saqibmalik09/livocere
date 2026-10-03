package rewards

// Threshold state machine. Transitions are forward-only; anything not
// listed here is rejected by Transition and therefore never written.
//
//	REACHED    → BLOCKED | ELIGIBLE | SUPERSEDED | EXPIRED
//	BLOCKED    → ELIGIBLE | SUPERSEDED | EXPIRED
//	ELIGIBLE   → ISSUED | CLAIMABLE | BLOCKED | CANCELLED
//	CLAIMABLE  → CLAIMED | EXPIRED | CANCELLED
//	ISSUED     → REVERSED
//	CLAIMED    → REVERSED
var allowed = map[string][]string{
	StReached:   {StBlocked, StEligible, StSuperseded, StExpired},
	StBlocked:   {StEligible, StSuperseded, StExpired},
	StEligible:  {StIssued, StClaimable, StBlocked, StCancelled},
	StClaimable: {StClaimed, StExpired, StCancelled},
	StIssued:    {StReversed},
	StClaimed:   {StReversed},
}

// Transition reports whether from → to is a legal step.
func Transition(from, to string) bool {
	for _, t := range allowed[from] {
		if t == to {
			return true
		}
	}
	return false
}

// pendingStates are the unresolved ones an evaluation may still move.
var pendingStates = []string{StReached, StBlocked, StEligible}

// terminal reports whether no further automatic step exists.
func terminal(st string) bool {
	switch st {
	case StExpired, StSuperseded, StCancelled, StReversed:
		return true
	}
	return false
}

// userStatus maps machine states to what a person sees.
//
//	Pending   earned, not yet in the wallet
//	Added     issued
//	Claimable / Claimed / Expired
func userStatus(ledgerStatus string) string {
	switch ledgerStatus {
	case LedIssued:
		return "added"
	case LedClaimable:
		return "claimable"
	case LedClaimed:
		return "claimed"
	case LedExpired:
		return "expired"
	case LedCancelled:
		return "cancelled"
	}
	return "pending"
}

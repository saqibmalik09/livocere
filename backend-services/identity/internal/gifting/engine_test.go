package gifting

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	gstore "xani.dev/identity/internal/gifting/store"
)

func testCatalog() *catalogIndex {
	return indexCatalog(gstore.Catalog{
		Categories: []gstore.Category{
			{ID: 1, Title: "Classic", Status: 1},
			{ID: 2, Title: "Luxury", Status: 1},
			{ID: 3, Title: "Super cars", ParentID: 2, Status: 1},
		},
		Gifts: []gstore.Gift{
			{ID: 10, CategoryID: 1, CategoryIDs: []int64{1}, Title: "Rose", CoinPrice: 1, Status: 1},
			{ID: 20, CategoryID: 3, CategoryIDs: []int64{3, 1}, Title: "Ferrari", CoinPrice: 1000, Status: 1},
		},
		Version: 7, Rev: 1,
	})
}

func body(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func ptr[T any](v T) *T { return &v }

func TestScopeChainWalksLinksAndParents(t *testing.T) {
	idx := testCatalog()
	chain := idx.scopeChain(20)
	want := []scopeKey{{ScopeGift, 20}, {ScopeCategory, 3}, {ScopeCategory, 2}, {ScopeCategory, 1}, {ScopeGlobal, 0}}
	if len(chain) != len(want) {
		t.Fatalf("chain %v", chain)
	}
	for i := range want {
		if chain[i] != want[i] {
			t.Fatalf("chain[%d] = %v want %v", i, chain[i], want[i])
		}
	}
}

func TestResolveFieldByField(t *testing.T) {
	rs := &ruleSet{cat: testCatalog(), elig: map[scopeKey][]rule{}, dist: map[scopeKey][]rule{}}
	global := EligibilityBody{MaxCount: ptr(50), AllowSelf: ptr(false), Conditions: &[]Condition{{Type: CondSenderLevel, Op: OpGte, Value: 1}}}
	luxury := EligibilityBody{MaxCount: ptr(5)}
	ferrari := EligibilityBody{Conditions: &[]Condition{{Type: CondSenderLevel, Op: OpGte, Value: 10}}}
	rs.elig[scopeKey{ScopeGlobal, 0}] = []rule{{VersionID: 1, Elig: &global}}
	rs.elig[scopeKey{ScopeCategory, 2}] = []rule{{VersionID: 2, Elig: &luxury}}
	rs.elig[scopeKey{ScopeGift, 20}] = []rule{{VersionID: 3, Elig: &ferrari}}

	e := rs.resolveEligibility(20, Defaults{MaxCount: 99})
	if e.MaxCount != 5 {
		t.Fatalf("max_count inherited from Luxury: got %d", e.MaxCount)
	}
	if e.AllowSelf {
		t.Fatal("allow_self inherited from global")
	}
	if len(e.Conditions) != 1 || e.Conditions[0].Value != 10 {
		t.Fatalf("conditions from gift scope: %+v", e.Conditions)
	}
	if e.VersionID != 3 {
		t.Fatalf("pinned version should be most specific: %d", e.VersionID)
	}
	if e.Sources["max_count"] != 2 || e.Sources["allow_self"] != 1 {
		t.Fatalf("sources %+v", e.Sources)
	}
	// Rose only sees global.
	r := rs.resolveEligibility(10, Defaults{MaxCount: 99})
	if r.MaxCount != 50 || r.VersionID != 1 {
		t.Fatalf("rose: %+v", r)
	}
}

func TestResolveDistributionCategoryExcept(t *testing.T) {
	rs := &ruleSet{cat: testCatalog(), elig: map[scopeKey][]rule{}, dist: map[scopeKey][]rule{}}
	global := DistributionBody{Allocations: &[]Allocation{{Target: TargetReceiver, Bps: 9000, Asset: AssetDiamonds}}}
	except := DistributionBody{Allocations: &[]Allocation{{Target: TargetReceiver, Bps: 7000, Asset: AssetDiamonds}}}
	rs.dist[scopeKey{ScopeGlobal, 0}] = []rule{{VersionID: 1, Dist: &global}}
	rs.distExcept = []rule{{VersionID: 2, Scope: scopeKey{ScopeCategoryExcept, 2}, Dist: &except}}

	// Ferrari (20) sits under Luxury (2) via Super cars (3): excluded, so it
	// falls through to the global rule.
	ferrari := rs.resolveDistribution(20, Defaults{})
	if ferrari.VersionID != 1 || ferrari.Allocations[0].Bps != 9000 {
		t.Fatalf("excluded gift must fall through to global: %+v", ferrari)
	}
	// Rose (10) is only in Classic (1): the except rule applies and wins over global.
	rose := rs.resolveDistribution(10, Defaults{})
	if rose.VersionID != 2 || rose.Allocations[0].Bps != 7000 {
		t.Fatalf("non-excluded gift must use the except rule: %+v", rose)
	}

	// A category rule stays more specific than an except rule.
	classic := DistributionBody{Allocations: &[]Allocation{{Target: TargetReceiver, Bps: 8000, Asset: AssetDiamonds}}}
	rs.dist[scopeKey{ScopeCategory, 1}] = []rule{{VersionID: 3, Dist: &classic}}
	rose2 := rs.resolveDistribution(10, Defaults{})
	if rose2.VersionID != 3 || rose2.Allocations[0].Bps != 8000 {
		t.Fatalf("category rule must beat the except rule: %+v", rose2)
	}
}

func TestEvaluateReasons(t *testing.T) {
	idx := testCatalog()
	base := Context{Now: time.Now(), Sender: Party{ID: 1, Roles: []int16{5}, Level: 2}, Receiver: Party{ID: 2, Roles: []int16{7}}, GiftID: 20, Count: 1, Coins: 1000, LiveMode: ModeVideo, LiveRole: LiveRoleHost}
	e := ResolvedEligibility{AllowSelf: true, MaxCount: 99}

	if st := Evaluate(base, e, idx); !st.Allowed {
		t.Fatalf("default allows: %+v", st)
	}
	e2 := e
	e2.Pairs = []RolePair{{SenderRoles: []int16{9}, ReceiverRoles: nil}}
	if st := Evaluate(base, e2, idx); st.Allowed || st.Reason != ReasonPairDenied {
		t.Fatalf("pair: %+v", st)
	}
	e3 := e
	e3.LiveModes = []string{"audio"}
	if st := Evaluate(base, e3, idx); st.Reason != ReasonModeNotAllowed {
		t.Fatalf("mode: %+v", st)
	}
	e4 := e
	e4.Conditions = []Condition{{Type: CondSenderLevel, Op: OpGte, Value: 5}}
	if st := Evaluate(base, e4, idx); st.Reason != ReasonLevelTooLow || st.Text == "" {
		t.Fatalf("level: %+v", st)
	}
	e5 := e
	e5.RoomTypes = []string{"pk"}
	if st := Evaluate(base, e5, idx); st.Reason != ReasonPkOnly {
		t.Fatalf("pk only: %+v", st)
	}
	e6 := e
	e6.DailyCapCoins = 1500
	c6 := base
	c6.SenderGiftTodayCoins = 1000
	if st := Evaluate(c6, e6, idx); st.Reason != ReasonDailyCap {
		t.Fatalf("daily cap: %+v", st)
	}
	e7 := e
	e7.HideWhenLocked = true
	e7.AllowSelf = false
	c7 := base
	c7.Receiver = c7.Sender
	if st := Evaluate(c7, e7, idx); st.Allowed || !st.Hidden || st.Reason != ReasonSelfGift {
		t.Fatalf("self hidden: %+v", st)
	}
	b := base
	b.Blocked = true
	if st := Evaluate(b, e, idx); st.Reason != ReasonBlocked {
		t.Fatalf("blocked: %+v", st)
	}
	e8 := e
	e8.Conditions = []Condition{{Type: CondGiftCategory, Values: []int64{2}}}
	if st := Evaluate(base, e8, idx); !st.Allowed {
		t.Fatalf("ferrari is under Luxury via parent: %+v", st)
	}
}

func TestBuildPlanSumsExactly(t *testing.T) {
	conv := gstore.Conversion{Version: 1, CoinValueNum: 1, CoinValueDen: 1, ValueDiamondNum: 1, ValueDiamondDen: 1}
	c := Context{
		Sender: Party{ID: 1, PrimaryRole: 3}, Coins: 1001,
		Receiver: Party{ID: 2, PrimaryRole: 4, MembershipID: 40, Chain: []ChainNode{
			{UserID: 100, RoleID: 5, MembershipID: 50, Depth: 1},
			{UserID: 200, RoleID: 6, MembershipID: 60, Depth: 2},
		}},
	}
	d := ResolvedDistribution{Remainder: FallbackPlatform, Allocations: []Allocation{
		{Target: TargetReceiver, Bps: 7000},
		{Target: TargetSender, Bps: 200},
		{Target: TargetDirectUpline, Bps: 500, Fallback: FallbackPlatform},
		{Target: TargetUplineRole, RoleID: 6, Bps: 300, Fallback: FallbackPlatform},
		{Target: TargetUplineDepth, Depth: 3, Bps: 100, Fallback: FallbackReceiver},
		{Target: TargetAnyUpline, BpsByDepth: []int{100, 100, 100}, Fallback: FallbackSkip},
		{Target: TargetPkWinner, Bps: 100, Fallback: FallbackPlatform},
	}}
	p := BuildPlan(c, d, conv, 999, "k", nil)
	if p.Value != 1001 {
		t.Fatalf("value %d", p.Value)
	}
	var sum int64
	var skipped int
	for _, r := range p.Rows {
		if r.Skipped {
			skipped++
			continue
		}
		sum += r.Value
	}
	if sum != p.Value {
		t.Fatalf("rows sum %d != value %d", sum, p.Value)
	}
	if skipped != 1 {
		t.Fatalf("any_upline depth 3 should be skipped once, got %d", skipped)
	}
	// 70% receiver + 1% depth-3 fallback to receiver (100 bps) = 700 + 10 = 710.
	if p.ReceiverDiamonds != 700+10 {
		t.Fatalf("receiver diamonds %d", p.ReceiverDiamonds)
	}
	if p.CashbackCoins != 20 {
		t.Fatalf("cashback %d", p.CashbackCoins)
	}
	// Shares: direct 50 + role6 30 + any depth1 10 + any depth2 10 = 100.
	if p.ShareDiamonds != 100 {
		t.Fatalf("shares %d", p.ShareDiamonds)
	}
	// Platform: pk fallback 10 + remainder (rounding) = value - others.
	if p.PlatformDiamonds != p.Value-p.ReceiverDiamonds-int64(p.CashbackCoins)-p.ShareDiamonds {
		t.Fatalf("platform %d", p.PlatformDiamonds)
	}
	// Participants: receiver + 2 uplines + sender.
	if len(p.Participants) != 4 {
		t.Fatalf("participants %d", len(p.Participants))
	}
	// Inline vs pending.
	for _, r := range p.Rows {
		switch r.Target {
		case TargetReceiver, TargetSender, TargetPlatform, TargetPkWinner, TargetUplineDepth:
			if !r.Inline && !r.Skipped {
				t.Fatalf("%s should be inline (self/platform fallback): %+v", r.Target, r)
			}
		case TargetDirectUpline, TargetUplineRole:
			if r.Inline {
				t.Fatalf("%s should settle pending", r.Target)
			}
		}
	}
	// Idempotency keys are unique.
	seen := map[string]bool{}
	for _, r := range p.Rows {
		if seen[r.Idem] {
			t.Fatalf("duplicate idem %s", r.Idem)
		}
		seen[r.Idem] = true
	}
}

func TestBuildPlanLegacyDefault(t *testing.T) {
	rs := &ruleSet{cat: testCatalog(), elig: map[scopeKey][]rule{}, dist: map[scopeKey][]rule{}}
	d := rs.resolveDistribution(10, Defaults{ReceiverBps: 9000})
	conv := gstore.Conversion{Version: 1, CoinValueNum: 1, CoinValueDen: 1, ValueDiamondNum: 1, ValueDiamondDen: 1}
	p := BuildPlan(Context{Sender: Party{ID: 1}, Receiver: Party{ID: 2}, Coins: 10}, d, conv, 5, "k", nil)
	if p.ReceiverDiamonds != 9 || p.PlatformDiamonds != 1 || p.ShareDiamonds != 0 {
		t.Fatalf("legacy split: %+v", p)
	}
}

func TestQualifyFallsBack(t *testing.T) {
	conv := gstore.Conversion{Version: 1, CoinValueNum: 1, CoinValueDen: 1, ValueDiamondNum: 1, ValueDiamondDen: 1}
	c := Context{Sender: Party{ID: 1}, Coins: 100, Receiver: Party{ID: 2, Chain: []ChainNode{{UserID: 100, RoleID: 5, Depth: 1}}}}
	d := ResolvedDistribution{Remainder: FallbackPlatform, Allocations: []Allocation{
		{Target: TargetReceiver, Bps: 9000},
		{Target: TargetDirectUpline, Bps: 1000, Fallback: FallbackReceiver, Qualify: []Condition{{Type: CondReceiverLevel, Op: OpGte, Value: 3}}},
	}}
	facts := map[int64]Party{100: {ID: 100, Level: 1}}
	p := BuildPlan(c, d, conv, 9, "k", facts)
	if p.ReceiverDiamonds != 100 || p.ShareDiamonds != 0 {
		t.Fatalf("unqualified upline falls back to receiver: %+v", p)
	}
	facts[100] = Party{ID: 100, Level: 5}
	p = BuildPlan(c, d, conv, 9, "k", facts)
	if p.ReceiverDiamonds != 90 || p.ShareDiamonds != 10 {
		t.Fatalf("qualified upline paid: %+v", p)
	}
}

func TestConversionRounding(t *testing.T) {
	conv := gstore.Conversion{Version: 2, CoinValueNum: 1, CoinValueDen: 1, ValueDiamondNum: 7, ValueDiamondDen: 10}
	d := ResolvedDistribution{Remainder: FallbackPlatform, Allocations: []Allocation{{Target: TargetReceiver, Bps: 10000}}}
	p := BuildPlan(Context{Sender: Party{ID: 1}, Receiver: Party{ID: 2}, Coins: 15}, d, conv, 9, "k", nil)
	if p.ReceiverDiamonds != 10 { // floor(15*7/10)
		t.Fatalf("diamonds %d", p.ReceiverDiamonds)
	}
}

func TestValidateDistribution(t *testing.T) {
	cases := []struct {
		name string
		b    DistributionBody
		ok   bool
	}{
		{"receiver only", DistributionBody{Allocations: &[]Allocation{{Target: TargetReceiver, Bps: 9000}}}, true},
		{"over 100%", DistributionBody{Allocations: &[]Allocation{{Target: TargetReceiver, Bps: 9000}, {Target: TargetPlatform, Bps: 2000}}}, false},
		{"no receiver", DistributionBody{Allocations: &[]Allocation{{Target: TargetPlatform, Bps: 2000}}}, false},
		{"role needs id", DistributionBody{Allocations: &[]Allocation{{Target: TargetReceiver, Bps: 9000}, {Target: TargetUplineRole, Bps: 100}}}, false},
		{"sender in diamonds", DistributionBody{Allocations: &[]Allocation{{Target: TargetReceiver, Bps: 9000}, {Target: TargetSender, Bps: 100, Asset: AssetDiamonds}}}, false},
		{"bad remainder", DistributionBody{Remainder: ptr("sender")}, false},
		{"inherit all", DistributionBody{}, true},
	}
	for _, c := range cases {
		err := ValidateDistribution(c.b)
		if (err == nil) != c.ok {
			t.Errorf("%s: err=%v ok=%v", c.name, err, c.ok)
		}
	}
}

func TestParseRejectsUnknownFields(t *testing.T) {
	if _, err := ParseEligibility(json.RawMessage(`{"max_count": 5, "bogus": 1}`)); err == nil {
		t.Fatal("unknown field accepted")
	}
	if _, err := ParseEligibility(json.RawMessage(`{"conditions":[{"type":"TIME_WINDOW","from":"25:00","to":"01:00"}]}`)); err == nil {
		t.Fatal("bad time accepted")
	}
}

type fakeRoles map[int16]string

func (f fakeRoles) RoleTitle(id int16) string { return f[id] }

func TestSummaryIsEnglish(t *testing.T) {
	roles := fakeRoles{5: "Agency", 6: "Country Manager"}
	raw := body(t, DistributionBody{Allocations: &[]Allocation{
		{Target: TargetReceiver, Bps: 7000},
		{Target: TargetSender, Bps: 250},
		{Target: TargetUplineRole, RoleID: 5, Bps: 1000, Fallback: FallbackPlatform},
		{Target: TargetAnyUpline, BpsByDepth: []int{200, 100}, Fallback: FallbackSkip},
	}})
	s, err := Summarize(KindDistribution, raw, roles, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"70% to Receiver", "2.5% to Sender (cashback)", "10% to the receiver's upline who is Agency", "otherwise it goes to the platform", "2% to level 1, 1% to level 2", "is not paid", "whatever is left goes to the platform"} {
		if !strings.Contains(s, want) {
			t.Errorf("summary missing %q:\n%s", want, s)
		}
	}
	e := body(t, EligibilityBody{
		Pairs: &[]RolePair{{SenderRoles: nil, ReceiverRoles: []int16{6}}}, LiveModes: &[]string{"video"},
		Conditions: &[]Condition{{Type: CondSenderLevel, Op: OpGte, Value: 3}}, MaxCount: ptr(10),
	})
	s, err = Summarize(KindEligibility, e, roles, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"anyone → Country Manager", "Only in video lives", "Sender's gifting level at least 3", "Up to 10 at once"} {
		if !strings.Contains(s, want) {
			t.Errorf("eligibility summary missing %q:\n%s", want, s)
		}
	}
}

func TestVocabCoversEveryReason(t *testing.T) {
	for _, it := range Vocab().Reasons {
		if it.Text == it.Code {
			t.Errorf("reason %s has no English text", it.Code)
		}
	}
	for _, it := range Vocab().Fallbacks {
		if it.Text == it.Code {
			t.Errorf("fallback %s has no English text", it.Code)
		}
	}
}

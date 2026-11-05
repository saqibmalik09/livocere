package api

import "testing"

func TestPayrollCredit(t *testing.T) {
	beansToCoins := []exchangeRule{{
		From: "beans", To: "coins", RateBps: 20000, Enabled: true,
	}}
	cases := []struct {
		name                string
		amount              int64
		debit, credit       string
		rules               []exchangeRule
		wantC, wantD, wantB int64
		wantCur             string
	}{
		{
			name:   "same unit beans credits that unit",
			amount: 500, debit: "beans", credit: "beans",
			wantB: 500, wantCur: "beans",
		},
		{
			name:   "receiver currency is the held diamonds",
			amount: 800, debit: "beans", credit: "diamonds",
			wantD: 800, wantCur: "diamonds",
		},
		{
			name:   "different units and no rate stay on the held diamond wallet",
			amount: 1000, debit: "beans", credit: "coins",
			wantD: 1000, wantCur: "diamonds",
		},
		{
			name:   "existing debit to credit rate converts the amount",
			amount: 1000, debit: "beans", credit: "coins", rules: beansToCoins,
			wantC: 2000, wantCur: "coins",
		},
		{
			name:   "seller send already converts a diamond debit 1:1",
			amount: 40, debit: "diamonds", credit: "coins",
			wantC: 40, wantCur: "coins",
		},
		{
			name:   "zero amount credits nothing",
			amount: 0, debit: "beans", credit: "beans",
		},
		{
			name:   "unknown receiver currency falls back to held diamonds",
			amount: 15, debit: "beans", credit: "usd",
			wantD: 15, wantCur: "diamonds",
		},
		{
			name:   "disabled exchange pair is not a rate",
			amount: 1000, debit: "beans", credit: "coins",
			rules: []exchangeRule{{From: "beans", To: "coins", RateBps: 20000, Enabled: false}},
			wantD: 1000, wantCur: "diamonds",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, d, b, cur := payrollCredit(tc.amount, tc.debit, tc.credit, tc.rules)
			if c != tc.wantC || d != tc.wantD || b != tc.wantB || cur != tc.wantCur {
				t.Fatalf("credit = %d coins, %d diamonds, %d beans %q; want %d, %d, %d %q",
					c, d, b, cur, tc.wantC, tc.wantD, tc.wantB, tc.wantCur)
			}
		})
	}
}

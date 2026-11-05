package api

import (
	"math"
	"strings"
)

// payrollHeldCurrency is the unit CreateSellerPayroll locks: a WalletPayout
// diamond debit (ref sphold:{id}). The request column is diamonds.
const payrollHeldCurrency = "diamonds"

// payrollCredit prices the one credit an approved withdraw adds to the seller
// (the counterparty of the diamond hold). amount is the server-side diamond
// count. debit and credit are sellers.debit_currency and
// sellers.credit_currency. rules are the existing exchange pairs.
//
// A beans→coins (or any other) rate is used only when that pair is already
// enabled. Same unit on both settings credits the same integer. When the
// settings differ and nothing converts, the held diamonds are credited on
// the diamond wallet — no rate is invented. Seller sends already move a
// diamond amount 1:1 into the receiver currency, so that path is used only
// when the seller's debit currency is itself diamonds.
func payrollCredit(amount int64, debit, credit string, rules []exchangeRule) (coins, diamonds, beans int64, currency string) {
	if amount <= 0 {
		return 0, 0, 0, ""
	}
	debit = walletCurrency(debit)
	credit = walletCurrency(credit)
	apply := func(cur string, n int64) (int64, int64, int64, string) {
		if n <= 0 || !validWalletCurrency(cur) {
			return 0, 0, 0, ""
		}
		c, d, b := currencyDeltaAPI(cur, n)
		return c, d, b, cur
	}
	if rule := exchangeRuleFor(rules, debit, credit); rule != nil {
		if n := exchangeConverted(rule, amount); n > 0 {
			return apply(credit, n)
		}
	}
	if debit != "" && debit == credit {
		return apply(credit, amount)
	}
	if credit == payrollHeldCurrency {
		return apply(payrollHeldCurrency, amount)
	}
	if debit == payrollHeldCurrency && credit != "" {
		return apply(credit, amount)
	}
	return apply(payrollHeldCurrency, amount)
}

func walletCurrency(c string) string {
	c = strings.ToLower(strings.TrimSpace(c))
	if validWalletCurrency(c) {
		return c
	}
	return ""
}

// exchangeConverted is amount × rate, without the exchange fee. Payroll does
// not charge that fee. A rate that would overflow is treated as absent.
func exchangeConverted(rule *exchangeRule, amount int64) int64 {
	if rule == nil || rule.RateBps <= 0 || amount <= 0 {
		return 0
	}
	if amount > math.MaxInt64/rule.RateBps {
		return 0
	}
	converted, _, _ := exchangeQuote(rule, amount)
	return converted
}

package alipay

import (
	_ "embed"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
)

type alipayImportRuleOverrides struct {
	PaymentAliases   map[string]string `json:"paymentAliases"`
	DiscountSuffixes []string          `json:"discountSuffixes"`
}

type alipayLoanDisbursementRule struct {
	SourceAccount   string   `json:"sourceAccount"`
	Counterparties  []string `json:"counterparties"`
	BalanceProducts []string `json:"balanceProducts"`
	BalanceMethods  []string `json:"balanceMethods"`
	BankProducts    []string `json:"bankProducts"`
}

type alipayExpensePaymentAlias struct {
	Method  *regexp.Regexp `json:"method"`
	Account string         `json:"account"`
}

type alipayImportRules struct {
	alipayImportRuleOverrides
	AccountAliases                 map[string]string            `json:"accountAliases"`
	FallbackAccountAliases         map[string]string            `json:"fallbackAccountAliases"`
	FallbackPaymentAliases         map[string]string            `json:"fallbackPaymentAliases"`
	ExpensePaymentAliases          []alipayExpensePaymentAlias  `json:"expensePaymentAliases"`
	RepaymentAccountAliases        map[string]map[string]string `json:"repaymentAccountAliases"`
	StandalonePaymentMethods       []string                     `json:"standalonePaymentMethods"`
	CombinedPaymentAccounts        []string                     `json:"combinedPaymentAccounts"`
	Products                       map[string]string            `json:"products"`
	LoanDisbursements              []alipayLoanDisbursementRule `json:"loanDisbursements"`
	AuctionDepositProductsByStatus map[string]*regexp.Regexp    `json:"auctionDepositProductsByStatus"`
}

//go:embed alipay_import_rules.json
var alipayImportRulesJSON []byte

var defaultAlipayImportRules = func() alipayImportRules {
	var rules alipayImportRules
	if err := json.Unmarshal(alipayImportRulesJSON, &rules); err != nil {
		panic(err)
	}
	return rules
}()

// Apply ledger-specific rules to this import without changing the shared defaults.
func (p *alipayTransactionDataRowParser) setPaymentRules(aliases map[string]string, discountSuffixes []string) {
	if len(aliases) > 0 {
		p.rules.PaymentAliases = maps.Clone(p.rules.PaymentAliases)
		maps.Copy(p.rules.PaymentAliases, aliases)
	}
	if len(discountSuffixes) > 0 {
		p.rules.DiscountSuffixes = slices.Concat(p.rules.DiscountSuffixes, discountSuffixes)
	}
}

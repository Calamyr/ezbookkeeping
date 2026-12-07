package alipay

import (
	_ "embed"
	"encoding/json"
	"maps"
	"slices"
)

type alipayImportRuleOverrides struct {
	PaymentAliases   map[string]string `json:"paymentAliases"`
	DiscountSuffixes []string          `json:"discountSuffixes"`
}

type alipayImportRules struct {
	alipayImportRuleOverrides
	AccountAliases           map[string]string `json:"accountAliases"`
	FallbackAccountAliases   map[string]string `json:"fallbackAccountAliases"`
	FallbackPaymentAliases   map[string]string `json:"fallbackPaymentAliases"`
	StandalonePaymentMethods []string          `json:"standalonePaymentMethods"`
	CombinedPaymentAccounts  []string          `json:"combinedPaymentAccounts"`
	Products                 map[string]string `json:"products"`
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

package alipay

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mayswind/ezbookkeeping/pkg/converters/datatable"
	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/settings"
	"github.com/mayswind/ezbookkeeping/pkg/utils"
)

// A rule describes one confirmed transfer, scoped to the current user's ledger.
type localTransferOverride struct {
	Time          string  `json:"time"`
	Amount        string  `json:"amount"`
	Product       string  `json:"product"`
	Status        string  `json:"status"`
	Counterparty  *string `json:"counterparty,omitempty"`
	PaymentMethod *string `json:"paymentMethod,omitempty"`
	Mode          string  `json:"mode"`
	Source        string  `json:"source"`
	Destination   string  `json:"destination"`
}

type localTransferKey struct {
	time, product string
	cents         int64
}

var alipayPossibleCardDigits = regexp.MustCompile(`[0-9]{4}`)

type localAlipayRuleFile struct {
	FrontendRules json.RawMessage           `json:"ezBookkeepingImportTransactionReplaceRules"`
	Transfers     []localTransferOverride   `json:"alipayTransferOverrides"`
	Payments      alipayImportRuleOverrides `json:"alipayPaymentRules"`
}

type localTransferRowParser struct {
	base     datatable.CommonTransactionDataRowParser
	columns  alipayTransactionColumnNames
	accounts map[string]*models.Account
	rules    map[localTransferKey]localTransferOverride
	seen     map[localTransferKey]bool
}

func withLocalTransferOverrides(base datatable.CommonTransactionDataRowParser, uid int64, columns alipayTransactionColumnNames, accounts map[string]*models.Account) (datatable.CommonTransactionDataRowParser, error) {
	config := settings.Container.GetCurrentConfig()
	if uid <= 0 || config == nil || config.WorkingPath == "" {
		return base, nil
	}
	path := filepath.Join(config.WorkingPath, "conf", "alipay-import-overrides", strconv.FormatInt(uid, 10)+".json")
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return base, nil
	}
	if err != nil {
		return nil, fmt.Errorf("cannot open local Alipay transfer overrides: %w", err)
	}
	defer file.Close()
	configured, err := readLocalAlipayRuleFile(file)
	if err != nil {
		return nil, err
	}
	if parser, ok := base.(*alipayTransactionDataRowParser); ok {
		parser.setPaymentRules(configured.Payments.PaymentAliases, configured.Payments.DiscountSuffixes)
	}
	rules, err := localTransferIndex(configured.Transfers)
	if err != nil {
		return nil, err
	}
	if len(rules) == 0 {
		return base, nil
	}
	return &localTransferRowParser{base: base, columns: columns, accounts: accounts, rules: rules, seen: make(map[localTransferKey]bool)}, nil
}

func readLocalAlipayRuleFile(reader io.Reader) (*localAlipayRuleFile, error) {
	raw, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil, errors.New("empty local Alipay rule file")
	}
	config := new(localAlipayRuleFile)
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	switch raw[0] {
	case '[':
		err = decoder.Decode(&config.Transfers)
	case '{':
		err = decoder.Decode(config)
	default:
		return nil, errors.New("expected a local Alipay rule object or array")
	}
	if err != nil {
		return nil, fmt.Errorf("invalid local Alipay rules: %w", err)
	}
	if decoder.Decode(new(json.RawMessage)) != io.EOF {
		return nil, errors.New("unexpected data after local Alipay rules")
	}
	for alias, account := range config.Payments.PaymentAliases {
		if strings.TrimSpace(alias) == "" || strings.TrimSpace(account) == "" || strings.Contains(alias, "&") {
			return nil, errors.New("invalid local Alipay payment alias")
		}
	}
	for _, suffix := range config.Payments.DiscountSuffixes {
		if strings.TrimSpace(suffix) == "" || strings.Contains(suffix, "&") {
			return nil, errors.New("invalid local Alipay discount suffix")
		}
	}
	return config, nil
}

func localTransferIndex(inputs []localTransferOverride) (map[localTransferKey]localTransferOverride, error) {
	rules := make(map[localTransferKey]localTransferOverride, len(inputs))
	for i, rule := range inputs {
		_, timeErr := time.Parse(time.DateTime, rule.Time)
		amount, amountErr := utils.ParseAmount(rule.Amount)
		repayment := rule.Status == "repayment" && strings.Contains(rule.Product, alipayTransactionDataProductNameRepaymentText) && (rule.Mode == "fillDestination" || rule.Mode == "firstPaymentSource")
		validStatus := repayment || rule.Status == "success" || rule.Status == alipayTransactionDataStatusSuccessName || rule.Status == alipayTransactionDataStatusPaymentSuccessName
		validMode := rule.Mode == "fillSource" || rule.Mode == "fillDestination" || rule.Mode == "expenseToTransfer" ||
			rule.Mode == "firstPaymentSource" && repayment && rule.PaymentMethod != nil && strings.Contains(*rule.PaymentMethod, "&")
		if timeErr != nil || amountErr != nil || amount <= 0 || rule.Product == "" || !validStatus || !validMode || rule.Source == "" || rule.Destination == "" || rule.Source == rule.Destination {
			return nil, fmt.Errorf("invalid local Alipay transfer override at index %d", i)
		}
		key := localTransferKey{rule.Time, rule.Product, amount}
		if _, exists := rules[key]; exists {
			return nil, fmt.Errorf("duplicate local Alipay transfer override at index %d", i)
		}
		rules[key] = rule
	}
	return rules, nil
}

func (p *localTransferRowParser) account(name string) *models.Account {
	a := p.accounts[name]
	// The standard importer can add zero-ID placeholder accounts as it reads rows.
	if a == nil || a.AccountId <= 0 || a.Hidden || a.Deleted || a.Type == models.ACCOUNT_TYPE_MULTI_SUB_ACCOUNTS {
		return nil
	}
	return a
}

func (p *localTransferRowParser) paymentAccount(name string) *models.Account {
	// These are labels for the wallet in the payment-method column.
	if name == "余额" || name == "支付宝" {
		if wallet := p.account(alipayBalanceAccountName); wallet != nil {
			return wallet
		}
	}
	return p.account(name)
}

func isAlipayCardIssuer(issuer string, card *models.Account) bool {
	end := strings.LastIndex(card.Name, "银行")
	return end >= 0 && issuer == card.Name[:end+len("银行")] && alipayCardLastFour.MatchString(card.Name)
}

func (p *localTransferRowParser) matchesFirstPaymentSource(method string, source, destination *models.Account) bool {
	accounts := make(map[int64]bool)
	for i, label := range strings.Split(method, "&") {
		account := p.paymentAccount(strings.TrimSpace(label))
		if account == nil || account.Currency != source.Currency || account.AccountId == destination.AccountId || (i == 0 && account.AccountId != source.AccountId) {
			return false
		}
		accounts[account.AccountId] = true
	}
	return len(accounts) >= 2
}

func (p *localTransferRowParser) Parse(ctx core.Context, user *models.User, row datatable.CommonDataTableRow, rowID string) (map[datatable.TransactionDataTableColumn]string, bool, error) {
	data, valid, err := p.base.Parse(ctx, user, row, rowID)
	if err != nil || !valid || !row.HasData(p.columns.relatedAccountColumnName) || !row.HasData(p.columns.targetNameColumnName) {
		return data, valid, err
	}
	cents, err := utils.ParseAmount(row.GetData(p.columns.amountColumnName))
	if err != nil {
		return data, valid, nil // Let the standard importer report the invalid amount.
	}
	key := localTransferKey{row.GetData(p.columns.timeColumnName), row.GetData(p.columns.productNameColumnName), cents}
	rule, found := p.rules[key]
	if !found {
		return data, valid, nil
	}
	status := row.GetData(p.columns.statusColumnName)
	party := row.GetData(p.columns.targetNameColumnName)
	method := row.GetData(p.columns.relatedAccountColumnName)
	matchesStatus := (status == alipayTransactionDataStatusSuccessName || status == alipayTransactionDataStatusPaymentSuccessName) &&
		(rule.Status == "success" || rule.Status == "repayment" || rule.Status == status)
	if rule.Status == "repayment" && status == alipayTransactionDataStatusRepaymentSuccessName {
		matchesStatus = true
	}
	if !matchesStatus ||
		rule.Counterparty != nil && *rule.Counterparty != party || rule.PaymentMethod != nil && *rule.PaymentMethod != method {
		return data, valid, nil
	}
	if p.seen[key] {
		return nil, false, fmt.Errorf("local Alipay transfer override matched multiple rows at %s", rowID)
	}
	p.seen[key] = true
	p.apply(rule, row.GetData(p.columns.typeColumnName), method, party, data)
	return data, valid, nil
}

func (p *localTransferRowParser) apply(rule localTransferOverride, originalType, method, party string, data map[datatable.TransactionDataTableColumn]string) {
	source, destination := p.account(rule.Source), p.account(rule.Destination)
	if source == nil || destination == nil || source.AccountId == destination.AccountId || source.Currency == "" || source.Currency != destination.Currency {
		return
	}
	const sourceCol = datatable.TRANSACTION_DATA_TABLE_ACCOUNT_NAME
	const destCol = datatable.TRANSACTION_DATA_TABLE_RELATED_ACCOUNT_NAME
	sourceName, destName := data[sourceCol], data[destCol]
	// Never replace evidence of a different card (even a card absent from this ledger).
	if alipayCardDetails.MatchString(party) && party != destination.Name && party != source.Name {
		return
	}
	transferType := alipayTransactionTypeNameMapping[models.TRANSACTION_TYPE_TRANSFER]
	expenseType := alipayTransactionTypeNameMapping[models.TRANSACTION_TYPE_EXPENSE]
	isTransfer := data[datatable.TRANSACTION_DATA_TABLE_TRANSACTION_TYPE] == transferType
	emptyMethod := method == "" || method == "/" || method == "-"
	switch rule.Mode {
	case "fillSource":
		if !isTransfer || destName != destination.Name || sourceName != "" {
			return
		}
		if rule.Product == "充值-普通充值" {
			isDepositCard := source.Category == models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT || source.Category == models.ACCOUNT_CATEGORY_SAVINGS_ACCOUNT
			if originalType != transferType || !isDepositCard ||
				(alipayPossibleCardDigits.MatchString(party) && party != source.Name) ||
				(strings.HasSuffix(party, "银行") && !isAlipayCardIssuer(party, source)) ||
				(!emptyMethod && p.paymentAccount(method) != destination && method != source.Name && !isAlipayCardIssuer(method, source)) {
				return
			}
		} else if !emptyMethod {
			return
		}
	case "fillDestination":
		if originalType != transferType || !isTransfer || sourceName != source.Name || p.account(destName) != nil || alipayCardLastFour.MatchString(destName) {
			return
		}
		// A withdrawal statement may carry the source wallet or the receiving card.
		// Other named channels, including other bank cards, must be resolved separately.
		walletMethod := source.Name == alipayBalanceAccountName && (method == "余额" || method == "支付宝")
		bankMethod := rule.Counterparty != nil && method == party && strings.HasSuffix(party, "银行") && strings.HasPrefix(destination.Name, party) &&
			alipayCardLastFour.MatchString(destination.Name) && (destination.Category == models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT || destination.Category == models.ACCOUNT_CATEGORY_SAVINGS_ACCOUNT)
		if !emptyMethod && method != source.Name && method != destination.Name && !walletMethod && !bankMethod {
			return
		}
		if rule.Status == "repayment" && (destination.Category != models.ACCOUNT_CATEGORY_CREDIT_CARD || !isAlipayCardIssuer(party, destination) || p.paymentAccount(method) != source) {
			return
		}
	case "firstPaymentSource":
		if originalType != transferType || !isTransfer || !p.matchesFirstPaymentSource(method, source, destination) {
			return
		}
		if destName != destination.Name && !(p.account(destName) == nil && destination.Category == models.ACCOUNT_CATEGORY_CREDIT_CARD && isAlipayCardIssuer(party, destination) && (destName == "" || destName == party)) {
			return
		}
	case "expenseToTransfer":
		if originalType != expenseType || !emptyMethod || sourceName != "" || (isTransfer && destName != destination.Name) {
			return
		}
		if !isTransfer && data[datatable.TRANSACTION_DATA_TABLE_TRANSACTION_TYPE] != expenseType {
			return
		}
	}
	if data[datatable.TRANSACTION_DATA_TABLE_ORIGINAL_ACCOUNT_NAME] == "" {
		data[datatable.TRANSACTION_DATA_TABLE_ORIGINAL_ACCOUNT_NAME] = sourceName
	}
	if data[datatable.TRANSACTION_DATA_TABLE_ORIGINAL_RELATED_ACCOUNT_NAME] == "" {
		data[datatable.TRANSACTION_DATA_TABLE_ORIGINAL_RELATED_ACCOUNT_NAME] = destName
	}
	data[datatable.TRANSACTION_DATA_TABLE_TRANSACTION_TYPE] = transferType
	data[sourceCol] = source.Name
	data[destCol] = destination.Name
}

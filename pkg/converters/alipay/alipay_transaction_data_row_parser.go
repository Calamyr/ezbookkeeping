package alipay

import (
	"regexp"
	"slices"
	"strings"

	"github.com/mayswind/ezbookkeeping/pkg/converters/datatable"
	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/locales"
	"github.com/mayswind/ezbookkeeping/pkg/log"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/utils"
)

const alipayTransactionDataStatusSuccessName = "交易成功"
const alipayTransactionDataStatusPaymentSuccessName = "支付成功"
const alipayTransactionDataStatusPendingGoodsReceiptConfirmationName = "等待确认收货"
const alipayTransactionDataStatusRepaymentSuccessName = "还款成功"
const alipayTransactionDataStatusLoanDisbursedName = "放款成功"
const alipayTransactionDataStatusClosedName = "交易关闭"
const alipayTransactionDataStatusClosedName2 = "已关闭"
const alipayTransactionDataStatusRefundSuccessName = "退款成功"
const alipayTransactionDataStatusTaxRefundSuccessName = "退税成功"

const alipayTransactionDataProductNameEarningText = "-收益发放"
const alipayTransactionDataProductNamePurchaseInvestmentText = "-买入"
const alipayTransactionDataProductNamePurchaseInvestmentRefundText = "-买入退款"
const alipayTransactionDataProductNameSellInvestmentRefundText = "-卖出"
const alipayTransactionDataProductNameTransferToAlipayPrefix = "充值-"
const alipayTransactionDataProductNameTransferFromAlipayPrefix = "提现-"
const alipayTransactionDataProductNameTransferInText = "转入"
const alipayTransactionDataProductNameTransferOutText = "转出"
const alipayTransactionDataProductNameTransferText = "转账"
const alipayTransactionDataProductNameRepaymentText = "还款"

const alipayBalanceAccountName = "支付宝余额"
const alipayYuebaoAccountName = "余额宝"

var alipayBankCardName = regexp.MustCompile(`^(.+银行)\s*(?:信用卡)?\s*(?:\([0-9]{4}\)|（[0-9]{4}）)?$`)
var alipayCardLastFour = regexp.MustCompile(`(?:\([0-9]{4}\)|（[0-9]{4}）)$`)
var alipayCardDetails = regexp.MustCompile(`\([0-9]{4}\)|（[0-9]{4}）`)

// alipayTransactionDataRowParser defines the structure of alipay transaction data row parser
type alipayTransactionDataRowParser struct {
	rules                      alipayImportRules
	columns                    alipayTransactionColumnNames
	existedOriginalDataColumns map[string]bool
	accounts                   map[string]*models.Account
	uniqueCardByBank           map[string]*models.Account
}

// Parse returns the converted transaction data row
func (p *alipayTransactionDataRowParser) Parse(ctx core.Context, user *models.User, dataRow datatable.CommonDataTableRow, rowId string) (rowData map[datatable.TransactionDataTableColumn]string, rowDataValid bool, err error) {
	typeName := dataRow.GetData(p.columns.typeColumnName)
	if typeName != alipayTransactionTypeNameMapping[models.TRANSACTION_TYPE_INCOME] &&
		typeName != alipayTransactionTypeNameMapping[models.TRANSACTION_TYPE_EXPENSE] &&
		typeName != alipayTransactionTypeNameMapping[models.TRANSACTION_TYPE_TRANSFER] {
		log.Warnf(ctx, "[alipay_transaction_data_row_parser.Parse] skip parsing transaction in \"%s\", because type is \"%s\"", rowId, typeName)
		return nil, false, errs.NewImportError(errs.ErrTransactionTypeInvalid, rowId, typeName)
	}

	statusName := dataRow.GetData(p.columns.statusColumnName)
	productName := dataRow.GetData(p.columns.productNameColumnName)
	holdProduct := p.rules.AuctionDepositProductsByStatus[statusName]
	if holdProduct != nil && typeName == alipayTransactionTypeNameMapping[models.TRANSACTION_TYPE_TRANSFER] && holdProduct.MatchString(productName) {
		// A hold or release changes the available balance without moving money.
		return nil, false, nil
	}
	var loanSource, loanDestination string
	if statusName == alipayTransactionDataStatusLoanDisbursedName && typeName == alipayTransactionTypeNameMapping[models.TRANSACTION_TYPE_TRANSFER] {
		loanSource, loanDestination = p.loanDisbursementAccounts(dataRow)
	}
	if loanSource == "" && statusName != alipayTransactionDataStatusSuccessName &&
		statusName != alipayTransactionDataStatusPaymentSuccessName &&
		statusName != alipayTransactionDataStatusPendingGoodsReceiptConfirmationName &&
		statusName != alipayTransactionDataStatusRepaymentSuccessName &&
		statusName != alipayTransactionDataStatusClosedName &&
		statusName != alipayTransactionDataStatusClosedName2 &&
		statusName != alipayTransactionDataStatusRefundSuccessName &&
		statusName != alipayTransactionDataStatusTaxRefundSuccessName {
		log.Warnf(ctx, "[alipay_transaction_data_row_parser.Parse] skip parsing transaction in \"%s\", because status is \"%s\"", rowId, statusName)
		return nil, false, errs.NewImportError(errs.ErrTransactionTypeInvalid, rowId, statusName)
	}

	data := make(map[datatable.TransactionDataTableColumn]string, len(alipayTransactionSupportedColumns))

	if p.hasOriginalColumn(p.columns.timeColumnName) {
		data[datatable.TRANSACTION_DATA_TABLE_TRANSACTION_TIME] = dataRow.GetData(p.columns.timeColumnName)
	}

	if p.hasOriginalColumn(p.columns.categoryColumnName) {
		data[datatable.TRANSACTION_DATA_TABLE_SUB_CATEGORY] = dataRow.GetData(p.columns.categoryColumnName)
	} else {
		data[datatable.TRANSACTION_DATA_TABLE_SUB_CATEGORY] = ""
	}

	if p.hasOriginalColumn(p.columns.amountColumnName) {
		data[datatable.TRANSACTION_DATA_TABLE_AMOUNT] = dataRow.GetData(p.columns.amountColumnName)
	}

	if p.hasOriginalColumn(p.columns.descriptionColumnName) && dataRow.GetData(p.columns.descriptionColumnName) != "" {
		data[datatable.TRANSACTION_DATA_TABLE_DESCRIPTION] = dataRow.GetData(p.columns.descriptionColumnName)
	} else if p.hasOriginalColumn(p.columns.productNameColumnName) && dataRow.GetData(p.columns.productNameColumnName) != "" {
		data[datatable.TRANSACTION_DATA_TABLE_DESCRIPTION] = dataRow.GetData(p.columns.productNameColumnName)
	} else {
		data[datatable.TRANSACTION_DATA_TABLE_DESCRIPTION] = ""
	}

	relatedAccountName := ""

	if p.hasOriginalColumn(p.columns.relatedAccountColumnName) {
		relatedAccountName = dataRow.GetData(p.columns.relatedAccountColumnName)
	}

	locale := user.Language

	if locale == "" {
		locale = ctx.GetClientLocale()
	}

	localeTextItems := locales.GetLocaleTextItems(locale)
	walletName := localeTextItems.DataConverterTextItems.Alipay
	productKind := p.rules.Products[productName]
	successfulAppPayment := p.columns.relatedAccountColumnName != "" && (statusName == alipayTransactionDataStatusSuccessName || statusName == alipayTransactionDataStatusPaymentSuccessName)

	if p.hasOriginalColumn(p.columns.typeColumnName) {
		data[datatable.TRANSACTION_DATA_TABLE_TRANSACTION_TYPE] = typeName

		if successfulAppPayment && productKind == "yuebaoDeposit" && typeName == alipayTransactionTypeNameMapping[models.TRANSACTION_TYPE_EXPENSE] {
			funding := p.paymentAccount(relatedAccountName)
			if funding == nil {
				funding = p.accounts[relatedAccountName]
			}
			if funding == nil && (relatedAccountName == alipayBalanceAccountName || p.accountAlias(relatedAccountName) == alipayBalanceAccountName) {
				funding = p.balanceWallet(walletName)
			}
			setAlipayTransferAccounts(data, funding, relatedAccountName, p.accounts[alipayYuebaoAccountName], alipayYuebaoAccountName)
		} else if successfulAppPayment && productKind == "yuebaoWalletWithdrawal" && typeName == alipayTransactionTypeNameMapping[models.TRANSACTION_TYPE_TRANSFER] {
			setAlipayTransferAccounts(data, p.accounts[alipayYuebaoAccountName], alipayYuebaoAccountName, p.balanceWallet(walletName), alipayBalanceAccountName)
		} else if typeName == alipayTransactionTypeNameMapping[models.TRANSACTION_TYPE_INCOME] {
			if statusName == alipayTransactionDataStatusClosedName || statusName == alipayTransactionDataStatusClosedName2 {
				log.Warnf(ctx, "[alipay_transaction_data_row_parser.Parse] skip parsing transaction in \"%s\", because income transaction is closed", rowId)
				return nil, false, nil
			}

			if statusName == alipayTransactionDataStatusSuccessName {
				source := walletName
				if p.columns.relatedAccountColumnName != "" {
					switch {
					case relatedAccountName == alipayYuebaoAccountName || (strings.HasPrefix(productName, alipayYuebaoAccountName+"-") && strings.HasSuffix(productName, alipayTransactionDataProductNameEarningText)):
						data[datatable.TRANSACTION_DATA_TABLE_ORIGINAL_ACCOUNT_NAME] = relatedAccountName
						source = alipayYuebaoAccountName
					case p.accountAlias(relatedAccountName) != "" || relatedAccountName == alipayBalanceAccountName ||
						p.rules.PaymentAliases[relatedAccountName] != "" || p.rules.FallbackPaymentAliases[relatedAccountName] != "" || strings.Contains(relatedAccountName, "&"):
						source = relatedAccountName
					}
				}
				data[datatable.TRANSACTION_DATA_TABLE_ACCOUNT_NAME] = source
				data[datatable.TRANSACTION_DATA_TABLE_RELATED_ACCOUNT_NAME] = ""
			} else {
				data[datatable.TRANSACTION_DATA_TABLE_ACCOUNT_NAME] = ""
				data[datatable.TRANSACTION_DATA_TABLE_RELATED_ACCOUNT_NAME] = ""
			}
		} else if typeName == alipayTransactionTypeNameMapping[models.TRANSACTION_TYPE_TRANSFER] {
			if statusName == alipayTransactionDataStatusClosedName || statusName == alipayTransactionDataStatusClosedName2 {
				log.Warnf(ctx, "[alipay_transaction_data_row_parser.Parse] skip parsing transaction in \"%s\", because non-income/expense transaction is closed", rowId)
				return nil, false, nil
			}

			targetName := ""

			if p.hasOriginalColumn(p.columns.targetNameColumnName) {
				targetName = dataRow.GetData(p.columns.targetNameColumnName)
			}

			if loanSource != "" {
				data[datatable.TRANSACTION_DATA_TABLE_ACCOUNT_NAME] = loanSource
				data[datatable.TRANSACTION_DATA_TABLE_RELATED_ACCOUNT_NAME] = loanDestination
			} else if productKind == "creditCardRepayment" && p.columns.relatedAccountColumnName != "" && (statusName == alipayTransactionDataStatusRepaymentSuccessName || successfulAppPayment) {
				data[datatable.TRANSACTION_DATA_TABLE_ORIGINAL_ACCOUNT_NAME] = relatedAccountName
				data[datatable.TRANSACTION_DATA_TABLE_ORIGINAL_RELATED_ACCOUNT_NAME] = targetName
				data[datatable.TRANSACTION_DATA_TABLE_ACCOUNT_NAME], data[datatable.TRANSACTION_DATA_TABLE_RELATED_ACCOUNT_NAME] = p.creditCardRepaymentAccounts(relatedAccountName, targetName, user.DefaultCurrency)
			} else if successfulAppPayment && (productKind == "walletTopUp" || productKind == "walletWithdrawal") {
				card, cardLabel := p.walletTransferCard(relatedAccountName, targetName)
				wallet := p.balanceWallet(walletName)
				if wallet != nil && wallet.Currency != "CNY" {
					wallet = nil
				}
				if productKind == "walletTopUp" {
					setAlipayTransferAccounts(data, card, cardLabel, wallet, walletName)
				} else {
					if cardLabel == "" {
						cardLabel = targetName
						if cardLabel == "" && strings.HasSuffix(relatedAccountName, "银行") {
							cardLabel = relatedAccountName
						}
					}
					setAlipayTransferAccounts(data, wallet, walletName, card, cardLabel)
				}
			} else if successfulAppPayment && productKind == "yuebaoCardWithdrawal" {
				data[datatable.TRANSACTION_DATA_TABLE_ACCOUNT_NAME] = alipayYuebaoAccountName
				data[datatable.TRANSACTION_DATA_TABLE_RELATED_ACCOUNT_NAME], data[datatable.TRANSACTION_DATA_TABLE_ORIGINAL_RELATED_ACCOUNT_NAME] = p.yuebaoWithdrawalDestination(relatedAccountName, targetName)
			} else if statusName == alipayTransactionDataStatusRefundSuccessName {
				if len(productName) > len(alipayTransactionDataProductNamePurchaseInvestmentText) && strings.Index(productName, alipayTransactionDataProductNamePurchaseInvestmentText) == len(productName)-len(alipayTransactionDataProductNamePurchaseInvestmentText) { // purchase investment
					data[datatable.TRANSACTION_DATA_TABLE_ACCOUNT_NAME] = relatedAccountName
					data[datatable.TRANSACTION_DATA_TABLE_RELATED_ACCOUNT_NAME] = targetName
				} else if len(productName) > len(alipayTransactionDataProductNamePurchaseInvestmentRefundText) && strings.Index(productName, alipayTransactionDataProductNamePurchaseInvestmentRefundText) == len(productName)-len(alipayTransactionDataProductNamePurchaseInvestmentRefundText) { // purchase investment refund
					data[datatable.TRANSACTION_DATA_TABLE_ACCOUNT_NAME] = targetName
					data[datatable.TRANSACTION_DATA_TABLE_RELATED_ACCOUNT_NAME] = relatedAccountName
				} else {
					data[datatable.TRANSACTION_DATA_TABLE_TRANSACTION_TYPE] = alipayTransactionTypeNameMapping[models.TRANSACTION_TYPE_INCOME]
					data[datatable.TRANSACTION_DATA_TABLE_ACCOUNT_NAME] = relatedAccountName
					data[datatable.TRANSACTION_DATA_TABLE_RELATED_ACCOUNT_NAME] = ""
				}
			} else {
				if len(productName) > len(alipayTransactionDataProductNameEarningText) && strings.Index(productName, alipayTransactionDataProductNameEarningText) == len(productName)-len(alipayTransactionDataProductNameEarningText) { // earning
					data[datatable.TRANSACTION_DATA_TABLE_TRANSACTION_TYPE] = alipayTransactionTypeNameMapping[models.TRANSACTION_TYPE_INCOME]
					data[datatable.TRANSACTION_DATA_TABLE_ACCOUNT_NAME] = relatedAccountName
					data[datatable.TRANSACTION_DATA_TABLE_RELATED_ACCOUNT_NAME] = targetName
				} else if len(productName) > len(alipayTransactionDataProductNamePurchaseInvestmentText) && strings.Index(productName, alipayTransactionDataProductNamePurchaseInvestmentText) == len(productName)-len(alipayTransactionDataProductNamePurchaseInvestmentText) { // purchase investment
					data[datatable.TRANSACTION_DATA_TABLE_ACCOUNT_NAME] = relatedAccountName
					data[datatable.TRANSACTION_DATA_TABLE_RELATED_ACCOUNT_NAME] = targetName
				} else if strings.Index(productName, alipayTransactionDataProductNameSellInvestmentRefundText) >= 0 { // sell investment
					data[datatable.TRANSACTION_DATA_TABLE_ACCOUNT_NAME] = targetName
					data[datatable.TRANSACTION_DATA_TABLE_RELATED_ACCOUNT_NAME] = relatedAccountName
				} else if strings.Index(productName, alipayTransactionDataProductNameTransferToAlipayPrefix) == 0 { // transfer to alipay wallet
					data[datatable.TRANSACTION_DATA_TABLE_ACCOUNT_NAME] = ""
					data[datatable.TRANSACTION_DATA_TABLE_RELATED_ACCOUNT_NAME] = walletName
				} else if strings.Index(productName, alipayTransactionDataProductNameTransferFromAlipayPrefix) == 0 { // transfer from alipay wallet
					data[datatable.TRANSACTION_DATA_TABLE_ACCOUNT_NAME] = walletName
					data[datatable.TRANSACTION_DATA_TABLE_RELATED_ACCOUNT_NAME] = targetName
				} else if strings.Index(productName, alipayTransactionDataProductNameTransferInText) >= 0 { // transfer in
					data[datatable.TRANSACTION_DATA_TABLE_ACCOUNT_NAME] = relatedAccountName
					data[datatable.TRANSACTION_DATA_TABLE_RELATED_ACCOUNT_NAME] = targetName
				} else if strings.Index(productName, alipayTransactionDataProductNameTransferOutText) >= 0 { // transfer out
					data[datatable.TRANSACTION_DATA_TABLE_ACCOUNT_NAME] = relatedAccountName
					data[datatable.TRANSACTION_DATA_TABLE_RELATED_ACCOUNT_NAME] = targetName
				} else if strings.Index(productName, alipayTransactionDataProductNameTransferText) >= 0 { // transfer
					data[datatable.TRANSACTION_DATA_TABLE_ACCOUNT_NAME] = relatedAccountName
					data[datatable.TRANSACTION_DATA_TABLE_RELATED_ACCOUNT_NAME] = targetName
				} else if strings.Index(productName, alipayTransactionDataProductNameRepaymentText) >= 0 { // repayment
					data[datatable.TRANSACTION_DATA_TABLE_ACCOUNT_NAME] = relatedAccountName
					data[datatable.TRANSACTION_DATA_TABLE_RELATED_ACCOUNT_NAME] = targetName
					if p.accounts[targetName] == nil && (statusName == alipayTransactionDataStatusRepaymentSuccessName || successfulAppPayment) {
						target := p.accounts[p.rules.RepaymentAccountAliases[productName][targetName]]
						if target != nil && target.Category.IsLiability() && target.Currency == "CNY" {
							data[datatable.TRANSACTION_DATA_TABLE_ORIGINAL_RELATED_ACCOUNT_NAME] = targetName
							data[datatable.TRANSACTION_DATA_TABLE_RELATED_ACCOUNT_NAME] = target.Name
						}
					}
				} else {
					log.Warnf(ctx, "[alipay_transaction_data_row_parser.Parse] skip parsing transaction in \"%s\", because product name (\"%s\") is unknown", rowId, productName)
					return nil, false, nil
				}
			}
		} else {
			data[datatable.TRANSACTION_DATA_TABLE_ACCOUNT_NAME] = relatedAccountName
			data[datatable.TRANSACTION_DATA_TABLE_RELATED_ACCOUNT_NAME] = ""
			if account := p.expensePaymentAlias(relatedAccountName); account != nil {
				data[datatable.TRANSACTION_DATA_TABLE_ORIGINAL_ACCOUNT_NAME] = relatedAccountName
				data[datatable.TRANSACTION_DATA_TABLE_ACCOUNT_NAME] = account.Name
			}
		}
	}

	if data[datatable.TRANSACTION_DATA_TABLE_TRANSACTION_TYPE] == alipayTransactionTypeNameMapping[models.TRANSACTION_TYPE_INCOME] && statusName != "" {
		if statusName == alipayTransactionDataStatusRefundSuccessName || statusName == alipayTransactionDataStatusTaxRefundSuccessName {
			amount, err := utils.ParseAmount(data[datatable.TRANSACTION_DATA_TABLE_AMOUNT])

			if err == nil {
				data[datatable.TRANSACTION_DATA_TABLE_TRANSACTION_TYPE] = alipayTransactionTypeNameMapping[models.TRANSACTION_TYPE_EXPENSE]
				data[datatable.TRANSACTION_DATA_TABLE_AMOUNT] = utils.FormatAmount(-amount)
			}
		}
	}

	if p.columns.relatedAccountColumnName != "" {
		paymentMethod := dataRow.GetData(p.columns.relatedAccountColumnName)
		p.resolveAccountAlias(data, datatable.TRANSACTION_DATA_TABLE_ACCOUNT_NAME, datatable.TRANSACTION_DATA_TABLE_ORIGINAL_ACCOUNT_NAME, walletName, paymentMethod)
		p.resolveAccountAlias(data, datatable.TRANSACTION_DATA_TABLE_RELATED_ACCOUNT_NAME, datatable.TRANSACTION_DATA_TABLE_ORIGINAL_RELATED_ACCOUNT_NAME, walletName, paymentMethod)
	}
	return data, true, nil
}

func setAlipayTransferAccounts(data map[datatable.TransactionDataTableColumn]string, source *models.Account, sourceName string, destination *models.Account, destinationName string) {
	data[datatable.TRANSACTION_DATA_TABLE_TRANSACTION_TYPE] = alipayTransactionTypeNameMapping[models.TRANSACTION_TYPE_TRANSFER]
	data[datatable.TRANSACTION_DATA_TABLE_ORIGINAL_ACCOUNT_NAME] = sourceName
	data[datatable.TRANSACTION_DATA_TABLE_ORIGINAL_RELATED_ACCOUNT_NAME] = destinationName
	if destination != nil {
		data[datatable.TRANSACTION_DATA_TABLE_RELATED_ACCOUNT_NAME] = destination.Name
	}
	if source != nil && (destination == nil || source.AccountId != destination.AccountId) {
		data[datatable.TRANSACTION_DATA_TABLE_ACCOUNT_NAME] = source.Name
	}
}

func (p *alipayTransactionDataRowParser) balanceWallet(walletName string) *models.Account {
	if wallet := p.accounts[alipayBalanceAccountName]; wallet != nil {
		return wallet
	}
	// Without the canonical wallet, only a single distinct legacy account is unambiguous.
	var wallet *models.Account
	for _, label := range []string{"余额", "支付宝", walletName} {
		if candidate := p.accounts[label]; candidate != nil {
			if wallet != nil && wallet.AccountId != candidate.AccountId {
				return nil
			}
			wallet = candidate
		}
	}
	return wallet
}

func (p *alipayTransactionDataRowParser) yuebaoWithdrawalDestination(channel, counterparty string) (name, originalName string) {
	// Only the payment method identifies the receiving card. The counterparty may be the bank itself.
	if channel == "" || channel == "/" || channel == "-" || channel == alipayYuebaoAccountName {
		return "", counterparty
	}
	card := p.accounts[channel]
	if card == nil || !alipayCardLastFour.MatchString(channel) ||
		(card.Category != models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT && card.Category != models.ACCOUNT_CATEGORY_SAVINGS_ACCOUNT) {
		return "", channel
	}
	if source := p.accounts[alipayYuebaoAccountName]; source != nil && (source.AccountId == card.AccountId || source.Currency != card.Currency) {
		return "", channel
	}
	return card.Name, channel
}

func (p *alipayTransactionDataRowParser) walletTransferCard(method, counterparty string) (*models.Account, string) {
	methodHasCard := alipayCardDetails.MatchString(method)
	partyHasCard := alipayCardDetails.MatchString(counterparty)
	if !methodHasCard && !partyHasCard {
		return nil, ""
	}
	if methodHasCard && partyHasCard && method != counterparty {
		return nil, method + " / " + counterparty
	}
	label := counterparty
	if methodHasCard {
		label = method
	}
	card := p.accounts[label]
	if card == nil || !alipayCardLastFour.MatchString(label) || strings.Contains(label, "&") || strings.Contains(label, "信用卡") ||
		card.Currency != "CNY" || (card.Category != models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT && card.Category != models.ACCOUNT_CATEGORY_SAVINGS_ACCOUNT) {
		return nil, label
	}
	return card, label
}

func (p *alipayTransactionDataRowParser) accountAlias(name string) string {
	if target := p.rules.FallbackAccountAliases[name]; target != "" {
		if p.accounts[name] != nil {
			return name
		}
		return target
	}
	return p.rules.AccountAliases[name]
}

func (p *alipayTransactionDataRowParser) expensePaymentAlias(method string) *models.Account {
	if p.accounts[method] != nil || p.rules.PaymentAliases[method] != "" {
		return nil
	}
	for _, alias := range p.rules.ExpensePaymentAliases {
		if alias.Method.MatchString(method) {
			if account := p.accounts[alias.Account]; account != nil {
				return account
			}
			return p.paymentAccount(alias.Account)
		}
	}
	return nil
}

func (p *alipayTransactionDataRowParser) paymentAccount(method string) *models.Account {
	if target := p.rules.PaymentAliases[method]; target != "" {
		return p.accounts[target]
	}
	if account := p.accounts[p.accountAlias(method)]; account != nil {
		return account
	}
	primary, discounts, combined := strings.Cut(method, "&")
	if combined {
		for _, discount := range strings.Split(discounts, "&") {
			if !slices.Contains(p.rules.DiscountSuffixes, strings.TrimSpace(discount)) {
				return nil
			}
		}
		primary = strings.TrimSpace(primary)
		if slices.Contains(p.rules.StandalonePaymentMethods, primary) {
			return nil
		}
		if target := p.rules.PaymentAliases[primary]; target != "" {
			return p.accounts[target]
		}
	}
	if target := p.rules.FallbackPaymentAliases[primary]; target != "" {
		if exact := p.accounts[primary]; exact != nil {
			return exact
		}
		return p.accounts[target]
	}
	if !combined {
		return nil
	}
	if slices.Contains(p.rules.CombinedPaymentAccounts, primary) {
		if account := p.accounts[p.accountAlias(primary)]; account != nil {
			return account
		}
		return p.accounts[primary]
	}
	if card := p.accounts[primary]; card != nil && alipayCardLastFour.MatchString(primary) {
		switch card.Category {
		case models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT, models.ACCOUNT_CATEGORY_SAVINGS_ACCOUNT, models.ACCOUNT_CATEGORY_CREDIT_CARD:
			return card
		}
	}
	return nil
}

func (p *alipayTransactionDataRowParser) resolveAccountAlias(data map[datatable.TransactionDataTableColumn]string, column, originalColumn datatable.TransactionDataTableColumn, walletName, paymentMethod string) {
	name := data[column]
	account := p.accounts[p.accountAlias(name)]
	if name == paymentMethod {
		account = p.paymentAccount(paymentMethod)
	}
	if name == walletName && p.accounts[name] == nil && (name != paymentMethod || p.rules.PaymentAliases[paymentMethod] == "") {
		account = p.accounts[alipayBalanceAccountName]
	}
	if account != nil {
		if data[originalColumn] == "" {
			data[originalColumn] = name
		}
		data[column] = account.Name
	}
}

func (p *alipayTransactionDataRowParser) creditCardRepaymentAccounts(source, target, currency string) (string, string) {
	if alias := p.paymentAccount(source); alias != nil {
		source = alias.Name
	} else if source == "余额" && p.rules.PaymentAliases[source] == "" && p.accounts[source] == nil && p.accounts["支付宝"] != nil {
		source = "支付宝"
	}
	if !strings.HasSuffix(target, "银行") {
		return source, target
	}
	if account := p.accounts[source]; account != nil {
		currency = account.Currency
	}
	if card := p.uniqueCardByBank[target]; card != nil && card.Currency == currency {
		return source, card.Name
	}
	if p.accounts[target] != nil {
		// Suppress an exact name match to a deposit account or to one of several cards.
		return source, ""
	}
	return source, target
}

func (p *alipayTransactionDataRowParser) loanDisbursementAccounts(row datatable.CommonDataTableRow) (string, string) {
	counterparty := row.GetData(p.columns.targetNameColumnName)
	product := row.GetData(p.columns.productNameColumnName)
	method := row.GetData(p.columns.relatedAccountColumnName)
	for _, rule := range p.rules.LoanDisbursements {
		if !slices.Contains(rule.Counterparties, counterparty) {
			continue
		}
		if slices.Contains(rule.BalanceProducts, product) && slices.Contains(rule.BalanceMethods, method) {
			return rule.SourceAccount, alipayBalanceAccountName
		}
		if slices.Contains(rule.BankProducts, product) && (strings.Contains(method, "卡") || strings.Contains(method, "银行")) {
			return rule.SourceAccount, method
		}
	}
	return "", ""
}

func (p *alipayTransactionDataRowParser) hasOriginalColumn(columnName string) bool {
	_, exists := p.existedOriginalDataColumns[columnName]
	return exists
}

// createAlipayTransactionDataRowParser returns alipay transaction data row parser
func createAlipayTransactionDataRowParser(originalColumnNames alipayTransactionColumnNames, headerColumnNames []string, accountMap map[string]*models.Account, overrides ...alipayImportRuleOverrides) datatable.CommonTransactionDataRowParser {
	existedOriginalDataColumns := make(map[string]bool, len(headerColumnNames))

	for i := 0; i < len(headerColumnNames); i++ {
		existedOriginalDataColumns[headerColumnNames[i]] = true
	}

	// The generic importer adds placeholders to accountMap while reading rows.
	// Only accounts already in the ledger may resolve an import label.
	accounts := make(map[string]*models.Account)
	uniqueCardByBank := make(map[string]*models.Account)
	for name, account := range accountMap {
		if account == nil || account.AccountId <= 0 || account.Hidden || account.Deleted || account.Type == models.ACCOUNT_TYPE_MULTI_SUB_ACCOUNTS {
			continue
		}
		accounts[name] = account
		if account.Category == models.ACCOUNT_CATEGORY_CREDIT_CARD {
			if match := alipayBankCardName.FindStringSubmatch(name); match != nil {
				bank := match[1]
				if _, seen := uniqueCardByBank[bank]; seen {
					uniqueCardByBank[bank] = nil
				} else {
					uniqueCardByBank[bank] = account
				}
			}
		}
	}
	parser := &alipayTransactionDataRowParser{
		rules:                      defaultAlipayImportRules,
		columns:                    originalColumnNames,
		existedOriginalDataColumns: existedOriginalDataColumns,
		accounts:                   accounts,
		uniqueCardByBank:           uniqueCardByBank,
	}
	for _, override := range overrides {
		parser.setPaymentRules(override.PaymentAliases, override.DiscountSuffixes)
	}
	return parser
}

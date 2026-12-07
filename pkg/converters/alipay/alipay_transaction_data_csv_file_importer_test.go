package alipay

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"golang.org/x/text/encoding/simplifiedchinese"

	"github.com/mayswind/ezbookkeeping/pkg/converters/converter"
	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/utils"
)

func TestAlipayCsvFileImporterParseImportedData_MinimumValidData(t *testing.T) {
	importer := AlipayWebTransactionDataCsvFileImporter
	context := core.NewNullContext()

	user := &models.User{
		Uid:             1234567890,
		DefaultCurrency: "CNY",
	}

	data, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,商品名称                ,金额（元）,收/支     ,交易状态    ,\n" +
		"2024-09-01 01:23:45 ,xxxx            ,0.12   ,收入      ,交易成功    ,\n" +
		"2024-09-01 12:34:56 ,xxxx            ,123.45  ,支出      ,交易成功    ,\n" +
		"2024-09-01 23:59:59 ,充值-普通充值             ,0.05   ,不计收支    ,交易成功    ,\n" +
		"2024-09-02 23:59:59 ,提现-普通提现             ,0.03   ,不计收支    ,交易成功    ,\n" +
		"------------------------------------------------------------------------------------\n")
	assert.Nil(t, err)

	allNewTransactions, allNewAccounts, allNewSubExpenseCategories, allNewSubIncomeCategories, allNewSubTransferCategories, allNewTags, err := importer.ParseImportedData(context, user, []byte(data), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.Nil(t, err)

	assert.Equal(t, 4, len(allNewTransactions))
	assert.Equal(t, 2, len(allNewAccounts))
	assert.Equal(t, 1, len(allNewSubExpenseCategories))
	assert.Equal(t, 1, len(allNewSubIncomeCategories))
	assert.Equal(t, 1, len(allNewSubTransferCategories))
	assert.Equal(t, 0, len(allNewTags))

	assert.Equal(t, int64(1234567890), allNewTransactions[0].Uid)
	assert.Equal(t, models.TRANSACTION_DB_TYPE_INCOME, allNewTransactions[0].Type)
	assert.Equal(t, "2024-09-01 01:23:45", utils.FormatUnixTimeToLongDateTime(utils.GetUnixTimeFromTransactionTime(allNewTransactions[0].TransactionTime), time.UTC))
	assert.Equal(t, int64(12), allNewTransactions[0].Amount)
	assert.Equal(t, "Alipay", allNewTransactions[0].OriginalSourceAccountName)
	assert.Equal(t, "", allNewTransactions[0].OriginalCategoryName)

	assert.Equal(t, int64(1234567890), allNewTransactions[1].Uid)
	assert.Equal(t, models.TRANSACTION_DB_TYPE_EXPENSE, allNewTransactions[1].Type)
	assert.Equal(t, "2024-09-01 12:34:56", utils.FormatUnixTimeToLongDateTime(utils.GetUnixTimeFromTransactionTime(allNewTransactions[1].TransactionTime), time.UTC))
	assert.Equal(t, int64(12345), allNewTransactions[1].Amount)
	assert.Equal(t, "", allNewTransactions[1].OriginalSourceAccountName)
	assert.Equal(t, "", allNewTransactions[1].OriginalCategoryName)

	assert.Equal(t, int64(1234567890), allNewTransactions[2].Uid)
	assert.Equal(t, models.TRANSACTION_DB_TYPE_TRANSFER_OUT, allNewTransactions[2].Type)
	assert.Equal(t, "2024-09-01 23:59:59", utils.FormatUnixTimeToLongDateTime(utils.GetUnixTimeFromTransactionTime(allNewTransactions[2].TransactionTime), time.UTC))
	assert.Equal(t, int64(5), allNewTransactions[2].Amount)
	assert.Equal(t, "", allNewTransactions[2].OriginalSourceAccountName)
	assert.Equal(t, "Alipay", allNewTransactions[2].OriginalDestinationAccountName)
	assert.Equal(t, "", allNewTransactions[2].OriginalCategoryName)

	assert.Equal(t, int64(1234567890), allNewTransactions[3].Uid)
	assert.Equal(t, models.TRANSACTION_DB_TYPE_TRANSFER_OUT, allNewTransactions[3].Type)
	assert.Equal(t, "2024-09-02 23:59:59", utils.FormatUnixTimeToLongDateTime(utils.GetUnixTimeFromTransactionTime(allNewTransactions[3].TransactionTime), time.UTC))
	assert.Equal(t, int64(3), allNewTransactions[3].Amount)
	assert.Equal(t, "Alipay", allNewTransactions[3].OriginalSourceAccountName)
	assert.Equal(t, "", allNewTransactions[3].OriginalDestinationAccountName)
	assert.Equal(t, "", allNewTransactions[3].OriginalCategoryName)

	assert.Equal(t, int64(1234567890), allNewAccounts[0].Uid)
	assert.Equal(t, "Alipay", allNewAccounts[0].Name)
	assert.Equal(t, "CNY", allNewAccounts[0].Currency)

	assert.Equal(t, int64(1234567890), allNewAccounts[1].Uid)
	assert.Equal(t, "", allNewAccounts[1].Name)
	assert.Equal(t, "CNY", allNewAccounts[1].Currency)

	assert.Equal(t, int64(1234567890), allNewSubExpenseCategories[0].Uid)
	assert.Equal(t, "", allNewSubExpenseCategories[0].Name)

	assert.Equal(t, int64(1234567890), allNewSubIncomeCategories[0].Uid)
	assert.Equal(t, "", allNewSubIncomeCategories[0].Name)

	assert.Equal(t, int64(1234567890), allNewSubTransferCategories[0].Uid)
	assert.Equal(t, "", allNewSubTransferCategories[0].Name)
}

func TestAlipayCsvFileImporterParseImportedData_ParseRefundTransaction(t *testing.T) {
	importer := AlipayWebTransactionDataCsvFileImporter
	context := core.NewNullContext()

	user := &models.User{
		Uid:             1234567890,
		DefaultCurrency: "CNY",
	}

	// refund
	data1, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,金额（元）,收/支     ,交易状态    ,\n" +
		"2024-09-01 01:23:45 ,0.12   ,不计收支    ,退款成功    ,\n" +
		"------------------------------------------------------------------------------------\n")
	assert.Nil(t, err)

	allNewTransactions, _, _, _, _, _, err := importer.ParseImportedData(context, user, []byte(data1), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.Nil(t, err)

	assert.Equal(t, int64(1234567890), allNewTransactions[0].Uid)
	assert.Equal(t, models.TRANSACTION_DB_TYPE_EXPENSE, allNewTransactions[0].Type)
	assert.Equal(t, "2024-09-01 01:23:45", utils.FormatUnixTimeToLongDateTime(utils.GetUnixTimeFromTransactionTime(allNewTransactions[0].TransactionTime), time.UTC))
	assert.Equal(t, int64(-12), allNewTransactions[0].Amount)
	assert.Equal(t, "", allNewTransactions[0].OriginalSourceAccountName)
	assert.Equal(t, "", allNewTransactions[0].OriginalCategoryName)

	// tax refund
	data2, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,金额（元）,收/支     ,交易状态    ,\n" +
		"2024-09-01 01:23:45 ,0.12   ,收入      ,退税成功    ,\n" +
		"------------------------------------------------------------------------------------\n")
	assert.Nil(t, err)

	allNewTransactions, _, _, _, _, _, err = importer.ParseImportedData(context, user, []byte(data2), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.Nil(t, err)

	assert.Equal(t, int64(1234567890), allNewTransactions[0].Uid)
	assert.Equal(t, models.TRANSACTION_DB_TYPE_EXPENSE, allNewTransactions[0].Type)
	assert.Equal(t, "2024-09-01 01:23:45", utils.FormatUnixTimeToLongDateTime(utils.GetUnixTimeFromTransactionTime(allNewTransactions[0].TransactionTime), time.UTC))
	assert.Equal(t, int64(-12), allNewTransactions[0].Amount)
	assert.Equal(t, "", allNewTransactions[0].OriginalSourceAccountName)
	assert.Equal(t, "", allNewTransactions[0].OriginalCategoryName)
}

func TestAlipayCsvFileImporterParseImportedData_LoanDisbursement(t *testing.T) {
	const header = "------------------------------------------------------------------------------------\n" +
		"------------------------支付宝（中国）网络技术有限公司  电子客户回单------------------------\n" +
		"交易时间,金额,交易分类,备注,交易对方,商品说明,收/支,收/付款方式,交易状态\n"
	const recordPrefix = "2024-02-10 09:12:30,42.75,信用借还,测试备注,"
	const firstCard = "测试甲银行储蓄卡(1357)"
	const secondCard = "测试乙银行储蓄卡(2468)"
	user := &models.User{Uid: 1, DefaultCurrency: "CNY"}
	accounts := map[string]*models.Account{
		"蚂蚁借呗":     {AccountId: 1, Currency: "CNY"},
		"支付宝余额":    {AccountId: 2, Currency: "CNY"},
		firstCard:  {AccountId: 3, Currency: "CNY"},
		secondCard: {AccountId: 4, Currency: "CNY"},
		"备用金":      {AccountId: 5, Currency: "CNY"},
	}

	tests := []struct {
		name            string
		fields          string
		wantSource      string
		wantDestination string
		wantError       string
	}{
		{"loan to balance", "蚂蚁借呗,蚂蚁借呗放款至余额,不计收支,余额,放款成功", "蚂蚁借呗", "支付宝余额", ""},
		{"short lender name", "借呗,借呗放款至余额,不计收支,支付宝余额,放款成功", "蚂蚁借呗", "支付宝余额", ""},
		{"loan to first card", "蚂蚁借呗,蚂蚁借呗放款至银行卡,不计收支," + firstCard + ",放款成功", "蚂蚁借呗", firstCard, ""},
		{"loan to second card", "借呗,借呗放款至银行卡,不计收支," + secondCard + ",放款成功", "蚂蚁借呗", secondCard, ""},
		{"reserve fund withdrawal with empty method", "备用金,备用金取出至余额,不计收支,,放款成功", "备用金", "支付宝余额", ""},
		{"reserve fund withdrawal with wallet", "备用金,备用金取出至余额,不计收支,余额,放款成功", "备用金", "支付宝余额", ""},
		{"unrelated lender", "其他机构,蚂蚁借呗放款至余额,不计收支,余额,放款成功", "", "", errs.ErrTransactionTypeInvalid.Message},
		{"bank disbursement to balance", "蚂蚁借呗,蚂蚁借呗放款至银行卡,不计收支,余额,放款成功", "", "", errs.ErrTransactionTypeInvalid.Message},
		{"balance disbursement to bank", "蚂蚁借呗,蚂蚁借呗放款至余额,不计收支," + firstCard + ",放款成功", "", "", errs.ErrTransactionTypeInvalid.Message},
		{"missing bank destination", "蚂蚁借呗,蚂蚁借呗放款至银行卡,不计收支,,放款成功", "", "", errs.ErrTransactionTypeInvalid.Message},
		{"missing jiebei wallet method", "借呗,借呗放款至余额,不计收支,,放款成功", "", "", errs.ErrTransactionTypeInvalid.Message},
		{"income instead of transfer", "蚂蚁借呗,蚂蚁借呗放款至余额,收入,余额,放款成功", "", "", errs.ErrTransactionTypeInvalid.Message},
		{"unrecognized status", "蚂蚁借呗,蚂蚁借呗放款至余额,不计收支,余额,放款失败", "", "", errs.ErrTransactionTypeInvalid.Message},
		{"reserve fund product with different lender", "借呗,备用金取出至余额,不计收支,,放款成功", "", "", errs.ErrTransactionTypeInvalid.Message},
		{"reserve fund with different product", "备用金,借呗放款至余额,不计收支,余额,放款成功", "", "", errs.ErrTransactionTypeInvalid.Message},
		{"reserve fund with conflicting destination", "备用金,备用金取出至余额,不计收支," + firstCard + ",放款成功", "", "", errs.ErrTransactionTypeInvalid.Message},
		{"reserve fund withdrawal marked as income", "备用金,备用金取出至余额,收入,,放款成功", "", "", errs.ErrTransactionTypeInvalid.Message},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := simplifiedchinese.GB18030.NewEncoder().String(header + recordPrefix + tt.fields + "\n")
			require.NoError(t, err)
			transactions, _, _, _, _, _, err := AlipayAppTransactionDataCsvFileImporter.ParseImportedData(core.NewNullContext(), user, []byte(data), time.UTC, converter.DefaultImporterOptions, accounts, nil, nil, nil, nil)
			if tt.wantError != "" {
				require.EqualError(t, err, tt.wantError)
				return
			}
			require.NoError(t, err)
			require.Len(t, transactions, 1)
			transaction := transactions[0]
			assert.Equal(t, models.TRANSACTION_DB_TYPE_TRANSFER_OUT, transaction.Type)
			assert.Equal(t, tt.wantSource, transaction.OriginalSourceAccountName)
			assert.Equal(t, tt.wantDestination, transaction.OriginalDestinationAccountName)
			assert.Equal(t, accounts[tt.wantSource].AccountId, transaction.AccountId)
			assert.Equal(t, accounts[tt.wantDestination].AccountId, transaction.RelatedAccountId)
			assert.Equal(t, int64(4275), transaction.Amount)
			assert.Equal(t, int64(4275), transaction.RelatedAccountAmount)
			assert.Equal(t, "信用借还", transaction.OriginalCategoryName)
			assert.Equal(t, "测试备注", transaction.Comment)
		})
	}
}

func TestAlipayCsvFileImporterParseImportedData_CreditCardRepayment(t *testing.T) {
	const header = "------------------------------------------------------------------------------------\n" +
		"------------------------支付宝（中国）网络技术有限公司  电子客户回单------------------------\n" +
		"交易时间,金额,交易对方,商品说明,收/支,收/付款方式,交易状态\n"
	const recordPrefix = "2024-02-11 09:12:30,12.34,"
	const firstCard = "示例甲银行信用卡(1234)"
	const secondCard = "示例乙银行信用卡(5678)"
	const unknownCard = "示例甲银行信用卡(9999)"
	user := &models.User{Uid: 1, DefaultCurrency: "CNY"}
	ledger := []models.Account{
		{AccountId: 1, Category: models.ACCOUNT_CATEGORY_VIRTUAL, Name: "余额"},
		{AccountId: 2, Category: models.ACCOUNT_CATEGORY_CREDIT_CARD, Name: firstCard},
		{AccountId: 3, Category: models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT, Name: "示例甲银行储蓄卡(4321)"},
		{AccountId: 4, Category: models.ACCOUNT_CATEGORY_CREDIT_CARD, Name: secondCard},
		{AccountId: 5, Category: models.ACCOUNT_CATEGORY_CREDIT_CARD, Name: "示例乙银行信用卡(8765)"},
		{AccountId: 6, Category: models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT, Name: "示例丙银行"},
		{AccountId: 7, Category: models.ACCOUNT_CATEGORY_VIRTUAL, Name: "支付宝"},
		{AccountId: 8, Category: models.ACCOUNT_CATEGORY_CREDIT_CARD, Name: "示例丁银行"},
		{AccountId: 9, Category: models.ACCOUNT_CATEGORY_CREDIT_CARD, Name: "示例丁银行信用卡(3456)"},
		{AccountId: 10, Category: models.ACCOUNT_CATEGORY_CREDIT_CARD, Name: "示例戊银行信用卡(7890)", Currency: "USD"},
		{AccountId: 11, Category: models.ACCOUNT_CATEGORY_SAVINGS_ACCOUNT, Name: "示例甲银行"},
	}
	tests := []struct {
		name        string
		fields      string
		wantType    models.TransactionDbType
		sourceID    int64
		targetID    int64
		omitBalance bool
	}{
		{"only credit card despite same-name savings", "示例甲银行,信用卡还款,不计收支,余额,还款成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 1, 2, false},
		{"automatic repayment to only credit card", "示例甲银行,信用卡自动还款,不计收支,余额,还款成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 1, 2, false},
		{"automatic repayment marked transaction successful", "示例甲银行,信用卡自动还款,不计收支,余额,交易成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 1, 2, false},
		{"automatic repayment marked payment successful", "示例甲银行,信用卡自动还款,不计收支,余额,支付成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 1, 2, false},
		{"automatic repayment with two cards", "示例乙银行,信用卡自动还款,不计收支,余额,还款成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 1, 0, false},
		{"fall back to Alipay wallet", "示例甲银行,信用卡还款,不计收支,余额,还款成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 7, 2, true},
		{"two cards", "示例乙银行,信用卡还款,不计收支,余额,还款成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 1, 0, false},
		{"two cards including bare issuer", "示例丁银行,信用卡还款,不计收支,余额,还款成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 1, 0, false},
		{"same-name debit account only", "示例丙银行,信用卡还款,不计收支,余额,还款成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 1, 0, false},
		{"only foreign currency card", "示例戊银行,信用卡还款,不计收支,余额,还款成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 1, 0, false},
		{"explicit card among two", secondCard + ",信用卡还款,不计收支,余额,还款成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 1, 4, false},
		{"unknown explicit card", unknownCard + ",信用卡还款,不计收支,余额,还款成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 1, 0, false},
		{"ordinary transfer", "示例甲银行,普通转账,不计收支,余额,交易成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 1, 11, false},
		{"purchase with card suffix", "商户,日用品,支出," + secondCard + ",交易成功", models.TRANSACTION_DB_TYPE_EXPENSE, 4, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			accounts := make(map[string]*models.Account, len(ledger))
			for _, account := range ledger {
				if account.Currency == "" {
					account.Currency = "CNY"
				}
				account.Type = models.ACCOUNT_TYPE_SINGLE_ACCOUNT
				accounts[account.Name] = &account
			}
			if tt.omitBalance {
				delete(accounts, "余额")
			}
			data, err := simplifiedchinese.GB18030.NewEncoder().String(header + recordPrefix + tt.fields + "\n")
			require.NoError(t, err)
			transactions, _, _, _, _, _, err := AlipayAppTransactionDataCsvFileImporter.ParseImportedData(core.NewNullContext(), user, []byte(data), time.UTC, converter.DefaultImporterOptions, accounts, nil, nil, nil, nil)
			require.NoError(t, err)
			require.Len(t, transactions, 1)
			transaction := transactions[0]
			assert.Equal(t, tt.wantType, transaction.Type)
			assert.Equal(t, tt.sourceID, transaction.AccountId)
			assert.Equal(t, tt.targetID, transaction.RelatedAccountId)
			assert.Equal(t, int64(1234), transaction.Amount)
			fields := strings.Split(tt.fields, ",")
			assert.Equal(t, fields[3], transaction.OriginalSourceAccountName)
			if tt.wantType == models.TRANSACTION_DB_TYPE_TRANSFER_OUT {
				assert.Equal(t, fields[0], transaction.OriginalDestinationAccountName)
			}
		})
	}
}

func TestAlipayCsvFileImporterParseImportedData_AccountAliases(t *testing.T) {
	const header = "------------------------------------------------------------------------------------\n" +
		"------------------------支付宝（中国）网络技术有限公司  电子客户回单------------------------\n" +
		"交易时间,金额,交易对方,商品说明,收/支,收/付款方式,交易状态\n"
	const fundCompany = "天弘基金管理有限公司"
	const card = "示例银行信用卡(1234)"
	const debitCard = "示例银行储蓄卡(1357)"
	const threeFundingSources = debitCard + "&余额&余额宝"
	const twoFundingSources = "余额&余额宝"
	user := &models.User{Uid: 1, DefaultCurrency: "CNY", Language: "en"}
	ledger := []models.Account{
		{AccountId: 1, Name: "支付宝余额", Category: models.ACCOUNT_CATEGORY_VIRTUAL},
		{AccountId: 2, Name: "余额宝", Category: models.ACCOUNT_CATEGORY_INVESTMENT},
		{AccountId: 3, Name: "花呗", Category: models.ACCOUNT_CATEGORY_CREDIT_CARD},
		{AccountId: 4, Name: card, Category: models.ACCOUNT_CATEGORY_CREDIT_CARD},
		{AccountId: 5, Name: debitCard, Category: models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT},
		{AccountId: 6, Name: "示例收款人", Category: models.ACCOUNT_CATEGORY_VIRTUAL},
		{AccountId: 7, Name: "蚂蚁借呗", Category: models.ACCOUNT_CATEGORY_DEBT},
	}
	tests := []struct {
		name               string
		fields             string
		wantType           models.TransactionDbType
		source, target     string
		sourceID, targetID int64
	}{
		{"wallet income", "示例付款人,红包,收入,支付宝,交易成功", models.TRANSACTION_DB_TYPE_INCOME, "支付宝", "", 1, 0},
		{"implicit wallet income in English", "示例付款人,红包,收入,,交易成功", models.TRANSACTION_DB_TYPE_INCOME, "Alipay", "", 1, 0},
		{"balance expense", "示例商户,日用品,支出,余额,交易成功", models.TRANSACTION_DB_TYPE_EXPENSE, "余额", "", 1, 0},
		{"red packet as sole payment account", "示例商户,日用品,支出,红包,交易成功", models.TRANSACTION_DB_TYPE_EXPENSE, "红包", "", 1, 0},
		{"three funding sources without subtotals", "示例商户,日用品,支出," + threeFundingSources + ",交易成功", models.TRANSACTION_DB_TYPE_EXPENSE, threeFundingSources, "", 0, 0},
		{"two funding sources without subtotals", "示例商户,日用品,支出," + twoFundingSources + ",交易成功", models.TRANSACTION_DB_TYPE_EXPENSE, twoFundingSources, "", 0, 0},
		{"three funding sources to known destination", card + ",普通转账,不计收支," + threeFundingSources + ",交易成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, threeFundingSources, card, 0, 4},
		{"two funding sources to known destination", debitCard + ",普通转账,不计收支," + twoFundingSources + ",交易成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, twoFundingSources, debitCard, 0, 5},
		{"wallet top up from the stated debit card", "示例收款人,充值-普通充值,不计收支," + debitCard + ",交易成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, debitCard, "Alipay", 5, 1},
		{"wallet top up without a funding account", "示例收款人,充值-普通充值,不计收支,,交易成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, "", "Alipay", 0, 1},
		{"quick withdrawal to the stated debit card", "示例收款人,提现-快速提现,不计收支," + debitCard + ",交易成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, "Alipay", debitCard, 1, 5},
		{"quick withdrawal without receiving account details", ",提现-快速提现,不计收支,,交易成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, "Alipay", "", 1, 0},
		{"Huabei expense", "示例商户,日用品,支出,蚂蚁花呗,交易成功", models.TRANSACTION_DB_TYPE_EXPENSE, "蚂蚁花呗", "", 3, 0},
		{"wallet to investment", fundCompany + ",普通转入,不计收支,余额&红包,交易成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, "余额&红包", fundCompany, 1, 2},
		{"investment to wallet", "余额,普通转账,不计收支," + fundCompany + ",交易成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, fundCompany, "余额", 2, 1},
		{"wallet to Huabei", "蚂蚁花呗,普通转账,不计收支,支付宝,交易成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, "支付宝", "蚂蚁花呗", 1, 3},
		{"repay Jiebei to its short name", "借呗,借呗还款,不计收支,余额宝,还款成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, "余额宝", "借呗", 2, 7},
		{"Jiebei repayment with mixed funding remains unresolved", "借呗,借呗还款,不计收支,余额&余额宝,交易成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, "余额&余额宝", "借呗", 0, 7},
		{"unrelated repayment to the same party", "借呗,其他还款,不计收支,余额宝,还款成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, "余额宝", "借呗", 2, 0},
		{"different party for the same product", "其他机构,借呗还款,不计收支,余额宝,还款成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, "余额宝", "其他机构", 2, 0},
		{"investment income", fundCompany + ",余额宝-2024.02.10-收益发放,收入,余额宝,交易成功", models.TRANSACTION_DB_TYPE_INCOME, "余额宝", "", 2, 0},
		{"investment income without payment method", fundCompany + ",余额宝-2024.02.10-收益发放,收入,,交易成功", models.TRANSACTION_DB_TYPE_INCOME, "余额宝", "", 2, 0},
		{"Yuebao withdrawal to wallet with a person's name", "示例收款人,余额宝-转出到余额,不计收支,余额宝,交易成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, "余额宝", "支付宝余额", 2, 1},
		{"one-off Yuebao purchase from debit card", fundCompany + ",余额宝-单次转入,支出," + debitCard + ",交易成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, debitCard, "余额宝", 5, 2},
		{"one-off Yuebao purchase from wallet", fundCompany + ",余额宝-单次转入,支出,余额,支付成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, "余额", "余额宝", 1, 2},
		{"one-off Yuebao purchase without funding source", fundCompany + ",余额宝-单次转入,支出,,交易成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, "", "余额宝", 0, 2},
		{"one-off Yuebao purchase naming the destination as its source", fundCompany + ",余额宝-单次转入,支出,余额宝,交易成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, "余额宝", "余额宝", 0, 2},
		{"another fund's one-off purchase remains an expense", fundCompany + ",示例基金-单次转入,支出," + debitCard + ",交易成功", models.TRANSACTION_DB_TYPE_EXPENSE, debitCard, "", 5, 0},
		{"fund company as merchant", fundCompany + ",日用品,支出," + card + ",交易成功", models.TRANSACTION_DB_TYPE_EXPENSE, card, "", 4, 0},
		{"credit card repayment", "示例银行,信用卡还款,不计收支,余额&红包,还款成功", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, "余额&红包", "示例银行", 1, 4},
	}

	shortJiebei := models.Account{AccountId: 8, Name: "借呗", Category: models.ACCOUNT_CATEGORY_DEBT}
	for _, fixture := range []struct {
		name   string
		ledger []models.Account
	}{{"existing accounts", ledger}, {"explicit Jiebei account", append(ledger, shortJiebei)}, {"empty ledger", nil}} {
		t.Run(fixture.name, func(t *testing.T) {
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					accounts := make(map[string]*models.Account, len(fixture.ledger))
					for _, account := range fixture.ledger {
						account.Currency = "CNY"
						account.Type = models.ACCOUNT_TYPE_SINGLE_ACCOUNT
						accounts[account.Name] = &account
					}
					data, err := simplifiedchinese.GB18030.NewEncoder().String(header + "2024-02-11 09:12:30,12.34," + tt.fields + "\n")
					require.NoError(t, err)
					transactions, _, _, _, _, _, err := AlipayAppTransactionDataCsvFileImporter.ParseImportedData(core.NewNullContext(), user, []byte(data), time.UTC, converter.DefaultImporterOptions, accounts, nil, nil, nil, nil)
					require.NoError(t, err)
					require.Len(t, transactions, 1)
					transaction := transactions[0]
					assert.Equal(t, tt.wantType, transaction.Type)
					assert.Equal(t, int64(1234), transaction.Amount)
					if tt.wantType == models.TRANSACTION_DB_TYPE_TRANSFER_OUT {
						assert.Equal(t, int64(1234), transaction.RelatedAccountAmount)
					}
					assert.Equal(t, tt.source, transaction.OriginalSourceAccountName)
					assert.Equal(t, tt.target, transaction.OriginalDestinationAccountName)
					sourceID, targetID := tt.sourceID, tt.targetID
					if tt.target == shortJiebei.Name && fixture.name == "explicit Jiebei account" {
						targetID = shortJiebei.AccountId
					}
					if len(fixture.ledger) == 0 {
						sourceID, targetID = 0, 0
					}
					assert.Equal(t, sourceID, transaction.AccountId)
					assert.Equal(t, targetID, transaction.RelatedAccountId)
				})
			}
		})
	}
}

func TestAlipayCsvFileImporterParseImportedData_RedPacketOutsidePaymentMethod(t *testing.T) {
	const accountName = "示例银行信用卡(1234)"
	const header = "------------------------------------------------------------------------------------\n" +
		"------------------------支付宝（中国）网络技术有限公司  电子客户回单------------------------\n" +
		"交易时间,金额,收/支,收/付款方式,交易状态,交易对方,商品说明,交易分类,备注\n"
	const prefix = "2000-01-01 00:00:00,3.21,支出," + accountName + ",交易成功,"
	rows := prefix + "红包,模拟商品,模拟分类,模拟备注\n" +
		prefix + "模拟商户,模拟商品,模拟分类,红包\n" +
		prefix + "模拟商户,模拟商品,红包,模拟备注\n"
	data, err := simplifiedchinese.GB18030.NewEncoder().String(header + rows)
	require.NoError(t, err)
	user := &models.User{Uid: 1, DefaultCurrency: "CNY"}
	accounts := map[string]*models.Account{
		accountName: {AccountId: 1, Name: accountName, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, Category: models.ACCOUNT_CATEGORY_CREDIT_CARD, Currency: "CNY"},
		"支付宝余额":     {AccountId: 2, Name: "支付宝余额", Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, Category: models.ACCOUNT_CATEGORY_VIRTUAL, Currency: "CNY"},
	}
	transactions, _, _, _, _, _, err := AlipayAppTransactionDataCsvFileImporter.ParseImportedData(core.NewNullContext(), user, []byte(data), time.UTC, converter.DefaultImporterOptions, accounts, nil, nil, nil, nil)
	require.NoError(t, err)
	require.Len(t, transactions, 3)
	for _, transaction := range transactions {
		assert.Equal(t, accountName, transaction.OriginalSourceAccountName)
		assert.Equal(t, int64(1), transaction.AccountId)
		assert.Equal(t, int64(321), transaction.Amount)
	}
	assert.Equal(t, "红包", transactions[1].Comment)
	assert.Equal(t, "红包", transactions[2].OriginalCategoryName)
}

func TestAlipayCsvFileImporterParseImportedData_PaymentWithDiscount(t *testing.T) {
	const header = "------------------------------------------------------------------------------------\n" +
		"------------------------支付宝（中国）网络技术有限公司  电子客户回单------------------------\n" +
		"交易时间,金额,交易对方,商品说明,收/支,收/付款方式,交易状态\n"
	const firstCard = "示例甲银行信用卡(1234)"
	const secondCard = "示例乙银行信用卡(5678)"
	ledger := []models.Account{
		{AccountId: 1, Name: firstCard, Category: models.ACCOUNT_CATEGORY_CREDIT_CARD},
		{AccountId: 2, Name: secondCard, Category: models.ACCOUNT_CATEGORY_CREDIT_CARD},
		{AccountId: 3, Name: "花呗", Category: models.ACCOUNT_CATEGORY_CREDIT_CARD},
		{AccountId: 4, Name: "余额宝", Category: models.ACCOUNT_CATEGORY_INVESTMENT},
		{AccountId: 5, Name: "花呗分期(12期)", Category: models.ACCOUNT_CATEGORY_CREDIT_CARD},
	}
	tests := []struct {
		method    string
		accountID int64
	}{
		{firstCard + "&奖励金抵扣", 1},
		{firstCard + "&订单优惠", 1},
		{secondCard + "&商家折扣", 2},
		{secondCard + "&红包&商家折扣", 2},
		{"花呗&红包", 3},
		{"花呗&奖励金抵扣", 3},
		{"余额宝&奖励金抵扣", 4},
		{firstCard + "&优惠", 1},
		{secondCard + "&奖励金", 2},
		{"花呗&商家代金券", 3},
		{firstCard + "&口碑随机立减", 1},
		{"花呗&口碑立减", 3},
		{"余额宝&基金份额红包", 4},
		{secondCard + "&现金抵价券", 2},
		{firstCard + "&每周二权益日立减", 1},
		{"花呗分期", 3},
		{"花呗分期&商家代金券", 3},
		{"花呗分期(3期)", 3},
		{"花呗分期(6期)", 3},
		{"花呗分期（6期）", 3},
		{"花呗分期(12期)", 5},
		{"花呗&花呗立减", 3},
		{"花呗分期(0期)", 0},
		{"花呗分期(6期)&余额", 0},
		{"余额宝&花呗立减", 0},
		{firstCard + "&" + secondCard, 0},
		{firstCard + "&红包&余额宝", 0},
		{secondCard + "&商家折扣&未知方式", 0},
		{"示例甲银行信用卡(9999)&奖励金抵扣", 0},
	}
	user := &models.User{Uid: 1, DefaultCurrency: "CNY"}
	for _, tt := range tests {
		t.Run(tt.method, func(t *testing.T) {
			accounts := make(map[string]*models.Account, len(ledger))
			for _, account := range ledger {
				account.Type = models.ACCOUNT_TYPE_SINGLE_ACCOUNT
				account.Currency = "CNY"
				accounts[account.Name] = &account
			}
			record := "2024-02-11 09:12:30,17.42,示例商户,日用品,支出," + tt.method + ",交易成功\n"
			data, err := simplifiedchinese.GB18030.NewEncoder().String(header + record)
			require.NoError(t, err)
			transactions, _, _, _, _, _, err := AlipayAppTransactionDataCsvFileImporter.ParseImportedData(core.NewNullContext(), user, []byte(data), time.UTC, converter.DefaultImporterOptions, accounts, nil, nil, nil, nil)
			require.NoError(t, err)
			require.Len(t, transactions, 1)
			transaction := transactions[0]
			assert.Equal(t, models.TRANSACTION_DB_TYPE_EXPENSE, transaction.Type)
			assert.Equal(t, tt.method, transaction.OriginalSourceAccountName)
			assert.Equal(t, tt.accountID, transaction.AccountId)
			assert.Equal(t, int64(1742), transaction.Amount)
		})
	}
}

func TestAlipayCsvFileImporterParseImportedData_YuebaoWithdrawalToBankCard(t *testing.T) {
	const header = "------------------------------------------------------------------------------------\n" +
		"------------------------支付宝（中国）网络技术有限公司  电子客户回单------------------------\n" +
		"交易时间,金额,交易对方,商品说明,收/支,收/付款方式,交易状态\n"
	const bank = "示例银行"
	const firstCard = bank + "储蓄卡(1234)"
	const secondCard = bank + "储蓄卡(5678)"
	const unknownCard = bank + "储蓄卡(9999)"
	const creditCard = bank + "信用卡(1234)"
	const withdrawal = "余额宝-转出到银行卡"
	user := &models.User{Uid: 1, DefaultCurrency: "CNY"}
	ledger := []models.Account{
		{AccountId: 1, Name: "余额宝", Category: models.ACCOUNT_CATEGORY_INVESTMENT},
		{AccountId: 2, Name: firstCard, Category: models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT},
		{AccountId: 3, Name: secondCard, Category: models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT},
		{AccountId: 4, Name: creditCard, Category: models.ACCOUNT_CATEGORY_CREDIT_CARD},
		{AccountId: 5, Name: bank, Category: models.ACCOUNT_CATEGORY_SAVINGS_ACCOUNT},
	}
	tests := []struct {
		name, product, paymentMethod string
		source, destination          string
		sourceID, destinationID      int64
	}{
		{"first debit card despite same suffix on a credit card", withdrawal, firstCard, "余额宝", firstCard, 1, 2},
		{"second debit card", withdrawal, secondCard, "余额宝", secondCard, 1, 3},
		{"unknown card number", withdrawal, unknownCard, "余额宝", unknownCard, 1, 0},
		{"payment method is a credit card", withdrawal, creditCard, "余额宝", creditCard, 1, 0},
		{"missing card details despite exact bank account", withdrawal, "", "余额宝", bank, 1, 0},
		{"payment method placeholder", withdrawal, "/", "余额宝", bank, 1, 0},
		{"payment method names only the source", withdrawal, "余额宝", "余额宝", bank, 1, 0},
		{"ordinary transfer out", "普通转出", firstCard, firstCard, bank, 2, 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			accounts := make(map[string]*models.Account, len(ledger))
			for _, account := range ledger {
				account.Type = models.ACCOUNT_TYPE_SINGLE_ACCOUNT
				account.Currency = "CNY"
				accounts[account.Name] = &account
			}
			record := "2024-02-11 09:12:30,12.34," + bank + "," + tt.product + ",不计收支," + tt.paymentMethod + ",交易成功\n"
			data, err := simplifiedchinese.GB18030.NewEncoder().String(header + record)
			require.NoError(t, err)
			transactions, _, _, _, _, _, err := AlipayAppTransactionDataCsvFileImporter.ParseImportedData(core.NewNullContext(), user, []byte(data), time.UTC, converter.DefaultImporterOptions, accounts, nil, nil, nil, nil)
			require.NoError(t, err)
			require.Len(t, transactions, 1)
			transaction := transactions[0]
			assert.Equal(t, models.TRANSACTION_DB_TYPE_TRANSFER_OUT, transaction.Type)
			assert.Equal(t, tt.source, transaction.OriginalSourceAccountName)
			assert.Equal(t, tt.destination, transaction.OriginalDestinationAccountName)
			assert.Equal(t, tt.sourceID, transaction.AccountId)
			assert.Equal(t, tt.destinationID, transaction.RelatedAccountId)
			assert.Equal(t, int64(1234), transaction.Amount)
			assert.Equal(t, int64(1234), transaction.RelatedAccountAmount)
		})
	}
}

func TestAlipayCsvFileImporterParseImportedData_ParseInvestmentRefundTransaction(t *testing.T) {
	importer := AlipayAppTransactionDataCsvFileImporter
	context := core.NewNullContext()

	user := &models.User{
		Uid:             1234567890,
		DefaultCurrency: "CNY",
	}

	data1, err := simplifiedchinese.GB18030.NewEncoder().String("------------------------------------------------------------------------------------\n" +
		"导出信息：\n" +
		"姓名：xxx\n" +
		"支付宝账户：xxx@xxx.xxx\n" +
		"起始时间：[2024-01-01 00:00:00]    终止时间：[2024-09-01 23:59:59]\n" +
		"导出交易类型：[全部]\n" +
		"------------------------支付宝（中国）网络技术有限公司  电子客户回单------------------------\n" +
		"交易时间,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,\n" +
		"2024-09-01 01:00:00,Test Account2,xxx-买入,不计收支,0.01,Test Account,退款成功,\n" +
		"2024-09-01 02:00:00,Test Account2,xxx-买入退款,不计收支,0.01,Test Account,退款成功,\n")

	allNewTransactions, _, _, _, _, _, err := importer.ParseImportedData(context, user, []byte(data1), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.Nil(t, err)

	assert.Equal(t, 2, len(allNewTransactions))

	assert.Equal(t, int64(1234567890), allNewTransactions[0].Uid)
	assert.Equal(t, models.TRANSACTION_DB_TYPE_TRANSFER_OUT, allNewTransactions[0].Type)
	assert.Equal(t, "2024-09-01 01:00:00", utils.FormatUnixTimeToLongDateTime(utils.GetUnixTimeFromTransactionTime(allNewTransactions[0].TransactionTime), time.UTC))
	assert.Equal(t, int64(1), allNewTransactions[0].Amount)
	assert.Equal(t, "Test Account", allNewTransactions[0].OriginalSourceAccountName)
	assert.Equal(t, "Test Account2", allNewTransactions[0].OriginalDestinationAccountName)

	assert.Equal(t, int64(1234567890), allNewTransactions[1].Uid)
	assert.Equal(t, models.TRANSACTION_DB_TYPE_TRANSFER_OUT, allNewTransactions[1].Type)
	assert.Equal(t, "2024-09-01 02:00:00", utils.FormatUnixTimeToLongDateTime(utils.GetUnixTimeFromTransactionTime(allNewTransactions[1].TransactionTime), time.UTC))
	assert.Equal(t, int64(1), allNewTransactions[1].Amount)
	assert.Equal(t, "Test Account2", allNewTransactions[1].OriginalSourceAccountName)
	assert.Equal(t, "Test Account", allNewTransactions[1].OriginalDestinationAccountName)
}

func TestAlipayCsvFileImporterParseImportedData_ParseInvalidTime(t *testing.T) {
	importer := AlipayWebTransactionDataCsvFileImporter
	context := core.NewNullContext()

	user := &models.User{
		Uid:             1234567890,
		DefaultCurrency: "CNY",
	}

	data1, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,金额（元）,收/支     ,交易状态    ,\n" +
		"2024-09-01T12:34:56 ,0.12   ,收入      ,交易成功    ,\n" +
		"------------------------------------------------------------------------------------\n")
	assert.Nil(t, err)

	_, _, _, _, _, _, err = importer.ParseImportedData(context, user, []byte(data1), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.EqualError(t, err, errs.ErrTransactionTimeInvalid.Message)

	data2, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,金额（元）,收/支     ,交易状态    ,\n" +
		"09/01/2024 12:34:56 ,0.12   ,收入      ,交易成功    ,\n" +
		"------------------------------------------------------------------------------------\n")
	assert.Nil(t, err)

	_, _, _, _, _, _, err = importer.ParseImportedData(context, user, []byte(data2), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.EqualError(t, err, errs.ErrTransactionTimeInvalid.Message)
}

func TestAlipayCsvFileImporterParseImportedData_ParseInvalidType(t *testing.T) {
	importer := AlipayWebTransactionDataCsvFileImporter
	context := core.NewNullContext()

	user := &models.User{
		Uid:             1234567890,
		DefaultCurrency: "CNY",
	}

	data, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,金额（元）,收/支     ,交易状态    ,\n" +
		"2024-09-01 12:34:56 ,0.12   ,        ,交易成功    ,\n" +
		"------------------------------------------------------------------------------------\n")
	assert.Nil(t, err)

	_, _, _, _, _, _, err = importer.ParseImportedData(context, user, []byte(data), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.EqualError(t, err, errs.ErrTransactionTypeInvalid.Message)
}

func TestAlipayCsvFileImporterParseImportedData_ParseAccountName(t *testing.T) {
	importer := AlipayWebTransactionDataCsvFileImporter
	context := core.NewNullContext()

	user := &models.User{
		Uid:             1234567890,
		DefaultCurrency: "CNY",
	}

	// income to alipay wallet
	data1, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,交易对方            ,金额（元）,收/支     ,交易状态    ,\n" +
		"2024-09-01 12:34:56 ,test                ,0.12   ,收入      ,交易成功    ,\n" +
		"------------------------------------------------------------------------------------\n")
	assert.Nil(t, err)

	allNewTransactions, _, _, _, _, _, err := importer.ParseImportedData(context, user, []byte(data1), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.Nil(t, err)

	assert.Equal(t, 1, len(allNewTransactions))
	assert.Equal(t, "Alipay", allNewTransactions[0].OriginalSourceAccountName)

	// refund to other account
	data2, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,交易对方            ,金额（元）,收/支     ,交易状态    ,\n" +
		"2024-09-01 12:34:56 ,test                ,0.12   ,不计收支    ,退款成功    ,\n" +
		"------------------------------------------------------------------------------------\n")
	assert.Nil(t, err)

	allNewTransactions, _, _, _, _, _, err = importer.ParseImportedData(context, user, []byte(data2), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.Nil(t, err)

	assert.Equal(t, 1, len(allNewTransactions))
	assert.Equal(t, "", allNewTransactions[0].OriginalSourceAccountName)

	// transfer to alipay wallet
	data3, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,交易对方            ,商品名称                ,金额（元）,收/支     ,交易状态    ,\n" +
		"2024-09-01 12:34:56 ,test                ,充值-普通充值             ,0.12   ,不计收支    ,交易成功    ,\n" +
		"------------------------------------------------------------------------------------\n")
	assert.Nil(t, err)

	allNewTransactions, _, _, _, _, _, err = importer.ParseImportedData(context, user, []byte(data3), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.Nil(t, err)

	assert.Equal(t, 1, len(allNewTransactions))
	assert.Equal(t, "", allNewTransactions[0].OriginalSourceAccountName)
	assert.Equal(t, "Alipay", allNewTransactions[0].OriginalDestinationAccountName)

	// transfer from alipay wallet
	data4, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,交易对方            ,商品名称                ,金额（元）,收/支     ,交易状态    ,\n" +
		"2024-09-01 12:34:56 ,test                ,提现-实时提现             ,0.12   ,不计收支    ,交易成功    ,\n" +
		"------------------------------------------------------------------------------------\n")
	assert.Nil(t, err)

	allNewTransactions, _, _, _, _, _, err = importer.ParseImportedData(context, user, []byte(data4), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.Nil(t, err)

	assert.Equal(t, 1, len(allNewTransactions))
	assert.Equal(t, "Alipay", allNewTransactions[0].OriginalSourceAccountName)
	assert.Equal(t, "test", allNewTransactions[0].OriginalDestinationAccountName)

	// transfer in
	data5, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,交易对方            ,商品名称                ,金额（元）,收/支     ,交易状态    ,\n" +
		"2024-09-01 12:34:56 ,test                ,xx-转入             ,0.12   ,不计收支    ,交易成功    ,\n" +
		"------------------------------------------------------------------------------------\n")
	assert.Nil(t, err)

	allNewTransactions, _, _, _, _, _, err = importer.ParseImportedData(context, user, []byte(data5), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.Nil(t, err)

	assert.Equal(t, 1, len(allNewTransactions))
	assert.Equal(t, "", allNewTransactions[0].OriginalSourceAccountName)
	assert.Equal(t, "test", allNewTransactions[0].OriginalDestinationAccountName)

	// transfer out
	data6, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,交易对方            ,商品名称                ,金额（元）,收/支     ,交易状态    ,\n" +
		"2024-09-01 12:34:56 ,test                ,xx-转出             ,0.12   ,不计收支    ,交易成功    ,\n" +
		"------------------------------------------------------------------------------------\n")
	assert.Nil(t, err)

	allNewTransactions, _, _, _, _, _, err = importer.ParseImportedData(context, user, []byte(data6), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.Nil(t, err)

	assert.Equal(t, 1, len(allNewTransactions))
	assert.Equal(t, "", allNewTransactions[0].OriginalSourceAccountName)
	assert.Equal(t, "test", allNewTransactions[0].OriginalDestinationAccountName)

	// repayment
	data7, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,交易对方            ,商品名称                ,金额（元）,收/支     ,交易状态    ,\n" +
		"2024-09-01 12:34:56 ,test                ,xx还款             ,0.12   ,不计收支    ,交易成功    ,\n" +
		"------------------------------------------------------------------------------------\n")
	assert.Nil(t, err)

	allNewTransactions, _, _, _, _, _, err = importer.ParseImportedData(context, user, []byte(data7), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.Nil(t, err)

	assert.Equal(t, 1, len(allNewTransactions))
	assert.Equal(t, "", allNewTransactions[0].OriginalSourceAccountName)
	assert.Equal(t, "test", allNewTransactions[0].OriginalDestinationAccountName)
}

func TestAlipayCsvFileImporterParseImportedData_ParseCategory(t *testing.T) {
	importer := AlipayAppTransactionDataCsvFileImporter
	context := core.NewNullContext()

	user := &models.User{
		Uid:             1234567890,
		DefaultCurrency: "CNY",
	}

	data1, err := simplifiedchinese.GB18030.NewEncoder().String("------------------------------------------------------------------------------------\n" +
		"导出信息：\n" +
		"姓名：xxx\n" +
		"支付宝账户：xxx@xxx.xxx\n" +
		"起始时间：[2024-01-01 00:00:00]    终止时间：[2024-09-01 23:59:59]\n" +
		"导出交易类型：[全部]\n" +
		"------------------------支付宝（中国）网络技术有限公司  电子客户回单------------------------\n" +
		"交易时间,交易分类,商品说明,收/支,金额,交易状态,\n" +
		"2024-09-01 01:23:45,Test Category,xxxx,收入,0.12,交易成功,\n" +
		"2024-09-01 12:34:56,Test Category2,xxxx,支出,123.45,交易成功,\n" +
		"2024-09-01 23:59:59,Test Category3,充值-普通充值,不计收支,0.05,交易成功,\n")
	assert.Nil(t, err)

	allNewTransactions, _, allNewSubExpenseCategories, allNewSubIncomeCategories, allNewSubTransferCategories, _, err := importer.ParseImportedData(context, user, []byte(data1), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.Nil(t, err)

	assert.Equal(t, 3, len(allNewTransactions))
	assert.Equal(t, 1, len(allNewSubExpenseCategories))
	assert.Equal(t, 1, len(allNewSubIncomeCategories))
	assert.Equal(t, 1, len(allNewSubTransferCategories))

	assert.Equal(t, int64(1234567890), allNewSubExpenseCategories[0].Uid)
	assert.Equal(t, "Test Category2", allNewSubExpenseCategories[0].Name)

	assert.Equal(t, int64(1234567890), allNewSubIncomeCategories[0].Uid)
	assert.Equal(t, "Test Category", allNewSubIncomeCategories[0].Name)

	assert.Equal(t, int64(1234567890), allNewSubTransferCategories[0].Uid)
	assert.Equal(t, "Test Category3", allNewSubTransferCategories[0].Name)
}

func TestAlipayCsvFileImporterParseImportedData_ParseRelatedAccount(t *testing.T) {
	importer := AlipayAppTransactionDataCsvFileImporter
	context := core.NewNullContext()

	user := &models.User{
		Uid:             1234567890,
		DefaultCurrency: "CNY",
	}

	data1, err := simplifiedchinese.GB18030.NewEncoder().String("------------------------------------------------------------------------------------\n" +
		"导出信息：\n" +
		"姓名：xxx\n" +
		"支付宝账户：xxx@xxx.xxx\n" +
		"起始时间：[2024-01-01 00:00:00]    终止时间：[2024-09-01 23:59:59]\n" +
		"导出交易类型：[全部]\n" +
		"------------------------支付宝（中国）网络技术有限公司  电子客户回单------------------------\n" +
		"交易时间,交易对方,商品说明,收/支,金额,收/付款方式,交易状态,备注,\n" +
		"2024-09-01 00:00:00,xxx,xxx-收益发放,不计收支,0.01,Test Account,交易成功,earning,\n" +
		"2024-09-01 01:00:00,Test Account2,xxx-买入,不计收支,0.01,Test Account,交易成功,purchase investment,\n" +
		"2024-09-01 02:00:00,Test Account2,xxx-卖出至xxx,不计收支,0.01,Test Account,交易成功,sell investment,\n" +
		"2024-09-01 03:00:00,xxx,充值-普通充值,不计收支,0.01,Test Account,交易成功,transfer to alipay wallet,\n" +
		"2024-09-01 04:00:00,Test Account3,提现-实时提现,不计收支,0.01,Test Account,交易成功,transfer from alipay wallet,\n" +
		"2024-09-01 05:00:00,Test Account3,xxx-单次转入,不计收支,0.01,Test Account,交易成功,transfer in,\n" +
		"2024-09-01 06:00:00,Test Account3,xxx-转出到银行卡,不计收支,0.01,Test Account,交易成功,transfer out,\n" +
		"2024-09-01 07:00:00,Test Account3,转账xxx,不计收支,0.01,Test Account,交易成功,transfer,\n" +
		"2024-09-01 08:00:00,Test Account4,信用卡还款,不计收支,0.01,Test Account,还款成功,repayment,\n")
	assert.Nil(t, err)

	allNewTransactions, allNewAccounts, _, _, _, _, err := importer.ParseImportedData(context, user, []byte(data1), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.Nil(t, err)

	assert.Equal(t, 9, len(allNewTransactions))
	assert.Equal(t, 6, len(allNewAccounts))

	assert.Equal(t, models.TRANSACTION_DB_TYPE_INCOME, allNewTransactions[0].Type)
	assert.Equal(t, int64(1234567890), allNewTransactions[0].Uid)
	assert.Equal(t, int64(1), allNewTransactions[0].Amount)
	assert.Equal(t, "Test Account", allNewTransactions[0].OriginalSourceAccountName)
	assert.Equal(t, "", allNewTransactions[0].OriginalDestinationAccountName)
	assert.Equal(t, "earning", allNewTransactions[0].Comment)

	assert.Equal(t, models.TRANSACTION_DB_TYPE_TRANSFER_OUT, allNewTransactions[1].Type)
	assert.Equal(t, int64(1234567890), allNewTransactions[1].Uid)
	assert.Equal(t, int64(1), allNewTransactions[1].Amount)
	assert.Equal(t, "Test Account", allNewTransactions[1].OriginalSourceAccountName)
	assert.Equal(t, "Test Account2", allNewTransactions[1].OriginalDestinationAccountName)
	assert.Equal(t, "purchase investment", allNewTransactions[1].Comment)

	assert.Equal(t, models.TRANSACTION_DB_TYPE_TRANSFER_OUT, allNewTransactions[2].Type)
	assert.Equal(t, int64(1234567890), allNewTransactions[2].Uid)
	assert.Equal(t, int64(1), allNewTransactions[2].Amount)
	assert.Equal(t, "Test Account2", allNewTransactions[2].OriginalSourceAccountName)
	assert.Equal(t, "Test Account", allNewTransactions[2].OriginalDestinationAccountName)
	assert.Equal(t, "sell investment", allNewTransactions[2].Comment)

	assert.Equal(t, models.TRANSACTION_DB_TYPE_TRANSFER_OUT, allNewTransactions[3].Type)
	assert.Equal(t, int64(1234567890), allNewTransactions[3].Uid)
	assert.Equal(t, int64(1), allNewTransactions[3].Amount)
	assert.Equal(t, "", allNewTransactions[3].OriginalSourceAccountName)
	assert.Equal(t, "Alipay", allNewTransactions[3].OriginalDestinationAccountName)
	assert.Equal(t, "transfer to alipay wallet", allNewTransactions[3].Comment)

	assert.Equal(t, models.TRANSACTION_DB_TYPE_TRANSFER_OUT, allNewTransactions[4].Type)
	assert.Equal(t, int64(1234567890), allNewTransactions[4].Uid)
	assert.Equal(t, int64(1), allNewTransactions[4].Amount)
	assert.Equal(t, "Alipay", allNewTransactions[4].OriginalSourceAccountName)
	assert.Equal(t, "Test Account3", allNewTransactions[4].OriginalDestinationAccountName)
	assert.Equal(t, "transfer from alipay wallet", allNewTransactions[4].Comment)

	assert.Equal(t, models.TRANSACTION_DB_TYPE_TRANSFER_OUT, allNewTransactions[5].Type)
	assert.Equal(t, int64(1234567890), allNewTransactions[5].Uid)
	assert.Equal(t, int64(1), allNewTransactions[5].Amount)
	assert.Equal(t, "Test Account", allNewTransactions[5].OriginalSourceAccountName)
	assert.Equal(t, "Test Account3", allNewTransactions[5].OriginalDestinationAccountName)
	assert.Equal(t, "transfer in", allNewTransactions[5].Comment)

	assert.Equal(t, models.TRANSACTION_DB_TYPE_TRANSFER_OUT, allNewTransactions[6].Type)
	assert.Equal(t, int64(1234567890), allNewTransactions[6].Uid)
	assert.Equal(t, int64(1), allNewTransactions[6].Amount)
	assert.Equal(t, "Test Account", allNewTransactions[6].OriginalSourceAccountName)
	assert.Equal(t, "Test Account3", allNewTransactions[6].OriginalDestinationAccountName)
	assert.Equal(t, "transfer out", allNewTransactions[6].Comment)

	assert.Equal(t, models.TRANSACTION_DB_TYPE_TRANSFER_OUT, allNewTransactions[7].Type)
	assert.Equal(t, int64(1234567890), allNewTransactions[7].Uid)
	assert.Equal(t, int64(1), allNewTransactions[7].Amount)
	assert.Equal(t, "Test Account", allNewTransactions[7].OriginalSourceAccountName)
	assert.Equal(t, "Test Account3", allNewTransactions[7].OriginalDestinationAccountName)
	assert.Equal(t, "transfer", allNewTransactions[7].Comment)

	assert.Equal(t, models.TRANSACTION_DB_TYPE_TRANSFER_OUT, allNewTransactions[8].Type)
	assert.Equal(t, int64(1234567890), allNewTransactions[8].Uid)
	assert.Equal(t, int64(1), allNewTransactions[8].Amount)
	assert.Equal(t, "Test Account", allNewTransactions[8].OriginalSourceAccountName)
	assert.Equal(t, "Test Account4", allNewTransactions[8].OriginalDestinationAccountName)
	assert.Equal(t, "repayment", allNewTransactions[8].Comment)

	assert.Equal(t, int64(1234567890), allNewAccounts[0].Uid)
	assert.Equal(t, "Test Account", allNewAccounts[0].Name)
	assert.Equal(t, "CNY", allNewAccounts[0].Currency)

	assert.Equal(t, int64(1234567890), allNewAccounts[1].Uid)
	assert.Equal(t, "Test Account2", allNewAccounts[1].Name)
	assert.Equal(t, "CNY", allNewAccounts[1].Currency)

	assert.Equal(t, int64(1234567890), allNewAccounts[2].Uid)
	assert.Equal(t, "", allNewAccounts[2].Name)
	assert.Equal(t, "CNY", allNewAccounts[2].Currency)

	assert.Equal(t, int64(1234567890), allNewAccounts[3].Uid)
	assert.Equal(t, "Alipay", allNewAccounts[3].Name)
	assert.Equal(t, "CNY", allNewAccounts[3].Currency)

	assert.Equal(t, int64(1234567890), allNewAccounts[4].Uid)
	assert.Equal(t, "Test Account3", allNewAccounts[4].Name)
	assert.Equal(t, "CNY", allNewAccounts[4].Currency)

	assert.Equal(t, int64(1234567890), allNewAccounts[5].Uid)
	assert.Equal(t, "Test Account4", allNewAccounts[5].Name)
	assert.Equal(t, "CNY", allNewAccounts[5].Currency)
}

func TestAlipayCsvFileImporterParseImportedData_ParseDescription(t *testing.T) {
	importer := AlipayWebTransactionDataCsvFileImporter
	context := core.NewNullContext()

	user := &models.User{
		Uid:             1234567890,
		DefaultCurrency: "CNY",
	}

	data1, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,商品名称                ,金额（元）,收/支     ,交易状态    ,备注                  ,\n" +
		"2024-09-01 12:34:56 ,test                ,0.12   ,收入      ,交易成功    ,test2               ,\n" +
		"------------------------------------------------------------------------------------\n")
	assert.Nil(t, err)

	allNewTransactions, _, _, _, _, _, err := importer.ParseImportedData(context, user, []byte(data1), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.Nil(t, err)

	assert.Equal(t, 1, len(allNewTransactions))
	assert.Equal(t, "test2", allNewTransactions[0].Comment)

	data2, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,商品名称                ,金额（元）,收/支     ,交易状态    ,备注                  ,\n" +
		"2024-09-01 12:34:56 ,test                ,0.12   ,收入      ,交易成功    ,                    ,\n" +
		"------------------------------------------------------------------------------------\n")
	assert.Nil(t, err)

	allNewTransactions, _, _, _, _, _, err = importer.ParseImportedData(context, user, []byte(data2), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.Nil(t, err)

	assert.Equal(t, 1, len(allNewTransactions))
	assert.Equal(t, "test", allNewTransactions[0].Comment)
}

func TestAlipayCsvFileImporterParseImportedData_AuctionDepositHold(t *testing.T) {
	const header = "------------------------------------------------------------------------------------\n" +
		"------------------------支付宝（中国）网络技术有限公司  电子客户回单------------------------\n" +
		"交易时间,金额,交易对方,商品说明,收/支,收/付款方式,交易状态\n"
	const hold = "淘宝商品拍卖-冻结-模拟拍品保证金"
	const release = "淘宝商品拍卖-解冻-模拟拍品保证金"
	const itemRelease = "淘宝商品拍卖-解冻-模拟 机箱释放"
	const deduction = "淘宝商品拍卖-保证金扣款"
	const prefix = "2000-01-01 00:00:00,8.02,模拟平台,"
	user := &models.User{Uid: 1, DefaultCurrency: "CNY"}
	parse := func(t *testing.T, rows string) (models.ImportedTransactionSlice, error) {
		t.Helper()
		data, err := simplifiedchinese.GB18030.NewEncoder().String(header + rows)
		require.NoError(t, err)
		transactions, _, _, _, _, _, err := AlipayAppTransactionDataCsvFileImporter.ParseImportedData(core.NewNullContext(), user, []byte(data), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
		return transactions, err
	}

	t.Run("skip holds and releases while keeping actual expenses", func(t *testing.T) {
		rows := prefix + hold + ",不计收支,余额,冻结成功\n" +
			prefix + release + ",不计收支,余额,解冻成功\n" +
			"2000-01-01 00:00:30,8.02,," + itemRelease + ",不计收支,,解冻成功\n" +
			"2000-01-01 00:01:00,13.71,模拟商户,模拟消费,支出,余额,交易成功\n" +
			"2000-01-01 00:02:00,8.02,模拟平台," + deduction + ",支出,余额,支付成功\n" +
			"2000-01-01 00:03:00,8.02,模拟平台," + itemRelease + ",收入,余额,退款成功\n"
		transactions, err := parse(t, rows)
		require.NoError(t, err)
		require.Len(t, transactions, 3)
		for _, transaction := range transactions {
			assert.Equal(t, models.TRANSACTION_DB_TYPE_EXPENSE, transaction.Type)
		}
		assert.Equal(t, "模拟消费", transactions[0].Comment)
		assert.Equal(t, int64(1371), transactions[0].Amount)
		assert.Equal(t, deduction, transactions[1].Comment)
		assert.Equal(t, int64(802), transactions[1].Amount)
		assert.Equal(t, itemRelease, transactions[2].Comment)
		assert.Equal(t, int64(-802), transactions[2].Amount)
	})

	for _, invalid := range []string{
		"无关业务冻结,不计收支,余额,冻结成功",
		hold + ",支出,余额,冻结成功",
		release + ",收入,余额,解冻成功",
		hold + ",不计收支,余额,解冻成功",
		release + ",不计收支,余额,冻结成功",
		itemRelease + ",不计收支,,冻结成功",
		itemRelease + ",收入,,解冻成功",
		"其他业务-解冻-模拟商品释放,不计收支,,解冻成功",
		"淘宝商品拍卖-解冻-模拟商品释放中,不计收支,,解冻成功",
		"淘宝商品拍卖-解冻-释放,不计收支,,解冻成功",
		"淘宝商品拍卖-解冻-　释放,不计收支,,解冻成功",
	} {
		t.Run(invalid, func(t *testing.T) {
			_, err := parse(t, prefix+invalid+"\n")
			require.EqualError(t, err, errs.ErrTransactionTypeInvalid.Message)
		})
	}
}

func TestAlipayCsvFileImporterParseImportedData_SkipClosedIncomeOrTransferTransaction(t *testing.T) {
	importer := AlipayWebTransactionDataCsvFileImporter
	context := core.NewNullContext()

	user := &models.User{
		Uid:             1234567890,
		DefaultCurrency: "CNY",
	}

	data, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,商品名称                ,金额（元）,收/支     ,交易状态    ,\n" +
		"2024-09-01 01:23:45 ,xxxx            ,0.12   ,收入      ,交易关闭    ,\n" +
		"2024-09-01 23:59:59 ,充值-普通充值             ,0.05   ,不计收支    ,交易关闭    ,\n" +
		"------------------------------------------------------------------------------------\n")
	assert.Nil(t, err)
	_, _, _, _, _, _, err = importer.ParseImportedData(context, user, []byte(data), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.EqualError(t, err, errs.ErrNotFoundTransactionDataInFile.Message)
}

func TestAlipayCsvFileImporterParseImportedData_SkipUnknownProductTransferTransaction(t *testing.T) {
	importer := AlipayWebTransactionDataCsvFileImporter
	context := core.NewNullContext()

	user := &models.User{
		Uid:             1234567890,
		DefaultCurrency: "CNY",
	}

	data, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,商品名称                ,金额（元）,收/支     ,交易状态    ,\n" +
		"2024-09-01 23:59:59 ,xxxx                ,0.05   ,不计收支    ,交易成功    ,\n" +
		"------------------------------------------------------------------------------------\n")
	assert.Nil(t, err)
	_, _, _, _, _, _, err = importer.ParseImportedData(context, user, []byte(data), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.EqualError(t, err, errs.ErrNotFoundTransactionDataInFile.Message)
}

func TestAlipayCsvFileImporterParseImportedData_UnknownStatusTransaction(t *testing.T) {
	importer := AlipayWebTransactionDataCsvFileImporter
	context := core.NewNullContext()

	user := &models.User{
		Uid:             1234567890,
		DefaultCurrency: "CNY",
	}

	data, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,商品名称                ,金额（元）,收/支     ,交易状态    ,\n" +
		"2024-09-01 01:23:45 ,xxxx            ,0.12   ,收入      ,xxxx    ,\n" +
		"------------------------------------------------------------------------------------\n")
	assert.Nil(t, err)
	_, _, _, _, _, _, err = importer.ParseImportedData(context, user, []byte(data), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.EqualError(t, err, errs.ErrTransactionTypeInvalid.Message)
}

func TestAlipayCsvFileImporterParseImportedData_SkipClosedTransaction(t *testing.T) {
	importer := AlipayWebTransactionDataCsvFileImporter
	context := core.NewNullContext()

	user := &models.User{
		Uid:             1234567890,
		DefaultCurrency: "CNY",
	}

	data, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,商品名称                ,金额（元）,收/支     ,交易状态    ,\n" +
		"2024-09-01 01:23:45 ,xxxx            ,0.12   ,收入      ,交易关闭    ,\n" +
		"------------------------------------------------------------------------------------\n")
	assert.Nil(t, err)
	_, _, _, _, _, _, err = importer.ParseImportedData(context, user, []byte(data), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.EqualError(t, err, errs.ErrNotFoundTransactionDataInFile.Message)

	data, err = simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,商品名称                ,金额（元）,收/支     ,交易状态    ,\n" +
		"2024-09-01 01:23:45 ,xxxx            ,0.12   ,收入      ,已关闭    ,\n" +
		"------------------------------------------------------------------------------------\n")
	assert.Nil(t, err)
	_, _, _, _, _, _, err = importer.ParseImportedData(context, user, []byte(data), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.EqualError(t, err, errs.ErrNotFoundTransactionDataInFile.Message)
}

func TestAlipayCsvFileImporterParseImportedData_MissingFileHeader(t *testing.T) {
	importer := AlipayWebTransactionDataCsvFileImporter
	context := core.NewNullContext()

	user := &models.User{
		Uid:             1,
		DefaultCurrency: "CNY",
	}

	data, err := simplifiedchinese.GB18030.NewEncoder().String(
		"交易创建时间              ,金额（元）,收/支     ,交易状态    ,\n" +
			"2024-09-01 12:34:56 ,0.12   ,收入      ,交易成功    ,\n" +
			"------------------------------------------------------------------------------------\n")
	assert.Nil(t, err)

	_, _, _, _, _, _, err = importer.ParseImportedData(context, user, []byte(data), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.EqualError(t, err, errs.ErrInvalidFileHeader.Message)

	_, _, _, _, _, _, err = importer.ParseImportedData(context, user, []byte(""), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.EqualError(t, err, errs.ErrInvalidFileHeader.Message)
}

func TestAlipayCsvFileImporterParseImportedData_MissingRequiredColumn(t *testing.T) {
	importer := AlipayWebTransactionDataCsvFileImporter
	context := core.NewNullContext()

	user := &models.User{
		Uid:             1,
		DefaultCurrency: "CNY",
	}

	// Missing Time Column
	data1, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"金额（元）,收/支     ,交易状态    ,\n" +
		"0.12   ,收入      ,交易成功    ,\n" +
		"------------------------------------------------------------------------------------\n")
	_, _, _, _, _, _, err = importer.ParseImportedData(context, user, []byte(data1), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.EqualError(t, err, errs.ErrMissingRequiredFieldInHeaderRow.Message)

	// Missing Amount Column
	data2, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,收/支     ,交易状态    ,\n" +
		"2024-09-01 12:34:56 ,收入      ,交易成功    ,\n" +
		"------------------------------------------------------------------------------------\n")
	_, _, _, _, _, _, err = importer.ParseImportedData(context, user, []byte(data2), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.EqualError(t, err, errs.ErrMissingRequiredFieldInHeaderRow.Message)

	// Missing Status Column
	data3, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,金额（元）,收/支     ,\n" +
		"2024-09-01 12:34:56 ,0.12   ,收入      ,\n" +
		"------------------------------------------------------------------------------------\n")
	_, _, _, _, _, _, err = importer.ParseImportedData(context, user, []byte(data3), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.EqualError(t, err, errs.ErrMissingRequiredFieldInHeaderRow.Message)

	// Missing Type Column
	data4, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,金额（元）,交易状态    ,\n" +
		"2024-09-01 12:34:56 ,0.12   ,交易成功    ,\n" +
		"------------------------------------------------------------------------------------\n")
	_, _, _, _, _, _, err = importer.ParseImportedData(context, user, []byte(data4), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.EqualError(t, err, errs.ErrMissingRequiredFieldInHeaderRow.Message)
}

func TestAlipayCsvFileImporterParseImportedData_NoTransactionData(t *testing.T) {
	importer := AlipayWebTransactionDataCsvFileImporter
	context := core.NewNullContext()

	user := &models.User{
		Uid:             1,
		DefaultCurrency: "CNY",
	}

	data1, err := simplifiedchinese.GB18030.NewEncoder().String("支付宝交易记录明细查询\n" +
		"账号:[xxx@xxx.xxx]\n" +
		"起始日期:[2024-01-01 00:00:00]    终止日期:[2024-09-01 23:59:59]\n" +
		"---------------------------------交易记录明细列表------------------------------------\n" +
		"交易创建时间              ,金额（元）,收/支     ,交易状态    ,\n" +
		"------------------------------------------------------------------------------------\n")
	_, _, _, _, _, _, err = importer.ParseImportedData(context, user, []byte(data1), time.UTC, converter.DefaultImporterOptions, nil, nil, nil, nil, nil)
	assert.EqualError(t, err, errs.ErrNotFoundTransactionDataInFile.Message)
}

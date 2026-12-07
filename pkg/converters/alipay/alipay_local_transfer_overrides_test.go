package alipay

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/text/encoding/simplifiedchinese"

	"github.com/mayswind/ezbookkeeping/pkg/converters/converter"
	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/settings"
)

func TestLocalTransferOverrideImport(t *testing.T) {
	root := t.TempDir()
	previous := settings.Container.GetCurrentConfig()
	settings.SetCurrentConfig(&settings.Config{WorkingPath: root})
	t.Cleanup(func() { settings.SetCurrentConfig(previous) })
	dir := filepath.Join(root, "conf", "alipay-import-overrides")
	require.NoError(t, os.MkdirAll(dir, 0700))
	const stamp = "2024-03-05 09:12:30"
	const wallet = "支付宝余额"
	const bank = "示例银行"
	const card = bank + "储蓄卡(1234)"
	const fund = "示例黄金基金"
	rules := []localTransferOverride{
		{Time: stamp, Amount: "10.00", Product: "余额宝-单次转入", Status: "success", Mode: "fillSource", Source: card, Destination: "余额宝"},
		{Time: stamp, Amount: "10", Product: "提现-测试", Status: "success", Mode: "fillDestination", Counterparty: new(string), Source: wallet, Destination: card},
		{Time: stamp, Amount: "10", Product: "示例基金-买入", Status: "success", Mode: "expenseToTransfer", Source: wallet, Destination: fund},
	}
	*rules[1].Counterparty = bank
	path := filepath.Join(dir, "7.json")
	output, err := json.Marshal(rules)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, output, 0600))

	tests := []struct {
		name, product, kind, method, party, status, amount string
		user                                               int64
		targetCurrency                                     string
		typ                                                models.TransactionDbType
		sourceID, destID                                   int64
	}{
		{"missing source", rules[0].Product, "支出", "", "商户", "交易成功", "10", 7, "CNY", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 3, 2},
		{"existing source wins", rules[0].Product, "支出", "余额", "商户", "交易成功", "10", 7, "CNY", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 1, 2},
		{"different amount", rules[0].Product, "支出", "", "商户", "交易成功", "11", 7, "CNY", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 0, 2},
		{"other ledger", rules[0].Product, "支出", "", "商户", "交易成功", "10", 8, "CNY", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 0, 2},
		{"currency mismatch", rules[0].Product, "支出", "", "商户", "交易成功", "10", 7, "USD", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 0, 2},
		{"missing destination", rules[1].Product, "不计收支", "", bank, "支付成功", "10", 7, "CNY", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 1, 3},
		{"confirmed issuer", rules[1].Product, "不计收支", bank, bank, "交易成功", "10.0", 7, "CNY", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 1, 3},
		{"different counterparty", rules[1].Product, "不计收支", "", "其他银行", "交易成功", "10", 7, "CNY", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 1, 0},
		{"other explicit channel", rules[1].Product, "不计收支", "示例银行储蓄卡(9999)", bank, "交易成功", "10", 7, "CNY", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 1, 0},
		{"unknown channel", rules[1].Product, "不计收支", "?", bank, "交易成功", "10", 7, "CNY", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 1, 0},
		{"investment purchase", rules[2].Product, "支出", "", "商户", "交易成功", "10", 7, "CNY", models.TRANSACTION_DB_TYPE_TRANSFER_OUT, 1, 4},
		{"funding conflict", rules[2].Product, "支出", card, "商户", "交易成功", "10", 7, "CNY", models.TRANSACTION_DB_TYPE_EXPENSE, 3, 0},
	}
	const header = "------------------------------------------------------------------------------------\n" +
		"------------------------支付宝（中国）网络技术有限公司  电子客户回单------------------------\n" +
		"交易时间,金额,交易对方,商品说明,收/支,收/付款方式,交易状态\n"
	parse := func(uid int64, currency, rows string) (models.ImportedTransactionSlice, error) {
		ledger := map[string]*models.Account{
			wallet: {AccountId: 1, Name: wallet, Currency: "CNY"}, "余额宝": {AccountId: 2, Name: "余额宝", Currency: "CNY"},
			card: {AccountId: 3, Name: card, Currency: currency, Category: models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT}, fund: {AccountId: 4, Name: fund, Currency: "CNY"},
		}
		user := &models.User{Uid: uid, DefaultCurrency: "CNY", Language: "zh-Hans"}
		csv, err := simplifiedchinese.GB18030.NewEncoder().String(header + rows)
		require.NoError(t, err)
		result, _, _, _, _, _, err := AlipayAppTransactionDataCsvFileImporter.ParseImportedData(core.NewNullContext(), user, []byte(csv), time.UTC, converter.DefaultImporterOptions, ledger, nil, nil, nil, nil)
		return result, err
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fields := []string{stamp, tc.amount, tc.party, tc.product, tc.kind, tc.method, tc.status}
			rows, err := parse(tc.user, tc.targetCurrency, strings.Join(fields, ",")+"\n")
			require.NoError(t, err)
			require.Len(t, rows, 1)
			require.Equal(t, tc.typ, rows[0].Type)
			require.Equal(t, tc.sourceID, rows[0].AccountId)
			require.Equal(t, tc.destID, rows[0].RelatedAccountId)
		})
	}
	matching := stamp + ",10,商户,余额宝-单次转入,支出,,交易成功\n"
	_, err = parse(7, "CNY", matching+matching)
	require.Error(t, err)
	rules = append(rules, rules[0])
	output, err = json.Marshal(rules)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, output, 0600))
	_, err = parse(7, "CNY", matching)
	require.Error(t, err)
	require.NoError(t, os.WriteFile(path, []byte(`[{"mode":"unknown"}]`), 0600))
	_, err = parse(7, "CNY", matching)
	require.Error(t, err)
}

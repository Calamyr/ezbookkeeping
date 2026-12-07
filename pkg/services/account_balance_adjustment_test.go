//go:build cgo

package services

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/settings"
	"github.com/mayswind/ezbookkeeping/pkg/utils"
	"github.com/mayswind/ezbookkeeping/pkg/uuid"
)

func TestAccountBalanceAdjustment(t *testing.T) {
	originalDB, originalUUID := *datastore.Container, *uuid.Container
	t.Cleanup(func() { *datastore.Container, *uuid.Container = originalDB, originalUUID })
	config := &settings.Config{
		DatabaseConfig: &settings.DatabaseConfig{
			DatabaseType: settings.Sqlite3DbType, DatabasePath: filepath.Join(t.TempDir(), "test.db"), MaxOpenConnection: 1,
		},
		UuidGeneratorType: settings.InternalUuidGeneratorType,
	}
	require.NoError(t, datastore.InitializeDataStore(config))
	require.NoError(t, uuid.InitializeUuidGenerator(config))
	ctx := core.NewNullContext()
	db := Transactions.UserDataDB(1)
	require.NoError(t, db.SyncStructs(&models.Account{}, &models.Transaction{}, &models.TransactionCategory{},
		&models.TransactionTagIndex{}, &models.TransactionPictureInfo{}))
	user := &models.User{Uid: 1, TransactionEditScope: models.TRANSACTION_EDIT_SCOPE_ALL}
	insert := func(model any) {
		t.Helper()
		_, err := db.NewSession(ctx).Insert(model)
		require.NoError(t, err)
	}
	for _, id := range []int64{101, 102} {
		insert(&models.Account{Uid: user.Uid, AccountId: id, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, Currency: "CNY"})
	}
	insert(&models.TransactionCategory{Uid: user.Uid, CategoryId: 201, Type: models.CATEGORY_TYPE_INCOME})
	insert(&models.TransactionCategory{Uid: user.Uid, CategoryId: 202, ParentCategoryId: 201, Type: models.CATEGORY_TYPE_INCOME})
	now := time.Now().Unix()
	opening := &models.Transaction{Uid: 1, Type: models.TRANSACTION_DB_TYPE_MODIFY_BALANCE, AccountId: 101,
		Amount: 10000, TransactionTime: utils.GetMinTransactionTimeFromUnixTime(now - 3600)}
	require.NoError(t, Transactions.CreateTransaction(ctx, opening, nil, nil))
	income := &models.Transaction{Uid: 1, Type: models.TRANSACTION_DB_TYPE_INCOME, AccountId: 101, CategoryId: 202,
		Amount: 2500, TransactionTime: utils.GetMinTransactionTimeFromUnixTime(now - 600)}
	require.NoError(t, Transactions.CreateTransaction(ctx, income, nil, nil))

	adjust := func(accountId, expected, actual int64, confirmation string) (*models.AccountAdjustBalanceResponse, error) {
		return Transactions.AdjustAccountBalance(ctx, user,
			&models.AccountAdjustBalanceRequest{Id: accountId, ExpectedBalance: &expected, ActualBalance: &actual, ClientSessionId: confirmation},
			time.UTC)
	}
	currentBalance := func(accountId int64) int64 {
		t.Helper()
		var a models.Account
		found, err := db.NewSession(ctx).ID(accountId).Get(&a)
		require.NoError(t, err)
		require.True(t, found)
		return a.Balance
	}
	result, err := adjust(101, 12500, 9450, "first")
	require.NoError(t, err)
	require.Equal(t, int64(9450), result.Balance)
	require.Equal(t, result.Balance, currentBalance(101))
	require.NotZero(t, result.TransactionId)
	first, err := Transactions.GetTransactionByTransactionId(ctx, 1, result.TransactionId)
	require.NoError(t, err)
	require.Equal(t, models.TRANSACTION_DB_TYPE_BALANCE_ADJUSTMENT, first.Type)
	require.Equal(t, int64(-3050), first.Amount)
	require.Equal(t, first.Amount, first.RelatedAccountAmount)
	require.True(t, first.ToTransactionInfoResponse(nil, true).BalanceAdjustment)

	replayed, err := adjust(101, 12500, 9450, "first")
	require.NoError(t, err)
	require.Equal(t, result, replayed)
	_, err = adjust(101, 12500, 12000, "stale")
	require.ErrorIs(t, err, errs.ErrAccountBalanceChanged)
	none, err := adjust(101, 9450, 9450, "unchanged")
	require.NoError(t, err)
	require.Zero(t, none.TransactionId)
	income.TransactionId = 0
	income.Amount = 3050
	income.TransactionTime = utils.GetMinTransactionTimeFromUnixTime(now - 1800)
	require.NoError(t, Transactions.CreateTransaction(ctx, income, nil, nil))
	require.Equal(t, int64(12500), currentBalance(101))
	// Even after an unrelated posting restores the originally observed balance,
	// retrying a lost response must not insert the same correction again.
	replayed, err = adjust(101, 12500, 9450, "first")
	require.NoError(t, err)
	require.Equal(t, result.TransactionId, replayed.TransactionId)
	require.Equal(t, int64(12500), replayed.Balance)
	income.TransactionTime = utils.GetMinTransactionTimeFromUnixTime(now - 7200)
	require.ErrorIs(t, Transactions.CreateTransaction(ctx, income, nil, nil), errs.ErrCannotAddTransactionBeforeBalanceModificationTransaction)
	secondOpening := *opening
	require.ErrorIs(t, Transactions.CreateTransaction(ctx, &secondOpening, nil, nil), errs.ErrBalanceModificationTransactionCannotAddWhenNotEmpty)

	balanceRows, err := Transactions.GetTransactionCount(ctx, 1, 0, 0, models.TRANSACTION_TYPE_MODIFY_BALANCE,
		nil, nil, nil, false, "", "", core.MATCH_MODE_DEFAULT, false)
	require.NoError(t, err)
	require.Equal(t, int64(2), balanceRows)
	allRows, err := Transactions.GetAllTransactions(ctx, 1, 100, true)
	require.NoError(t, err)
	require.Len(t, allRows, 4)
	amounts, err := Transactions.GetAccountsAndCategoriesTotalInflowAndOutflow(ctx, 1, 0, 0, nil, false, "", core.MATCH_MODE_DEFAULT, time.UTC, false)
	require.NoError(t, err)
	require.Len(t, amounts, 1)
	require.Equal(t, int64(5550), amounts[0].Amount.Int64())
	_, _, _, _, closing, err := Transactions.GetAllTransactionsInOneAccountWithAccountBalanceByMaxTime(ctx, 1, 100, 0, 0, 101, models.ACCOUNT_CATEGORY_CASH)
	require.NoError(t, err)
	require.Equal(t, currentBalance(101), closing.Int64())

	first.Amount = -3000
	require.NoError(t, Transactions.ModifyTransaction(ctx, first, false, 0, nil, nil, nil, nil))
	require.Equal(t, int64(12550), currentBalance(101))
	require.NoError(t, Transactions.MoveAllTransactionsBetweenAccounts(ctx, 1, 101, 102))
	require.Equal(t, int64(12550), currentBalance(102))
	require.NoError(t, Transactions.DeleteTransaction(ctx, 1, first.TransactionId))
	require.Equal(t, int64(15550), currentBalance(102))
	require.Zero(t, currentBalance(101))

	user.Uid = 2
	_, err = adjust(102, 15550, 0, "other-user")
	require.ErrorIs(t, err, errs.ErrSourceAccountNotFound)
	user.Uid = 1
	user.TransactionEditScope = models.TRANSACTION_EDIT_SCOPE_NONE
	_, err = adjust(102, 15550, 0, "locked")
	require.ErrorIs(t, err, errs.ErrCannotCreateTransactionWithThisTransactionTime)
	user.TransactionEditScope = models.TRANSACTION_EDIT_SCOPE_ALL
	insert(&models.Account{Uid: 1, AccountId: 103, Type: models.ACCOUNT_TYPE_MULTI_SUB_ACCOUNTS})
	_, err = adjust(103, 0, 1, "parent")
	require.ErrorIs(t, err, errs.ErrCannotAddTransactionToParentAccount)
	positive, err := adjust(101, 0, 120, "positive")
	require.NoError(t, err)
	require.Equal(t, int64(120), positive.Balance)
	require.Equal(t, positive.Balance, currentBalance(101))

	// Both requests were made from the same displayed balance.
	outcomes := make(chan error, 2)
	for _, key := range []string{"concurrent-a", "concurrent-b"} {
		go func(key string) {
			_, err := adjust(101, 120, -75, key)
			outcomes <- err
		}(key)
	}
	firstErr, secondErr := <-outcomes, <-outcomes
	if firstErr != nil {
		firstErr, secondErr = secondErr, firstErr
	}
	require.NoError(t, firstErr)
	require.ErrorIs(t, secondErr, errs.ErrAccountBalanceChanged)
	require.Equal(t, int64(-75), currentBalance(101))

	// Native exports have only second precision and can restore an opening and a
	// later correction in that same second. Editing it must keep the original time.
	insert(&models.Account{Uid: 1, AccountId: 104, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT})
	start := &models.Transaction{Uid: 1, AccountId: 104, Type: models.TRANSACTION_DB_TYPE_MODIFY_BALANCE,
		Amount: 80, TransactionTime: utils.GetMinTransactionTimeFromUnixTime(now - 120)}
	change := &models.Transaction{Uid: 1, AccountId: 104, Type: models.TRANSACTION_DB_TYPE_BALANCE_ADJUSTMENT,
		Amount: -25, TransactionTime: start.TransactionTime}
	require.NoError(t, Transactions.BatchCreateTransactions(ctx, 1, []*models.Transaction{start, change}, nil, nil))
	require.Greater(t, change.TransactionTime, start.TransactionTime)
	require.Equal(t, int64(55), currentBalance(104))
	change.Amount = -20
	require.NoError(t, Transactions.ModifyTransaction(ctx, change, false, 0, nil, nil, nil, nil))
	require.Equal(t, int64(60), currentBalance(104))
}

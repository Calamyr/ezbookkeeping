package services

import (
	"crypto/sha256"
	"encoding/binary"
	"math"
	"time"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/datastore"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/utils"
	"github.com/mayswind/ezbookkeeping/pkg/uuid"
)

// AdjustAccountBalance posts a signed difference using the account balance the user saw.
func (s *TransactionService) AdjustAccountBalance(c core.Context, user *models.User, req *models.AccountAdjustBalanceRequest, timezone *time.Location) (*models.AccountAdjustBalanceResponse, error) {
	if user == nil || user.Uid <= 0 {
		return nil, errs.ErrUserIdInvalid
	}
	if req == nil || req.Id <= 0 || req.ExpectedBalance == nil || req.ActualBalance == nil || req.ClientSessionId == "" || timezone == nil {
		return nil, errs.ErrIncompleteOrIncorrectSubmission
	}
	// A correction has no transfer counterpart. Its related_id stores a fingerprint
	// of the confirmation, so a retry is identifiable even after a server restart.
	fingerprint := sha256.Sum256([]byte(utils.Int64ToString(req.Id) + "/" + req.ClientSessionId))
	requestId := int64(binary.BigEndian.Uint64(fingerprint[:8]) & math.MaxInt64)
	if requestId == 0 {
		requestId = 1 // zero is reserved for corrections restored from a statement
	}
	database := s.UserDataDB(user.Uid)
	result := &models.AccountAdjustBalanceResponse{}
	err := database.DoTransaction(c, func(sess datastore.DatabaseSession) error {
		// This portable no-op UPDATE takes the account's write lock before the first
		// read (also on SQLite). A concurrent posting or retried confirmation is
		// serialized with the balance comparison, its ledger entry and its delta.
		_, err := sess.ID(req.Id).Where("uid=? AND deleted=?", user.Uid, false).
			SetExpr("balance", "balance").Update(&models.Account{})
		if err != nil {
			return err
		}

		now := time.Now().Unix()
		entry := &models.Transaction{
			Uid:               user.Uid,
			AccountId:         req.Id,
			Type:              models.TRANSACTION_DB_TYPE_BALANCE_ADJUSTMENT,
			TransactionTime:   utils.GetMinTransactionTimeFromUnixTime(now),
			TimezoneUtcOffset: utils.GetTimezoneOffsetMinutes(now, timezone),
			RelatedId:         requestId,
			Comment:           req.Comment,
			CreatedIp:         c.ClientIP(),
			CreatedUnixTime:   now,
			UpdatedUnixTime:   now,
		}
		account, _, err := s.getAccountModels(sess, entry)
		if err != nil {
			return err
		}
		if account.Hidden {
			return errs.ErrCannotAddTransactionToHiddenAccount
		}
		if account.Type == models.ACCOUNT_TYPE_MULTI_SUB_ACCOUNTS {
			return errs.ErrCannotAddTransactionToParentAccount
		}
		result.Balance = account.Balance
		var previous models.Transaction
		found, err := sess.Cols("transaction_id").Where("uid=? AND type=? AND related_id=?", user.Uid, entry.Type, requestId).Get(&previous)
		if err != nil {
			return err
		}
		if found {
			result.TransactionId = previous.TransactionId
			return nil
		}
		if account.Balance != *req.ExpectedBalance {
			return errs.ErrAccountBalanceChanged
		}
		if *req.ActualBalance == account.Balance {
			return nil
		}
		if !user.CanEditTransactionByTransactionTime(entry.TransactionTime, timezone, account, nil) {
			return errs.ErrCannotCreateTransactionWithThisTransactionTime
		}
		delta, ok := utils.SubtractInt64(*req.ActualBalance, account.Balance)
		if !ok || delta < models.MinimumTransactionAmount || delta > models.MaximumTransactionAmount {
			return errs.ErrAmountInvalid
		}
		entry.Amount = delta
		entry.TransactionId = s.GenerateUuid(uuid.UUID_TYPE_TRANSACTION)
		if entry.TransactionId < 1 {
			return errs.ErrSystemIsBusy
		}
		if err := s.doCreateTransaction(c, database, sess, entry, nil, nil, nil, nil); err != nil {
			return err
		}
		result.Balance = *req.ActualBalance
		result.TransactionId = entry.TransactionId
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

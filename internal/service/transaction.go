package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nefelibatapjb/bookkeeping-backend/internal/db"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/pkg/cache"
)

type TransactionService struct {
	pool    *pgxpool.Pool
	queries *db.Queries
}

func NewTransactionService(pool *pgxpool.Pool, queries *db.Queries) *TransactionService {
	return &TransactionService{pool: pool, queries: queries}
}

type CreateTransactionReq struct {
	Type          string    `json:"type"`
	AccountID     *int64    `json:"account_id"`
	FromAccountID *int64    `json:"from_account_id"`
	ToAccountID   *int64    `json:"to_account_id"`
	CategoryID    *int64    `json:"category_id"`
	Amount        int64     `json:"amount"`
	FeeAmount     int64     `json:"fee_amount"`
	Note          string    `json:"note"`
	TransactedAt  time.Time `json:"transacted_at"`
	TagIDs        []int64   `json:"tag_ids"`
}

// Create 需要传入 ledgerID
func (s *TransactionService) Create(ctx context.Context, userID, ledgerID int64, req CreateTransactionReq) (*db.Transaction, error) {
	if req.Amount <= 0 {
		return nil, errors.New("amount must be positive")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	qtx := s.queries.WithTx(tx)

	params := db.CreateTransactionParams{
		UserID:       userID,
		LedgerID:     ledgerID,
		Type:         req.Type,
		Amount:       req.Amount,
		FeeAmount:    req.FeeAmount,
		Note:         pgtype.Text{String: req.Note, Valid: req.Note != ""},
		TransactedAt: pgtype.Date{Time: req.TransactedAt, Valid: true},
	}

	if req.AccountID != nil {
		params.AccountID = pgtype.Int8{Int64: *req.AccountID, Valid: true}
	}
	if req.FromAccountID != nil {
		params.FromAccountID = pgtype.Int8{Int64: *req.FromAccountID, Valid: true}
	}
	if req.ToAccountID != nil {
		params.ToAccountID = pgtype.Int8{Int64: *req.ToAccountID, Valid: true}
	}
	if req.CategoryID != nil {
		params.CategoryID = pgtype.Int8{Int64: *req.CategoryID, Valid: true}
	}

	t, err := qtx.CreateTransaction(ctx, params)
	if err != nil {
		return nil, err
	}

	// 处理标签（注意：标签也需要检查是否在同一个账本下，这里假设前端传的已经是本账本的 tag_ids）
	for _, tagID := range req.TagIDs {
		_ = qtx.AddTransactionTag(ctx, db.AddTransactionTagParams{
			TransactionID: t.ID,
			TagID:         tagID,
		})
	}

	// 更新余额逻辑：把 GetAccount/UpdateAccountBalance 里的第二参数改成 ledgerID
	if req.Type == "income" && req.AccountID != nil {
		err = qtx.UpdateAccountBalance(ctx, db.UpdateAccountBalanceParams{
			ID: *req.AccountID, LedgerID: ledgerID, Balance: req.Amount,
		})
		if err != nil {
			return nil, err
		}
	} else if req.Type == "expense" && req.AccountID != nil {
		acc, err := qtx.GetAccount(ctx, db.GetAccountParams{ID: *req.AccountID, LedgerID: ledgerID})
		if err != nil {
			return nil, errors.New("account not found")
		}
		if acc.Balance < (req.Amount + req.FeeAmount) {
			slog.ErrorContext(ctx, "insufficient balance", "user_id", userID, "account_id", *req.AccountID, "ledger_id", ledgerID)
			return nil, fmt.Errorf("insufficient balance: current %d, required %d", acc.Balance, req.Amount+req.FeeAmount)
		}
		err = qtx.UpdateAccountBalance(ctx, db.UpdateAccountBalanceParams{
			ID: *req.AccountID, LedgerID: ledgerID, Balance: -(req.Amount + req.FeeAmount),
		})
		if err != nil {
			return nil, err
		}
	} else if req.Type == "transfer" && req.FromAccountID != nil && req.ToAccountID != nil {
		fromAcc, err := qtx.GetAccount(ctx, db.GetAccountParams{ID: *req.FromAccountID, LedgerID: ledgerID})
		if err != nil {
			return nil, errors.New("source account not found")
		}
		if fromAcc.Balance < (req.Amount + req.FeeAmount) {
			return nil, fmt.Errorf("insufficient balance in source account: current %d, required %d", fromAcc.Balance, req.Amount+req.FeeAmount)
		}
		err = qtx.UpdateAccountBalance(ctx, db.UpdateAccountBalanceParams{ID: *req.FromAccountID, LedgerID: ledgerID, Balance: -(req.Amount + req.FeeAmount)})
		if err != nil {
			return nil, err
		}
		err = qtx.UpdateAccountBalance(ctx, db.UpdateAccountBalanceParams{ID: *req.ToAccountID, LedgerID: ledgerID, Balance: req.Amount})
		if err != nil {
			return nil, err
		}
	} else {
		return nil, errors.New("invalid transaction type or missing account references")
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	// 写操作后失效缓存
	cache.InvalidateLedger(ctx, ledgerID)
	return &t, nil
}

// Update 需要传入 ledgerID
func (s *TransactionService) Update(ctx context.Context, userID, ledgerID int64, transactionID int64, req CreateTransactionReq) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	qtx := s.queries.WithTx(tx)

	old, err := qtx.GetTransaction(ctx, db.GetTransactionParams{ID: transactionID, LedgerID: ledgerID})
	if err != nil {
		return errors.New("流水不存在或已删除")
	}

	// 1. 退还旧余额
	if old.Type == "expense" && old.AccountID.Valid {
		_ = qtx.UpdateAccountBalance(ctx, db.UpdateAccountBalanceParams{ID: old.AccountID.Int64, LedgerID: ledgerID, Balance: old.Amount + old.FeeAmount})
	} else if old.Type == "income" && old.AccountID.Valid {
		_ = qtx.UpdateAccountBalance(ctx, db.UpdateAccountBalanceParams{ID: old.AccountID.Int64, LedgerID: ledgerID, Balance: -(old.Amount + old.FeeAmount)})
	} else if old.Type == "transfer" && old.FromAccountID.Valid && old.ToAccountID.Valid {
		_ = qtx.UpdateAccountBalance(ctx, db.UpdateAccountBalanceParams{ID: old.FromAccountID.Int64, LedgerID: ledgerID, Balance: old.Amount + old.FeeAmount})
		_ = qtx.UpdateAccountBalance(ctx, db.UpdateAccountBalanceParams{ID: old.ToAccountID.Int64, LedgerID: ledgerID, Balance: -old.Amount})
	}

	// 2. 扣除新余额
	if req.Type == "expense" && req.AccountID != nil {
		acc, _ := qtx.GetAccount(ctx, db.GetAccountParams{ID: *req.AccountID, LedgerID: ledgerID})
		if acc.Balance < (req.Amount + req.FeeAmount) {
			return errors.New("insufficient balance for update")
		}
		_ = qtx.UpdateAccountBalance(ctx, db.UpdateAccountBalanceParams{ID: *req.AccountID, LedgerID: ledgerID, Balance: -(req.Amount + req.FeeAmount)})
	} else if req.Type == "income" && req.AccountID != nil {
		_ = qtx.UpdateAccountBalance(ctx, db.UpdateAccountBalanceParams{ID: *req.AccountID, LedgerID: ledgerID, Balance: req.Amount})
	} else if req.Type == "transfer" && req.FromAccountID != nil && req.ToAccountID != nil {
		_ = qtx.UpdateAccountBalance(ctx, db.UpdateAccountBalanceParams{ID: *req.FromAccountID, LedgerID: ledgerID, Balance: -(req.Amount + req.FeeAmount)})
		_ = qtx.UpdateAccountBalance(ctx, db.UpdateAccountBalanceParams{ID: *req.ToAccountID, LedgerID: ledgerID, Balance: req.Amount})
	}

	// 3. 更新流水文本
	err = qtx.UpdateTransactionBase(ctx, db.UpdateTransactionBaseParams{
		ID: transactionID, LedgerID: ledgerID, Amount: req.Amount,
		CategoryID:   pgtype.Int8{Int64: *req.CategoryID, Valid: req.CategoryID != nil},
		Note:         pgtype.Text{String: req.Note, Valid: req.Note != ""},
		TransactedAt: pgtype.Date{Time: req.TransactedAt, Valid: true},
	})
	if err != nil {
		return err
	}

	// 4. 重写标签
	_ = qtx.DeleteTransactionTags(ctx, transactionID)
	for _, tagID := range req.TagIDs {
		_ = qtx.AddTransactionTag(ctx, db.AddTransactionTagParams{TransactionID: transactionID, TagID: tagID})
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	// 写操作后失效缓存
	cache.InvalidateLedger(ctx, ledgerID)
	return nil
}

// Delete 需要传入 ledgerID 补全：软删除并退还余额
func (s *TransactionService) Delete(ctx context.Context, userID, ledgerID int64, transactionID int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	qtx := s.queries.WithTx(tx)

	t, err := qtx.GetTransactionForUpdate(ctx, db.GetTransactionForUpdateParams{ID: transactionID, LedgerID: ledgerID})
	if err != nil {
		return errors.New("流水不存在或已删除")
	}

	if t.Type == "income" && t.AccountID.Valid {
		err = qtx.UpdateAccountBalance(ctx, db.UpdateAccountBalanceParams{ID: t.AccountID.Int64, LedgerID: ledgerID, Balance: -(t.Amount + t.FeeAmount)})
	} else if t.Type == "expense" && t.AccountID.Valid {
		err = qtx.UpdateAccountBalance(ctx, db.UpdateAccountBalanceParams{ID: t.AccountID.Int64, LedgerID: ledgerID, Balance: t.Amount + t.FeeAmount})
	} else if t.Type == "transfer" && t.FromAccountID.Valid && t.ToAccountID.Valid {
		err = qtx.UpdateAccountBalance(ctx, db.UpdateAccountBalanceParams{ID: t.FromAccountID.Int64, LedgerID: ledgerID, Balance: t.Amount + t.FeeAmount})
		if err != nil {
			return err
		}
		err = qtx.UpdateAccountBalance(ctx, db.UpdateAccountBalanceParams{ID: t.ToAccountID.Int64, LedgerID: ledgerID, Balance: -t.Amount})
	}

	if err != nil {
		return err
	}

	err = qtx.SoftDeleteTransaction(ctx, db.SoftDeleteTransactionParams{ID: transactionID, LedgerID: ledgerID})
	if err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	// 写操作后失效缓存
	cache.InvalidateLedger(ctx, ledgerID)
	return nil
}

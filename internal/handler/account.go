package handler

import (
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/db"
	middleware "github.com/nefelibatapjb/bookkeeping-backend/internal/middleware"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/pkg/cache"
)

type AccountHandler struct {
	queries *db.Queries
	pool    *pgxpool.Pool
}

func NewAccountHandler(q *db.Queries, pool *pgxpool.Pool) *AccountHandler {
	return &AccountHandler{queries: q, pool: pool}
}

type CreateAccountReq struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Balance int64  `json:"balance"`
}

func (h *AccountHandler) List(w http.ResponseWriter, r *http.Request) {
	// 取 ledgerID
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)

	version := cache.GetLedgerVersion(r.Context(), ledgerID)
	cacheKey := cache.AccountListKey(ledgerID, version)

	var cached []db.Account
	if cache.GetJSON(r.Context(), cacheKey, &cached) {
		respondJSON(w, http.StatusOK, cached)
		return
	}

	accounts, err := h.queries.ListAccounts(r.Context(), ledgerID)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	cache.SetJSON(r.Context(), cacheKey, accounts, 3*time.Minute)
	respondJSON(w, http.StatusOK, accounts)
}

func (h *AccountHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(int64)
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)
	var req CreateAccountReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request")
		return
	}

	acc, err := h.queries.CreateAccount(r.Context(), db.CreateAccountParams{
		UserID:   userID,
		LedgerID: ledgerID, // 存入 ledger_id
		Name:     req.Name,
		Type:     req.Type,
		Balance:  req.Balance,
		Currency: "CNY",
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// 写操作后失效缓存
	cache.InvalidateLedger(r.Context(), ledgerID)
	respondJSON(w, http.StatusCreated, acc)
}

func (h *AccountHandler) Delete(w http.ResponseWriter, r *http.Request) {
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)

	// 1. 检查是否有流水关联
	count, err := h.queries.CountTransactionsByAccount(r.Context(), pgtype.Int8{Int64: id, Valid: true})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if count > 0 {
		respondError(w, http.StatusConflict, "该账户下存在流水记录，无法删除")
		return
	}

	// 2. 检查余额是否清零
	acc, err := h.queries.GetAccount(r.Context(), db.GetAccountParams{
		ID:       id,
		LedgerID: ledgerID,
	})
	if err == nil && acc.Balance != 0 {
		respondError(w, http.StatusConflict, "该账户余额不为 0，请先清空余额")
		return
	}

	// 3. 执行软删除
	err = h.queries.SoftDeleteAccount(r.Context(), db.SoftDeleteAccountParams{
		ID:       id,
		LedgerID: ledgerID,
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// 写操作后失效缓存
	cache.InvalidateLedger(r.Context(), ledgerID)
	w.WriteHeader(http.StatusNoContent)
}

type AdjustBalanceReq struct {
	TargetBalance int64 `json:"target_balance"` // 目标余额 (分)
}

func (h *AccountHandler) AdjustBalance(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(int64)
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	var req AdjustBalanceReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request")
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	qtx := h.queries.WithTx(tx)

	// 1. 获取当前账户
	acc, err := qtx.GetAccount(r.Context(), db.GetAccountParams{
		ID:       id,
		LedgerID: ledgerID,
	})
	if err != nil {
		respondError(w, http.StatusNotFound, "account not found")
		return
	}

	diff := req.TargetBalance - acc.Balance
	if diff == 0 {
		w.WriteHeader(http.StatusNoContent)
		return // 不需要调整
	}

	// 2. 更新账户余额为目标值
	err = qtx.UpdateAccountBalance(r.Context(), db.UpdateAccountBalanceParams{
		ID:       id,
		LedgerID: ledgerID,
		Balance:  diff,
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// 3. 生成一笔真实的流水（强行挂载一个特殊的分类）
	// 为了防止污染统计，前端统计图表那里可以排除这个分类
	// 这里为了简单，如果找不到系统分类，我们就随便挂一个ID或者传 NULL（取决于你的表约束）
	// 最好的做法是在 system 预设里加一个“余额调整”分类，这里我们暂时留空 category_id，如果你的库约束要求必须有，请传入具体分类ID。

	// 3. 获取系统预设的“余额调整”分类
	flowType := "income"
	if diff < 0 {
		flowType = "expense"
	}

	// 动态查询该分类的 ID
	cat, err := qtx.GetCategoryByNameAndType(r.Context(), db.GetCategoryByNameAndTypeParams{
		LedgerID: ledgerID,
		Name:     "余额调整",
		Type:     flowType,
	})
	if err != nil {
		// 如果老用户没这个分类，为了防崩，这里兜底建一个，或者报错
		respondError(w, http.StatusInternalServerError, "系统预设的余额调整分类缺失，请重新注册或联系管理员")
		return
	}

	// 4. 生成流水，挂上分类
	_, err = qtx.CreateTransaction(r.Context(), db.CreateTransactionParams{
		UserID:       userID,
		Type:         flowType,
		AccountID:    pgtype.Int8{Int64: id, Valid: true},
		Amount:       int64(math.Abs(float64(diff))), // 用绝对值
		Note:         pgtype.Text{String: "余额校准调整", Valid: true},
		TransactedAt: pgtype.Date{Time: time.Now(), Valid: true},
		CategoryID:   pgtype.Int8{Int64: cat, Valid: true}, // 挂上查到的分类
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// 写操作后失效缓存
	cache.InvalidateLedger(r.Context(), ledgerID)
	w.WriteHeader(http.StatusNoContent)
}

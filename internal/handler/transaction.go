package handler

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/db"
	middleware "github.com/nefelibatapjb/bookkeeping-backend/internal/middleware"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/service"
)

type TransactionHandler struct {
	svc     *service.TransactionService
	queries *db.Queries
}

func NewTransactionHandler(svc *service.TransactionService, q *db.Queries) *TransactionHandler {
	return &TransactionHandler{
		svc:     svc,
		queries: q,
	}
}

func (h *TransactionHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(int64)
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)
	var req service.CreateTransactionReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// 默认时间为现在
	if req.TransactedAt.IsZero() {
		req.TransactedAt = time.Now()
	}

	t, err := h.svc.Create(r.Context(), userID, ledgerID, req)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	respondJSON(w, http.StatusCreated, t)
}

func (h *TransactionHandler) List(w http.ResponseWriter, r *http.Request) {
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)

	// 解析时间、分页参数
	now := time.Now()
	firstOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	lastOfMonth := firstOfMonth.AddDate(0, 1, -1)

	fromStr := r.URL.Query().Get("from")
	toStr := r.URL.Query().Get("to")
	pageStr := r.URL.Query().Get("page")
	pageSizeStr := r.URL.Query().Get("page_size")
	accIDStr := r.URL.Query().Get("account_id")

	fromTime, toTime := firstOfMonth, lastOfMonth
	if fromStr != "" {
		fromTime, _ = time.Parse("2006-01-02", fromStr)
	}
	if toStr != "" {
		toTime, _ = time.Parse("2006-01-02", toStr)
	}

	page, _ := strconv.Atoi(pageStr)
	if page <= 0 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(pageSizeStr)
	if pageSize <= 0 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	var accountID pgtype.Int8
	if accIDStr != "" {
		id, _ := strconv.ParseInt(accIDStr, 10, 64)
		accountID = pgtype.Int8{Int64: id, Valid: true}
	}

	tagIDStr := r.URL.Query().Get("tag_id")
	var tagID pgtype.Int8
	if tagIDStr != "" {
		tid, _ := strconv.ParseInt(tagIDStr, 10, 64)
		tagID = pgtype.Int8{Int64: tid, Valid: true}
	}

	params := db.ListTransactionsParams{
		LedgerID:   ledgerID,
		FromDate:   pgtype.Date{Time: fromTime, Valid: true},
		ToDate:     pgtype.Date{Time: toTime, Valid: true},
		PageSize:   int32(pageSize),
		PageOffset: int32(offset),
		AccountID:  accountID,
		TagID:      tagID, // 新增
	}

	txs, err := h.queries.ListTransactions(r.Context(), params)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	total, err := h.queries.CountTransactions(r.Context(), db.CountTransactionsParams{
		LedgerID:  ledgerID,
		FromDate:  params.FromDate,
		ToDate:    params.ToDate,
		AccountID: accountID,
		TagID:     tagID, // 新增
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	type TxWithTags struct {
		db.ListTransactionsRow
		Tags []db.ListTagsByTransactionRow `json:"tags"`
	}

	result := make([]TxWithTags, len(txs))
	for i, tx := range txs {
		tags, _ := h.queries.ListTagsByTransaction(r.Context(), tx.ID)
		result[i] = TxWithTags{
			ListTransactionsRow: tx,
			Tags:                tags,
		}
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"data":  result,
		"total": total,
	})
}

func (h *TransactionHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(int64)
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		respondError(w, http.StatusBadRequest, "invalid transaction id")
		return
	}

	err = h.svc.Delete(r.Context(), userID, ledgerID, id)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *TransactionHandler) Export(w http.ResponseWriter, r *http.Request) {
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)

	now := time.Now()
	firstOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	lastOfMonth := firstOfMonth.AddDate(0, 1, -1)

	fromStr := r.URL.Query().Get("from")
	toStr := r.URL.Query().Get("to")
	fromTime, toTime := firstOfMonth, lastOfMonth
	if fromStr != "" {
		fromTime, _ = time.Parse("2006-01-02", fromStr)
	}
	if toStr != "" {
		toTime, _ = time.Parse("2006-01-02", toStr)
	}

	txs, err := h.queries.ExportTransactions(r.Context(), db.ExportTransactionsParams{
		LedgerID: ledgerID,
		FromDate: pgtype.Date{Time: fromTime, Valid: true},
		ToDate:   pgtype.Date{Time: toTime, Valid: true},
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// 设置响应头，让浏览器触发下载
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=transactions_%s_to_%s.csv", fromStr, toStr))

	// 写入 UTF-8 BOM，防止 Excel 打开中文乱码
	w.Write([]byte{0xEF, 0xBB, 0xBF})

	writer := csv.NewWriter(w)
	defer writer.Flush()

	// 写表头
	writer.Write([]string{"日期", "类型", "账户", "分类", "金额(元)", "手续费(元)", "备注"})

	// 写数据
	for _, tx := range txs {
		var accName, catName string
		if tx.AccountName.Valid {
			accName = tx.AccountName.String
		}
		if tx.CategoryName.Valid {
			catName = tx.CategoryName.String
		}

		typeStr := "支出"
		if tx.Type == "income" {
			typeStr = "收入"
		}
		if tx.Type == "transfer" {
			typeStr = "转账"
		}

		writer.Write([]string{
			tx.TransactedAt.Time.Format("2006-01-02"),
			typeStr,
			accName,
			catName,
			fmt.Sprintf("%.2f", float64(tx.Amount)/100.0),
			fmt.Sprintf("%.2f", float64(tx.FeeAmount)/100.0),
			tx.Note.String,
		})
	}
}

// 把原来的 Update 方法完全替换为这个：
func (h *TransactionHandler) Update(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(int64)
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		respondError(w, http.StatusBadRequest, "invalid transaction id")
		return
	}

	// 1. 定义一个专门用于接收前端传值的结构体
	var req struct {
		Type          string  `json:"type"`
		Amount        int64   `json:"amount"`
		FeeAmount     int64   `json:"fee_amount"`
		AccountID     *int64  `json:"account_id"`
		FromAccountID *int64  `json:"from_account_id"`
		ToAccountID   *int64  `json:"to_account_id"`
		CategoryID    *int64  `json:"category_id"`
		Note          string  `json:"note"`
		TransactedAt  string  `json:"transacted_at"` // 接收字符串
		TagIDs        []int64 `json:"tag_ids"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// 校验 amount <= 0
	if req.Amount <= 0 {
		respondError(w, http.StatusBadRequest, "amount must be greater than 0")
		return
	}

	// 2. 手动解析日期
	date, err := time.Parse("2006-01-02", req.TransactedAt)
	if err != nil {
		respondError(w, http.StatusBadRequest, "invalid date format")
		return
	}

	// 3. 组装给 Service 层的参数
	srvReq := service.CreateTransactionReq{
		Type:          req.Type,
		Amount:        req.Amount,
		FeeAmount:     req.FeeAmount,
		AccountID:     req.AccountID,
		FromAccountID: req.FromAccountID,
		ToAccountID:   req.ToAccountID,
		CategoryID:    req.CategoryID,
		Note:          req.Note,
		TransactedAt:  date,
		TagIDs:        req.TagIDs,
	}

	// 调用 Service 层极致的 Update 方法
	err = h.svc.Update(r.Context(), userID, ledgerID, id, srvReq)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/db"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/middleware"
)

type BudgetHandler struct {
	queries *db.Queries
}

func NewBudgetHandler(q *db.Queries) *BudgetHandler {
	return &BudgetHandler{
		queries: q,
	}
}

type CreateBudgetReq struct {
	CategoryID int64  `json:"category_id"`
	Amount     int64  `json:"amount"`
	Period     string `json:"period"`
	StartDate  string `json:"start_date"`
	EndDate    string `json:"end_date"`
}

func (h *BudgetHandler) List(w http.ResponseWriter, r *http.Request) {
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)

	// 默认查本月
	now := time.Now()
	startOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
	endOfMonth := startOfMonth.AddDate(0, 1, -1)

	budgets, err := h.queries.ListBudgetsWithSpent(r.Context(), db.ListBudgetsWithSpentParams{
		LedgerID:  ledgerID,
		StartDate: pgtype.Date{Time: startOfMonth, Valid: true},
		EndDate:   pgtype.Date{Time: endOfMonth, Valid: true},
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	respondJSON(w, http.StatusOK, budgets)
}

func (h *BudgetHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(int64)
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)

	var req CreateBudgetReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request")
		return
	}

	startDate, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		respondError(w, http.StatusBadRequest, "invalid start_date")
		return
	}
	endDate, err := time.Parse("2006-01-02", req.EndDate)
	if err != nil {
		respondError(w, http.StatusBadRequest, "invalid end_date")
		return
	}

	// 1. 检查重叠
	_, err = h.queries.CheckOverlappingBudget(r.Context(), db.CheckOverlappingBudgetParams{
		LedgerID:   ledgerID,
		CategoryID: pgtype.Int8{Int64: req.CategoryID, Valid: true},
		StartDate:  pgtype.Date{Time: startDate, Valid: true},
		EndDate:    pgtype.Date{Time: endDate, Valid: true},
	})
	if err == nil {
		// 查到了重叠预算，返回 409 状态码让前端捕获
		respondJSON(w, http.StatusConflict, map[string]string{"error": "该时间段内已有该分类的预算，请勿重复添加"})
		return
	}

	// 2. 正常创建
	b, err := h.queries.CreateBudget(r.Context(), db.CreateBudgetParams{
		UserID:     userID,
		LedgerID:   ledgerID,
		CategoryID: pgtype.Int8{Int64: req.CategoryID, Valid: true},
		Amount:     req.Amount,
		Period:     req.Period,
		StartDate:  pgtype.Date{Time: startDate, Valid: true},
		EndDate:    pgtype.Date{Time: endDate, Valid: true},
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	respondJSON(w, http.StatusOK, b)
}

// Update 修复：之前这里误写成了 DeleteBudget
func (h *BudgetHandler) Update(w http.ResponseWriter, r *http.Request) {
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)

	var req CreateBudgetReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request")
		return
	}

	startDate, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		respondError(w, http.StatusBadRequest, "invalid start_date")
		return
	}
	endDate, err := time.Parse("2006-01-02", req.EndDate)
	if err != nil {
		respondError(w, http.StatusBadRequest, "invalid end_date")
		return
	}

	err = h.queries.UpdateBudget(r.Context(), db.UpdateBudgetParams{
		ID:         id,
		LedgerID:   ledgerID,
		CategoryID: pgtype.Int8{Int64: req.CategoryID, Valid: true},
		Amount:     req.Amount,
		Period:     req.Period,
		StartDate:  pgtype.Date{Time: startDate, Valid: true},
		EndDate:    pgtype.Date{Time: endDate, Valid: true},
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *BudgetHandler) Delete(w http.ResponseWriter, r *http.Request) {
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)

	err := h.queries.DeleteBudget(r.Context(), db.DeleteBudgetParams{
		ID:       id,
		LedgerID: ledgerID,
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

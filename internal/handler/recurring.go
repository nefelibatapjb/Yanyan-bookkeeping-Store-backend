package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/db"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/middleware"
)

type RecurringHandler struct {
	queries *db.Queries
	pool    *pgxpool.Pool
}

func NewRecurringHandler(q *db.Queries, pool *pgxpool.Pool) *RecurringHandler {
	return &RecurringHandler{
		queries: q,
		pool:    pool,
	}
}

type CreateRecurringReq struct {
	AccountID     int64  `json:"account_id"`
	CategoryID    int64  `json:"category_id"`
	Amount        int64  `json:"amount"`
	Note          string `json:"note"`
	Frequency     string `json:"frequency"` // daily, weekly, monthly, yearly
	NextTriggerAt string `json:"next_trigger_at"`
}

func (h *RecurringHandler) ListRules(w http.ResponseWriter, r *http.Request) {
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)
	rules, err := h.queries.ListRecurringRules(r.Context(), ledgerID)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	respondJSON(w, http.StatusOK, rules)
}

func (h *RecurringHandler) CreateRule(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(int64)
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)
	var req CreateRecurringReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request")
		return
	}

	triggerDate, err := time.Parse("2006-01-02", req.NextTriggerAt)
	if err != nil {
		respondError(w, http.StatusBadRequest, "invalid date format")
		return
	}

	rule, err := h.queries.CreateRecurringRule(r.Context(), db.CreateRecurringRuleParams{
		UserID:        userID,
		LedgerID:      ledgerID,
		AccountID:     req.AccountID,
		CategoryID:    req.CategoryID,
		Amount:        req.Amount,
		Note:          pgtype.Text{String: req.Note, Valid: req.Note != ""},
		Frequency:     req.Frequency,
		NextTriggerAt: pgtype.Date{Time: triggerDate, Valid: true},
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	respondJSON(w, http.StatusCreated, rule)
}

func (h *RecurringHandler) DeleteRule(w http.ResponseWriter, r *http.Request) {
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		respondError(w, http.StatusInternalServerError, "failed to begin tx")
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	qtx := h.queries.WithTx(tx)

	// 1. 先删除对应的待确认记录
	_ = qtx.DeletePendingByRuleID(r.Context(), id)

	// 2. 再删除规则本身
	err = qtx.DeleteRecurringRule(r.Context(), db.DeleteRecurringRuleParams{
		ID:       id,
		LedgerID: ledgerID,
	})

	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *RecurringHandler) ListPending(w http.ResponseWriter, r *http.Request) {
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)
	pending, err := h.queries.ListPendingTransactions(r.Context(), ledgerID)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	respondJSON(w, http.StatusOK, pending)
}

type UpdatePendingReq struct {
	Status string `json:"status"` // confirmed, skipped
}

func (h *RecurringHandler) UpdatePendingStatus(w http.ResponseWriter, r *http.Request) {
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)

	var req UpdatePendingReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request")
		return
	}

	err := h.queries.UpdatePendingStatus(r.Context(), db.UpdatePendingStatusParams{
		ID:       id,
		LedgerID: ledgerID,
		Status:   req.Status,
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

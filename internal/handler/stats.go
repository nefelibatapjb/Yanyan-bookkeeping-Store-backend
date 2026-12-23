package handler

import (
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/db"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/middleware"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/pkg/cache"
)

type StatsHandler struct {
	queries *db.Queries
}

func NewStatsHandler(q *db.Queries) *StatsHandler {
	return &StatsHandler{queries: q}
}

// GetMonthlyStats 返回当月总览和分类占比
// @Summary      月度统计
// @Tags         stats
// @Produce      json
// @Security     Bearer
// @Param        year query int false "年份，默认今年"
// @Param        month query int false "月份，默认本月"
// @Success      200  {object}  map[string]interface{}
// @Router       /stats/monthly [get]
func (h *StatsHandler) GetMonthlyStats(w http.ResponseWriter, r *http.Request) {
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)

	now := time.Now()
	year := now.Year()
	month := int(now.Month())

	if y := r.URL.Query().Get("year"); y != "" {
		year, _ = strconv.Atoi(y)
	}
	if m := r.URL.Query().Get("month"); m != "" {
		month, _ = strconv.Atoi(m)
	}

	var accountID pgtype.Int8
	if a := r.URL.Query().Get("account_id"); a != "" {
		id, _ := strconv.ParseInt(a, 10, 64)
		accountID = pgtype.Int8{Int64: id, Valid: true}
	}

	firstDay := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.Local)
	lastDay := firstDay.AddDate(0, 1, -1)

	params := db.GetMonthlyStatsParams{
		LedgerID:  ledgerID,
		FromDate:  pgtype.Date{Time: firstDay, Valid: true},
		ToDate:    pgtype.Date{Time: lastDay, Valid: true},
		AccountID: accountID,
	}

	accKey := ""
	if accountID.Valid {
		accKey = strconv.FormatInt(accountID.Int64, 10)
	}
	version := cache.GetLedgerVersion(r.Context(), ledgerID)
	cacheKey := cache.StatsMonthlyKey(ledgerID, version, year, month, accKey)

	// 1. 先读缓存
	var cached map[string]any
	if cache.GetJSON(r.Context(), cacheKey, &cached) {
		respondJSON(w, http.StatusOK, cached)
		return
	}

	// 1. 获取总览
	overview, err := h.queries.GetMonthlyStats(r.Context(), params)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// 2. 获取分类占比
	catParams := db.GetCategoryExpenseStatsParams{
		LedgerID:  ledgerID,
		FromDate:  params.FromDate,
		ToDate:    params.ToDate,
		AccountID: accountID,
	}
	categories, err := h.queries.GetCategoryExpenseStats(r.Context(), catParams)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	resp := map[string]interface{}{
		"total_income":  overview.TotalIncome,
		"total_expense": overview.TotalExpense,
		"balance":       overview.TotalIncome - overview.TotalExpense,
		"categories":    categories,
	}

	// 3. 写缓存 3 分钟
	cache.SetJSON(r.Context(), cacheKey, resp, 3*time.Minute)

	respondJSON(w, http.StatusOK, resp)
}

// GetTrendStats 返回近 N 个月的收支趋势
// @Summary      趋势统计
// @Tags         stats
// @Produce      json
// @Security     Bearer
// @Param        months query int false "近几个月，默认 6"
// @Param        account_id query int false "可选账户id, 默认全部账户"
// @Success      200  {array}   interface{}
// @Router       /stats/trend [get]
func (h *StatsHandler) GetTrendStats(w http.ResponseWriter, r *http.Request) {
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)

	months := 6
	if m := r.URL.Query().Get("months"); m != "" {
		months, _ = strconv.Atoi(m)
	}
	if months <= 0 {
		months = 6
	}

	var accountID pgtype.Int8
	if a := r.URL.Query().Get("account_id"); a != "" {
		id, _ := strconv.ParseInt(a, 10, 64)
		accountID = pgtype.Int8{Int64: id, Valid: true}
	}

	now := time.Now()
	fromTime := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local).AddDate(0, -months+1, 0)

	accKey := ""
	if accountID.Valid {
		accKey = strconv.FormatInt(accountID.Int64, 10)
	}
	version := cache.GetLedgerVersion(r.Context(), ledgerID)
	cacheKey := cache.StatsTrendKey(ledgerID, version, months, accKey)

	var cached []db.GetAccountTrendStatsRow
	if cache.GetJSON(r.Context(), cacheKey, &cached) {
		respondJSON(w, http.StatusOK, cached)
		return
	}

	trends, err := h.queries.GetAccountTrendStats(r.Context(), db.GetAccountTrendStatsParams{
		LedgerID:  ledgerID,
		FromDate:  pgtype.Date{Time: fromTime, Valid: true},
		AccountID: accountID,
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	cache.SetJSON(r.Context(), cacheKey, trends, 3*time.Minute)

	respondJSON(w, http.StatusOK, trends)
}

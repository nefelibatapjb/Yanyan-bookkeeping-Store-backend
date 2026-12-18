package handler

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/db"
)

type CronHandler struct {
	queries *db.Queries
}

func NewCronHandler(q *db.Queries) *CronHandler {
	return &CronHandler{
		queries: q,
	}
}

// ScanRecurring 扫描所有用户到期的周期规则
// @Summary      扫描到期周期规则
// @Tags         internal
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Router       /internal/cron/scan-recurring [post]
func (h *CronHandler) ScanRecurring(w http.ResponseWriter, r *http.Request) {
	// 获取今天的日期作为触发基准
	today := pgtype.Date{Time: time.Now(), Valid: true}

	// 查询所有到期规则
	rules, err := h.queries.ListDueRecurringRules(r.Context(), today)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	createdCount := 0
	for _, rule := range rules {
		// 1. 生成待确认记录
		_, err := h.queries.CreatePendingTransaction(r.Context(), db.CreatePendingTransactionParams{
			UserID:       rule.UserID,
			LedgerID:     rule.LedgerID,
			RuleID:       rule.ID,
			Amount:       rule.Amount,
			Note:         rule.Note,
			ExpectedDate: rule.NextTriggerAt,
		})
		if err != nil {
			continue // 某条规则失败不影响其他规则
		}

		// 2. 计算下次触发时间
		var nextDate time.Time
		currentDate := rule.NextTriggerAt.Time
		switch rule.Frequency {
		case "daily":
			nextDate = currentDate.AddDate(0, 0, 1)
		case "weekly":
			nextDate = currentDate.AddDate(0, 0, 7)
		case "monthly":
			nextDate = currentDate.AddDate(0, 1, 0)
		case "yearly":
			nextDate = currentDate.AddDate(1, 0, 0)
		default:
			nextDate = currentDate.AddDate(0, 1, 0) // 默认按月
		}

		// 3. 更新规则的下次触发时间
		_ = h.queries.UpdateRecurringNextTrigger(r.Context(), db.UpdateRecurringNextTriggerParams{
			ID:            rule.ID,
			NextTriggerAt: pgtype.Date{Time: nextDate, Valid: true},
		})
		createdCount++
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"message": "scan complete",
		"count":   createdCount,
	})
}

package handler

import (
	"net/http"

	"github.com/hibiken/asynq"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/db"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/pkg/queue"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/tasks"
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
	// 投递到队列，异步执行
	err := queue.Enqueue(tasks.NewRecurringScanTask(), asynq.MaxRetry(3))
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	respondJSON(w, http.StatusOK, map[string]string{
		"message": "scan task enqueued",
	})
}

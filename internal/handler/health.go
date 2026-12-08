package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/nefelibatapjb/bookkeeping-backend/internal/db"
)

type HealthHandler struct {
	queries *db.Queries
}

func NewHealthHandler(q *db.Queries) *HealthHandler {
	return &HealthHandler{queries: q}
}

type HealthResponse struct {
	Status string `json:"status"`
	DB     string `json:"db"`
}

// Health godoc
// @Summary      健康检查
// @Description  检查服务与数据库连通性
// @Tags         system
// @Produce      json
// @Success      200  {object}  HealthResponse
// @Failure      503  {object}  HealthResponse
// @Router       /health [get]
func (h *HealthHandler) Health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	w.Header().Set("Content-Type", "application/json")

	if _, err := h.queries.PingDB(ctx); err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		json.NewEncoder(w).Encode(HealthResponse{Status: "degraded", DB: "disconnected"}) //nolint:errcheck
		return
	}

	json.NewEncoder(w).Encode(HealthResponse{Status: "ok", DB: "connected"}) //nolint:errcheck
}

package route

import (
	"github.com/go-chi/chi/v5"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/handler"
)

func RegisterAuthRoutes(r chi.Router, h *handler.AuthHandler) {
	// 公开路由
	r.Post("/auth/register", h.Register)
	r.Post("/auth/login", h.Login)
}

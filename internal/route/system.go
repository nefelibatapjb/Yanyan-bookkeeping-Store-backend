package route

import (
	"github.com/go-chi/chi/v5"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/handler"
)

func RegisterSystemRoutes(r chi.Router, health *handler.HealthHandler) {
	r.Get("/health", health.Health)
}

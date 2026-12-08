package route

import (
	"github.com/go-chi/chi/v5"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/handler"
)

func RegisterStatsRoutes(r chi.Router, h *handler.StatsHandler) {
	r.Route("/stats", func(r chi.Router) {
		r.Get("/monthly", h.GetMonthlyStats)
		r.Get("/trend", h.GetTrendStats)
	})
}

func RegisterPlanningRoutes(r chi.Router, budget *handler.BudgetHandler, recurring *handler.RecurringHandler) {
	r.Route("/budgets", func(r chi.Router) {
		r.Get("/", budget.List)
		r.Post("/", budget.Create)
		r.Put("/{id}", budget.Update)
		r.Delete("/{id}", budget.Delete)
	})

	r.Route("/recurring-rules", func(r chi.Router) {
		r.Get("/", recurring.ListRules)
		r.Post("/", recurring.CreateRule)
		r.Delete("/{id}", recurring.DeleteRule)
	})

	r.Route("/pending-transactions", func(r chi.Router) {
		r.Get("/", recurring.ListPending)
		r.Put("/{id}/status", recurring.UpdatePendingStatus) // 这里用 PUT 确认或忽略
	})
}

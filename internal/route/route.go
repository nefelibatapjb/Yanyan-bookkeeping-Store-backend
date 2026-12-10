package route

import (
	"github.com/go-chi/chi/v5"
	httpSwagger "github.com/swaggo/http-swagger/v2"

	"github.com/nefelibatapjb/bookkeeping-backend/internal/db"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/handler"
	middleware "github.com/nefelibatapjb/bookkeeping-backend/internal/middleware"
)

type Deps struct {
	Health      *handler.HealthHandler
	Auth        *handler.AuthHandler
	Account     *handler.AccountHandler
	Category    *handler.CategoryHandler
	Transaction *handler.TransactionHandler
	Stats       *handler.StatsHandler
	Budget      *handler.BudgetHandler
	Cron        *handler.CronHandler
	Recurring   *handler.RecurringHandler
	Tag         *handler.TagHandler
}

func Setup(r *chi.Mux, deps Deps, queries *db.Queries, jwtSecret string, enableSwagger bool) {
	if enableSwagger {
		r.Get("/swagger/*", httpSwagger.WrapHandler)
	}

	// 系统接口
	RegisterSystemRoutes(r, deps.Health)
	r.Post("/internal/cron/scan-recurring", deps.Cron.ScanRecurring)

	r.Route("/api/v1", func(r chi.Router) {
		RegisterAuthRoutes(r, deps.Auth)

		// 需要鉴权的接口分组
		r.Group(func(r chi.Router) {
			r.Use(middleware.Auth(jwtSecret, queries))

			r.Get("/me", deps.Auth.Me)
			r.Put("/me/profile", deps.Auth.UpdateProfile)
			r.Put("/me/password", deps.Auth.UpdatePassword)
			RegisterLedger(r, deps.Account, deps.Category, deps.Transaction, deps.Tag)
			RegisterStatsRoutes(r, deps.Stats)
			RegisterPlanningRoutes(r, deps.Budget, deps.Recurring)
		})
	})
}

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
	Ledger      *handler.LedgerHandler
}

func Setup(r *chi.Mux, deps Deps, queries *db.Queries, jwtSecret string, enableSwagger bool) {
	if enableSwagger {
		r.Get("/swagger/*", httpSwagger.WrapHandler)
	}

	// 系统接口
	RegisterSystemRoutes(r, deps.Health)
	r.Post("/internal/cron/scan-recurring", deps.Cron.ScanRecurring)

	r.Route("/api/v1", func(r chi.Router) {

		// 公开鉴权接口加 IP 失败限流
		r.Group(func(r chi.Router) {
			r.Use(middleware.LoginRateLimit)
			RegisterAuthRoutes(r, deps.Auth)
		})

		// 新增：公开获取邀请详情（不需要 token）
		r.Get("/invitations/{token}", deps.Ledger.GetInvitationInfo)

		// 第一层：只要登录即可（不要求当前选中账本）
		r.Group(func(r chi.Router) {
			r.Use(middleware.Auth(jwtSecret, queries))

			// 邀请接受/拒绝：用户此时可能还不是账本成员
			r.Post("/invitations/{token}/accept", deps.Ledger.AcceptInvite)
			r.Post("/invitations/{token}/reject", deps.Ledger.RejectInvite)

			// 第二层：需要具体的账本上下文
			r.Group(func(r chi.Router) {
				r.Use(middleware.RequireLedger(queries))
				r.Use(middleware.Idempotency) // 新增：只对 POST 生效
				r.Use(middleware.RateLimit)   // 新增限流

				RegisterUserRoutes(r, deps.Auth)
				RegisterLedger(r, deps.Account, deps.Category, deps.Transaction, deps.Tag, deps.Ledger)
				RegisterStatsRoutes(r, deps.Stats)
				RegisterPlanningRoutes(r, deps.Budget, deps.Recurring)

			})
		})
	})
}

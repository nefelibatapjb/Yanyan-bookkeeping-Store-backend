package route

import (
	"github.com/go-chi/chi/v5"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/handler"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/middleware"
)

func RegisterLedger(r chi.Router, acc *handler.AccountHandler, cat *handler.CategoryHandler, tx *handler.TransactionHandler, tag *handler.TagHandler, ledger *handler.LedgerHandler) {
	r.Route("/accounts", func(r chi.Router) {
		r.Get("/", acc.List)
		r.Put("/{id}/balance", acc.AdjustBalance)
		// 需要 account:manage 权限才能创建和删除
		r.Group(func(r chi.Router) {
			r.Use(middleware.RequirePermission("account:manage"))
			r.Post("/", acc.Create)
			r.Delete("/{id}", acc.Delete)
		})
	})

	r.Route("/categories", func(r chi.Router) {
		r.Get("/", cat.List)
		// 需要 category:manage 权限才能创建和删除
		r.Group(func(r chi.Router) {
			r.Use(middleware.RequirePermission("category:manage"))
			r.Post("/", cat.Create)
			r.Delete("/{id}", cat.Delete)
		})
	})

	r.Route("/transactions", func(r chi.Router) {
		r.Get("/", tx.List)
		r.Post("/", tx.Create)
		r.Delete("/{id}", tx.Delete) // 新增
		r.Get("/export", tx.Export)
		r.Put("/{id}", tx.Update)
	})

	r.Route("/tags", func(r chi.Router) {
		r.Get("/", tag.List)
		r.Post("/", tag.Create)
	})

	r.Route("/ledgers", func(r chi.Router) {
		r.Get("/", ledger.List)
		r.Post("/", ledger.Create)
		r.Post("/invite", ledger.InviteMember)        // 发邀请
		r.Get("/members", ledger.ListMembers)         // 成员列表
		r.Get("/invitations", ledger.ListInvitations) // 邀请记录
		r.Put("/members/{user_id}/role", ledger.UpdateMemberRole)
		r.Delete("/members/{user_id}", ledger.RemoveMember)
	})
}

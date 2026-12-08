package route

import (
	"github.com/go-chi/chi/v5"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/handler"
)

func RegisterLedger(r chi.Router, acc *handler.AccountHandler, cat *handler.CategoryHandler, tx *handler.TransactionHandler, tag *handler.TagHandler) {
	r.Route("/accounts", func(r chi.Router) {
		r.Get("/", acc.List)
		r.Post("/", acc.Create)
		r.Delete("/{id}", acc.Delete)
		r.Put("/{id}/balance", acc.AdjustBalance)
	})

	r.Route("/categories", func(r chi.Router) {
		r.Get("/", cat.List)
		r.Post("/", cat.Create)
		r.Delete("/{id}", cat.Delete)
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
}

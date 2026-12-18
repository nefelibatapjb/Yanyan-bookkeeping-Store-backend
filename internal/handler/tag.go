package handler

import (
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/db"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/middleware"
)

type TagHandler struct {
	queries *db.Queries
}

func NewTagHandler(q *db.Queries) *TagHandler { return &TagHandler{queries: q} }

func (h *TagHandler) List(w http.ResponseWriter, r *http.Request) {
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)
	tags, err := h.queries.ListTags(r.Context(), ledgerID)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	respondJSON(w, http.StatusOK, tags)
}

type CreateTagReq struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

func (h *TagHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(int64)
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)
	var req CreateTagReq
	json.NewDecoder(r.Body).Decode(&req)

	tag, err := h.queries.CreateTag(r.Context(), db.CreateTagParams{
		UserID:   userID,
		LedgerID: ledgerID,
		Name:     req.Name,
		Color:    pgtype.Text{String: req.Color, Valid: req.Color != ""},
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	respondJSON(w, http.StatusCreated, tag)
}

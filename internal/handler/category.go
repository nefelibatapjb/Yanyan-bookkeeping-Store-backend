package handler

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/db"
	middleware "github.com/nefelibatapjb/bookkeeping-backend/internal/middleware"
)

type CategoryHandler struct {
	queries *db.Queries
}

func NewCategoryHandler(q *db.Queries) *CategoryHandler {
	return &CategoryHandler{queries: q}
}

type CreateCategoryReq struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	ParentID  *int64 `json:"parent_id"`
	SortOrder int32  `json:"sort_order"`
}

func (h *CategoryHandler) List(w http.ResponseWriter, r *http.Request) {
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)
	// 支持 ?type=expense 或 income
	catType := r.URL.Query().Get("type")

	if catType != "" {
		cats, err := h.queries.ListCategoriesByType(r.Context(), db.ListCategoriesByTypeParams{
			LedgerID: ledgerID,
			Type:     catType,
		})
		if err != nil {
			respondError(w, http.StatusInternalServerError, err.Error())
			return
		}
		respondJSON(w, http.StatusOK, cats)
		return
	}

	cats, err := h.queries.ListCategories(r.Context(), ledgerID)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	respondJSON(w, http.StatusOK, cats)
}

func (h *CategoryHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(int64)
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)
	var req CreateCategoryReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request")
		return
	}

	var parentID pgtype.Int8
	if req.ParentID != nil {
		parentID = pgtype.Int8{Int64: *req.ParentID, Valid: true}
	}

	cat, err := h.queries.CreateCategory(r.Context(), db.CreateCategoryParams{
		UserID:    userID,
		LedgerID:  ledgerID,
		ParentID:  parentID,
		Name:      req.Name,
		Type:      req.Type,
		SortOrder: req.SortOrder,
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	respondJSON(w, http.StatusCreated, cat)
}

func (h *CategoryHandler) Delete(w http.ResponseWriter, r *http.Request) {
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)

	// 1. 检查分类是否存在
	cat, err := h.queries.GetCategory(r.Context(), db.GetCategoryParams{ID: id, LedgerID: ledgerID})
	if err != nil {
		respondError(w, http.StatusNotFound, "分类不存在")
		return
	}

	// 2. 防止删除系统预设分类（余额调整）
	if cat.Name == "余额调整" {
		respondError(w, http.StatusConflict, "系统预设分类无法删除")
		return
	}

	// 3. 检查是否有流水关联
	count, err := h.queries.CountTransactionsByCategory(r.Context(), pgtype.Int8{Int64: id, Valid: true})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// (注意：返回 409 状态码，前端可以直接通过 Toast 捕获并展示)
	if count > 0 {
		respondError(w, http.StatusConflict, "该分类下存在历史流水，无法删除")
		return
	}

	// 2. 执行软删除
	err = h.queries.SoftDeleteCategory(r.Context(), db.SoftDeleteCategoryParams{
		ID:       id,
		LedgerID: ledgerID,
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

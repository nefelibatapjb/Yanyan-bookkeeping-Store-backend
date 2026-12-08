package handler

import (
	"encoding/json"
	"net/http"

	"github.com/nefelibatapjb/bookkeeping-backend/internal/db"
	middleware "github.com/nefelibatapjb/bookkeeping-backend/internal/middleware"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/service"
)

type AuthHandler struct {
	svc     *service.AuthService
	queries *db.Queries
}

func NewAuthHandler(svc *service.AuthService, queries *db.Queries) *AuthHandler {
	return &AuthHandler{svc: svc, queries: queries}
}

type RegisterReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Nickname string `json:"nickname"`
}

type LoginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginRes struct {
	Token string `json:"token"`
}

// Register 用户注册
// @Summary      用户注册
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        request body RegisterReq true "注册信息"
// @Success      201  {object}  map[string]interface{}
// @Failure      400  {object}  map[string]string
// @Router       /auth/register [post]
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req RegisterReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
	}

	if req.Email == "" || req.Password == "" || req.Nickname == "" {
		respondError(w, http.StatusBadRequest, "email, password, and nickname are required")
		return
	}

	userID, err := h.svc.Register(r.Context(), req.Email, req.Password, req.Nickname)
	if err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}

	respondJSON(w, http.StatusCreated, map[string]interface{}{
		"message": "user registered successfully",
		"user_id": userID,
	})
}

// Login 用户登录
// @Summary      用户登录
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        request body LoginReq true "登录信息"
// @Success      200  {object}  LoginRes
// @Failure      401  {object}  map[string]string
// @Router       /auth/login [post]
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	token, err := h.svc.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}

	respondJSON(w, http.StatusOK, LoginRes{Token: token})
}

// Me 获取当前登录用户信息
// @Summary      获取当前用户
// @Tags         auth
// @Produce      json
// @Security     Bearer
// @Success      200  {object}  map[string]interface{}
// @Router       /me [get]
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(int64)
	perms := r.Context().Value(middleware.PermissionsKey).([]string)

	user, err := h.queries.GetUserByID(r.Context(), userID)
	if err != nil {
		respondError(w, http.StatusInternalServerError, "failed to get user")
		return
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"id":          user.ID,
		"email":       user.Email,
		"nickname":    user.Nickname,
		"permissions": perms,
	})
}

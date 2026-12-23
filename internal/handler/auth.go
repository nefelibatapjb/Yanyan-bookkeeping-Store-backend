package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/db"
	middleware "github.com/nefelibatapjb/bookkeeping-backend/internal/middleware"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/service"
	"golang.org/x/crypto/bcrypt"
)

type AuthHandler struct {
	svc     *service.AuthService
	queries *db.Queries
	storage *service.StorageService
}

func NewAuthHandler(svc *service.AuthService, queries *db.Queries, storage *service.StorageService) *AuthHandler {
	return &AuthHandler{svc: svc, queries: queries, storage: storage}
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

	ip := middleware.ClientIP(r)
	token, err := h.svc.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		middleware.IncrLoginFail(r.Context(), ip)
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}

	middleware.ResetLoginFail(r.Context(), ip)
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
		"avatar":      user.Avatar,
		"permissions": perms,
	})
}

type UpdateProfileReq struct {
	Nickname string `json:"nickname"`
}

type UpdatePasswordReq struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`
}

// UpdateProfile 更新当前登录用户信息
// @Summary      更新当前用户昵称
// @Tags         auth
// @Produce      json
// @Security     Bearer
// @Success      200  {object}  map[string]string{}
// @Router       /me/profile [put]
func (h *AuthHandler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(int64)
	var req UpdateProfileReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	err := h.queries.UpdateUserNickname(r.Context(), db.UpdateUserNicknameParams{
		ID:       userID,
		Nickname: req.Nickname,
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	respondJSON(w, http.StatusOK, map[string]string{
		"message": "user profile updated successfully",
	})
}

// UpdatePassword 更新当前登录用户密码
// @Summary      更新当前用户密码
// @Tags         auth
// @Produce      json
// @Security     Bearer
// @Success      200  {object}  map[string]string{}
// @Router       /me/password [put]
func (h *AuthHandler) UpdatePassword(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(int64)
	var req UpdatePasswordReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	user, err := h.queries.GetUserByID(r.Context(), userID)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// 验证旧密码
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.OldPassword)); err != nil {
		respondError(w, http.StatusUnauthorized, "旧密码错误")
		return
	}

	// 生成新密码哈希
	hashedPassword, _ := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)

	err = h.queries.UpdateUserPassword(r.Context(), db.UpdateUserPasswordParams{
		ID:           userID,
		PasswordHash: string(hashedPassword),
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	respondJSON(w, http.StatusOK, map[string]string{
		"message": "user password updated successfully",
	})
}

// UpdatePassword 更新当前登录用户头像
// @Summary      上传用户头像
// @Description  用户上传新的头像图片，系统会更新数据库记录并异步删除旧的头像文件。限制最大上传大小为 3MB。
// @Tags         auth
// @Accept       multipart/form-data
// @Produce      json
// @Param        avatar  formData  file     true  "头像文件 (最大 2MB)"
// @Success      200     {object}  map[string]string  "成功返回新的头像URL"  example({"avatar_url": "https://example.com/avatar/123.jpg"})
// @Failure      400     {object}  map[string]string  "请求错误: 文件过大、表单解析失败或未找到上传文件"
// @Failure      500     {object}  map[string]string  "服务器内部错误: 保存头像信息失败"
// @Router       /me/avatar [post]
// @Security     Bearer
func (h *AuthHandler) UploadAvatar(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(int64)

	// 限制请求体大小 3MB
	r.Body = http.MaxBytesReader(w, r.Body, 3<<20)
	if err := r.ParseMultipartForm(3 << 20); err != nil {
		respondError(w, http.StatusBadRequest, "文件过大或表单解析失败")
		return
	}

	file, header, err := r.FormFile("avatar")
	if err != nil {
		respondError(w, http.StatusBadRequest, "未找到上传文件")
		return
	}
	defer file.Close()

	// 查旧头像以便删除
	user, _ := h.queries.GetUserByID(r.Context(), userID)
	oldAvatar := ""
	if user.Avatar.Valid {
		oldAvatar = user.Avatar.String
	}

	// 上传新头像
	newURL, err := h.storage.UploadAvatar(r.Context(), file, header)
	if err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}

	// 更新数据库
	err = h.queries.UpdateUserAvatar(r.Context(), db.UpdateUserAvatarParams{
		ID:     userID,
		Avatar: pgtype.Text{String: newURL, Valid: true},
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, "保存头像信息失败")
		return
	}

	// 异步删除旧文件
	if oldAvatar != "" {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_ = h.storage.DeleteFile(ctx, oldAvatar)
		}()
	}

	respondJSON(w, http.StatusOK, map[string]string{
		"avatar_url": newURL,
	})
}

package handler

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/db"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/middleware"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/pkg/queue"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/service"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/tasks"
)

type LedgerHandler struct {
	queries *db.Queries
	pool    *pgxpool.Pool
	mail    *service.MailService
}

func NewLedgerHandler(q *db.Queries, pool *pgxpool.Pool, mail *service.MailService) *LedgerHandler {
	return &LedgerHandler{
		queries: q,
		pool:    pool,
		mail:    mail,
	}
}

func generateToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (h *LedgerHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(int64)
	ledgers, err := h.queries.ListUserLedgers(r.Context(), userID)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	respondJSON(w, http.StatusOK, ledgers)
}

type CreateLedgerReq struct {
	Name string `json:"name"`
	Type string `json:"type"` // family, team
}

func (h *LedgerHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(int64)
	var req CreateLedgerReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Type == "" {
		req.Type = "family"
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	qtx := h.queries.WithTx(tx)

	l, err := qtx.CreateLedger(r.Context(), db.CreateLedgerParams{
		Name: req.Name,
		Type: req.Type,
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	err = qtx.AddLedgerMember(r.Context(), db.AddLedgerMemberParams{
		LedgerID: l.ID,
		UserID:   userID,
		Role:     "owner",
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// 注意：这里为了省事，暂时先不给新家庭账本克隆分类，后面再处理
	if err := tx.Commit(r.Context()); err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	respondJSON(w, http.StatusCreated, l)
}

// InviteMember 邀请成员（仅 owner 可操作）
type InviteReq struct {
	Email string `json:"email"`
}

func (h *LedgerHandler) InviteMember(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(int64)
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)
	var req InviteReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Email == "" {
		respondError(w, http.StatusBadRequest, "invalid email")
		return
	}

	// 1. 校验当前用户是否为 owner
	member, err := h.queries.GetLedgerMember(r.Context(), db.GetLedgerMemberParams{
		LedgerID: ledgerID,
		UserID:   userID,
	})
	if err != nil || member.Role != "owner" {
		respondError(w, http.StatusForbidden, "只有账本拥有者可以邀请成员")
		return
	}

	// 2. 生成 token 并入库
	token := generateToken()
	expireAt := time.Now().AddDate(0, 0, 7)

	inv, err := h.queries.CreateInvitation(r.Context(), db.CreateInvitationParams{
		LedgerID:     ledgerID,
		InviterID:    userID,
		InviteeEmail: req.Email,
		Token:        token,
		ExpiresAt:    pgtype.Timestamptz{Time: expireAt, Valid: true},
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// 3. 异步发邮件（测试模式若邮箱不匹配 Resend 账号会失败，但不阻塞接口）
	ledger, _ := h.queries.GetLedgerByID(r.Context(), ledgerID)
	inviter, _ := h.queries.GetUserByID(r.Context(), userID)

	task, err := tasks.NewInviteEmailTask(tasks.InviteEmailPayload{
		To:          req.Email,
		LedgerName:  ledger.Name,
		InviterName: inviter.Nickname,
		Token:       token,
	})
	if err == nil {
		_ = queue.Enqueue(task, asynq.MaxRetry(3))
	}

	respondJSON(w, http.StatusCreated, inv)
}

// ListMembers 查看当前账本的成员列表
func (h *LedgerHandler) ListMembers(w http.ResponseWriter, r *http.Request) {
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)
	members, err := h.queries.ListLedgerMembers(r.Context(), ledgerID)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	respondJSON(w, http.StatusOK, members)
}

// ListInvitations 查看当前账本的邀请记录
func (h *LedgerHandler) ListInvitations(w http.ResponseWriter, r *http.Request) {
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)
	invs, err := h.queries.ListInvitationsByLedger(r.Context(), ledgerID)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	respondJSON(w, http.StatusOK, invs)
}

// AcceptInvite 接受邀请
func (h *LedgerHandler) AcceptInvite(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(int64)
	token := chi.URLParam(r, "token")
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	qtx := h.queries.WithTx(tx)

	inv, err := qtx.GetInvitationByToken(r.Context(), token)
	if err != nil {
		respondError(w, http.StatusNotFound, "邀请不存在")
		return
	}

	if inv.Status != "pending" || time.Now().After(inv.ExpiresAt.Time) {
		respondError(w, http.StatusBadRequest, "邀请已失效")
		return
	}

	user, err := qtx.GetUserByID(r.Context(), userID)
	if err != nil {
		respondError(w, http.StatusInternalServerError, "用户不存在")
		return
	}
	// 简单校验邮箱是否匹配（建议严格，或者只校验 token 即可；这里做匹配）
	if user.Email != inv.InviteeEmail {
		respondError(w, http.StatusForbidden, "该邀请不属于当前登录账号")
		return
	}

	// 加入账本（幂等）
	_ = qtx.AddLedgerMember(r.Context(), db.AddLedgerMemberParams{
		LedgerID: inv.LedgerID,
		UserID:   userID,
		Role:     "editor",
	})
	_ = qtx.UpdateInvitationStatus(r.Context(), db.UpdateInvitationStatusParams{
		ID: inv.ID, Status: "accepted",
	})
	if err := tx.Commit(r.Context()); err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	respondJSON(w, http.StatusOK, map[string]string{"message": "加入成功"})
}

// RejectInvite 拒绝邀请
func (h *LedgerHandler) RejectInvite(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	inv, err := h.queries.GetInvitationByToken(r.Context(), token)
	if err != nil {
		respondError(w, http.StatusNotFound, "邀请不存在")
		return
	}
	_ = h.queries.UpdateInvitationStatus(r.Context(), db.UpdateInvitationStatusParams{
		ID:     inv.ID,
		Status: "rejected",
	})
	respondJSON(w, http.StatusOK, map[string]string{"message": "已拒绝"})
}

// 辅助函数：检查当前用户是否为 owner
func (h *LedgerHandler) requireOwner(w http.ResponseWriter, r *http.Request, ledgerID, userID int64) bool {
	member, err := h.queries.GetLedgerMember(r.Context(), db.GetLedgerMemberParams{
		LedgerID: ledgerID,
		UserID:   userID,
	})
	if err != nil || member.Role != "owner" {
		respondError(w, http.StatusForbidden, "只有账本拥有者可以执行此操作")
		return false
	}
	return true
}

// UpdateMemberRole 修改成员角色
type RoleReq struct {
	Role string `json:"role"`
}

func (h *LedgerHandler) UpdateMemberRole(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(int64)
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)
	targetUserID, _ := strconv.ParseInt(chi.URLParam(r, "user_id"), 10, 64)

	if !h.requireOwner(w, r, ledgerID, userID) {
		return
	}
	var req RoleReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Role != "owner" && req.Role != "editor" && req.Role != "viewer" {
		respondError(w, http.StatusBadRequest, "invalid role")
		return
	}

	// 检查目标是否在当前账本中
	target, err := h.queries.GetLedgerMember(r.Context(), db.GetLedgerMemberParams{
		LedgerID: ledgerID,
		UserID:   targetUserID,
	})
	if err != nil {
		respondError(w, http.StatusNotFound, "成员不存在")
		return
	}

	// 如果要把 owner 降级，必须确保账本里至少还剩一个 owner
	if target.Role == "owner" && req.Role != "owner" {
		owners, _ := h.queries.CountLedgerOwners(r.Context(), ledgerID)
		if owners <= 1 {
			respondError(w, http.StatusBadRequest, "账本中至少需要保留一个拥有者")
			return
		}
	}

	err = h.queries.UpdateLedgerMemberRole(r.Context(), db.UpdateLedgerMemberRoleParams{
		LedgerID: ledgerID,
		UserID:   targetUserID,
		Role:     req.Role,
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RemoveMember 踢人（成员自身也可以调用此接口退出账本）
func (h *LedgerHandler) RemoveMember(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value(middleware.UserIDKey).(int64)
	ledgerID := r.Context().Value(middleware.LedgerIDKey).(int64)
	targetUserID, _ := strconv.ParseInt(chi.URLParam(r, "user_id"), 10, 64)

	// 检查目标成员是否存在
	target, err := h.queries.GetLedgerMember(r.Context(), db.GetLedgerMemberParams{
		LedgerID: ledgerID,
		UserID:   targetUserID,
	})
	if err != nil {
		respondError(w, http.StatusNotFound, "成员不存在")
		return
	}

	// 权限判断：owner 可以踢别人；普通成员只能踢自己（退出）
	if userID != targetUserID {
		if !h.requireOwner(w, r, ledgerID, userID) {
			return
		}
	}

	// 防止踢掉最后一个 owner
	if target.Role == "owner" {
		owners, _ := h.queries.CountLedgerOwners(r.Context(), ledgerID)
		if owners <= 1 {
			respondError(w, http.StatusBadRequest, "账本至少需要保留一位拥有者，无法退出或移除")
			return
		}
	}

	err = h.queries.RemoveLedgerMember(r.Context(), db.RemoveLedgerMemberParams{
		LedgerID: ledgerID,
		UserID:   targetUserID,
	})
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GetInvitationInfo 公开接口，用于前端展示邀请信息并预填邮箱
func (h *LedgerHandler) GetInvitationInfo(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	inv, err := h.queries.GetInvitationByToken(r.Context(), token)
	if err != nil {
		respondError(w, http.StatusNotFound, "邀请不存在或已失效")
		return
	}
	if inv.Status != "pending" || time.Now().After(inv.ExpiresAt.Time) {
		respondError(w, http.StatusBadRequest, "邀请已过期或已被处理")
		return
	}

	ledger, _ := h.queries.GetLedgerByID(r.Context(), inv.LedgerID)
	// 邮箱脱敏：例如 276****228@qq.com
	maskedEmail := inv.InviteeEmail
	if parts := strings.Split(inv.InviteeEmail, "@"); len(parts) == 2 && len(parts[0]) > 3 {
		maskedEmail = parts[0][:2] + "***" + parts[0][len(parts[0])-2:] + "@" + parts[1]
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"ledger_name":   ledger.Name,
		"invitee_email": maskedEmail,      // 脱敏显示
		"raw_email":     inv.InviteeEmail, // 前端预填用
	})
}

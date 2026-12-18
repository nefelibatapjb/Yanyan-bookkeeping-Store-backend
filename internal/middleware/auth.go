package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/nefelibatapjb/bookkeeping-backend/internal/db"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/pkg/jwt"
)

type contextKey string

const (
	UserIDKey      contextKey = "user_id"
	PermissionsKey contextKey = "permissions"
	LedgerIDKey    contextKey = "ledger_id"
)

// Auth 中间件：校验 JWT 并将用户信息注入 context, 只负责解析 JWT，校验用户身份
func Auth(jwtSecret string, queries *db.Queries) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
				unauthorized(w, "missing or invalid authorization header")
				return
			}

			tokenString := strings.TrimPrefix(authHeader, "Bearer ")
			claims, err := jwt.ParseToken(tokenString, jwtSecret)
			if err != nil {
				unauthorized(w, "invalid or expired token")
				return
			}

			// 获取用户权限
			perms, err := queries.GetUserPermissions(r.Context(), claims.UserID)
			if err != nil {
				unauthorized(w, "failed to load permissions")
				return
			}

			// 将 user_id 和 permissions 注入 context
			ctx := context.WithValue(r.Context(), UserIDKey, claims.UserID)
			ctx = context.WithValue(ctx, PermissionsKey, perms)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireLedger 校验当前请求的账本权限，并注入 LedgerIDKey
func RequireLedger(queries *db.Queries) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID := r.Context().Value(UserIDKey).(int64)
			ledgerIDStr := r.Header.Get("X-Ledger-ID")

			if ledgerIDStr == "" {
				ledgers, err := queries.ListUserLedgers(r.Context(), userID)
				if err != nil || len(ledgers) == 0 {
					unauthorized(w, "failed to load ledgers")
					return
				}
				ledgerIDStr = strconv.FormatInt(ledgers[0].ID, 10)
			}

			ledgerID, err := strconv.ParseInt(ledgerIDStr, 10, 64)
			if err != nil {
				unauthorized(w, "invalid ledger id")
				return
			}

			_, err = queries.GetLedgerMember(r.Context(), db.GetLedgerMemberParams{
				LedgerID: ledgerID,
				UserID:   userID,
			})
			if err != nil {
				unauthorized(w, "no access to this ledger")
				return
			}

			ctx := context.WithValue(r.Context(), LedgerIDKey, ledgerID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func unauthorized(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	json.NewEncoder(w).Encode(map[string]string{"error": msg}) //nolint:errcheck // 响应已开始写入，编码失败无法补救
}

// RequirePermission 检查用户是否拥有特定权限
func RequirePermission(permission string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// 从 context 中取出之前 Auth 中间件存入的权限列表
			perms, ok := r.Context().Value(PermissionsKey).([]string)
			if !ok {
				http.Error(w, "Forbidden: no permissions found", http.StatusForbidden)
				return
			}

			// 检查是否有指定权限
			hasPerm := false
			for _, p := range perms {
				if p == permission {
					hasPerm = true
					break
				}
			}

			if !hasPerm {
				http.Error(w, "Forbidden: insufficient permissions", http.StatusForbidden)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

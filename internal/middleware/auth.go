package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/nefelibatapjb/bookkeeping-backend/internal/db"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/pkg/jwt"
)

type contextKey string

const (
	UserIDKey      contextKey = "user_id"
	PermissionsKey contextKey = "permissions"
)

// Auth 中间件：校验 JWT 并将用户信息注入 context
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

func unauthorized(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	json.NewEncoder(w).Encode(map[string]string{"error": msg}) //nolint:errcheck // 响应已开始写入，编码失败无法补救
}

package middleware

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/nefelibatapjb/bookkeeping-backend/internal/pkg/cache"
)

const (
	rlWriteLimit = 60
	rlReadLimit  = 300
	rlUserLimit  = 600 // userID 全局兜底（不区分账本）
	rlWindow     = time.Minute
)

var (
	// Redis 连续失败计数（超过阈值进入降级；手动开关通过环境变量强制拒绝）
	redisFailStreak atomic.Int64
	degradeCount    atomic.Int64
	// 手动切“拒绝模式”：RATE_LIMIT_FAIL_MODE=deny 时，Redis 故障返回 503
)

func rlFailMode() string {
	mode := os.Getenv("RATE_LIMIT_FAIL_MODE")
	if mode == "" {
		return "allow"
	}
	return mode
}

func ClientIP(r *http.Request) string {
	xff := r.Header.Get("X-Forwarded-For")
	if xff != "" {
		for i := 0; i < len(xff); i++ {
			if xff[i] == ',' {
				return xff[:i]
			}
		}
		return xff
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

// RateLimit 挂在 Auth 之后、RequireLedger 之后（需要 userID/ledgerID）
func RateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, _ := r.Context().Value(UserIDKey).(int64)
		ledgerID, _ := r.Context().Value(LedgerIDKey).(int64)

		limit := rlReadLimit
		scope := "read"
		if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodDelete {
			limit = rlWriteLimit
			scope = "write"
		}

		// 1. 账本维度计数
		key := fmt.Sprintf("rl:%s:%d:%d", scope, userID, ledgerID)
		// 2. userID 全局兜底，防换账本绕过
		userKey := fmt.Sprintf("rl:user:%d", userID)

		count, err := cache.IncrWithExpire(r.Context(), key, rlWindow)
		if err != nil {
			handleRedisFail(w, r, "rate limit ledger count failed", err, next)
			return
		}
		userCount, err := cache.IncrWithExpire(r.Context(), userKey, rlWindow)
		if err != nil {
			handleRedisFail(w, r, "rate limit user count failed", err, next)
			return
		}

		// Redis 成功，重置失败计数
		redisFailStreak.Store(0)

		if count > int64(limit) || userCount > int64(rlUserLimit) {
			retryAfter := 60
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
			w.Header().Set("X-RateLimit-Limit", strconv.Itoa(limit))
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"error": "操作太频繁啦，休息一下再来吧",
			})
			return
		}

		w.Header().Set("X-RateLimit-Limit", strconv.Itoa(limit))
		rem := limit - int(count)
		if rem < 0 {
			rem = 0
		}
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(rem))

		next.ServeHTTP(w, r)
	})
}

func handleRedisFail(w http.ResponseWriter, r *http.Request, msg string, err error, next http.Handler) {
	degradeCount.Add(1)
	streak := redisFailStreak.Add(1)
	slog.Warn(msg, "error", err, "fail_streak", streak, "degrade_total", degradeCount.Load())

	// 连续失败 >= 5 或手动 deny 模式：直接拒绝
	if rlFailMode() == "deny" || streak >= 5 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "系统繁忙，请稍后再试",
		})
		return
	}
	// 默认降级放行
	next.ServeHTTP(w, r)
}

// 供登录接口使用的 IP 限流（仅失败计数，登录成功应在 Handler 里调用 ResetLoginFail）
func LoginRateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := ClientIP(r)
		key := fmt.Sprintf("rl:login:fail:%s", ip)
		// 读取当前失败次数，不主动 INCR（只有 Handler 登录失败时 INCR）
		var count int64
		if cache.RDB != nil {
			if v, err := cache.RDB.Get(r.Context(), key).Int64(); err == nil {
				count = v
			}
		}
		if count >= 20 {
			w.Header().Set("Retry-After", "60")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"error": "登录尝试太频繁，请 1 分钟后再试哦",
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// 登录失败时在 AuthHandler.Login 中调用
func IncrLoginFail(ctx context.Context, ip string) {
	_, _ = cache.IncrWithExpire(ctx, fmt.Sprintf("rl:login:fail:%s", ip), time.Minute)
}

// 登录成功时清零
func ResetLoginFail(ctx context.Context, ip string) {
	cache.DelKey(ctx, fmt.Sprintf("rl:login:fail:%s", ip))
}

// 导出供 Prometheus/监控用的降级计数
func RateLimitDegradeCount() int64 {
	return degradeCount.Load()
}

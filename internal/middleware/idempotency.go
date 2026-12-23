package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/nefelibatapjb/bookkeeping-backend/internal/pkg/cache"
)

type cachedResponse struct {
	Status string `json:"status"` // processing / done / failed
	Code   int    `json:"code,omitempty"`
	Body   string `json:"body,omitempty"`
}

// responseRecorder 捕获 handler 写入的响应
type responseRecorder struct {
	http.ResponseWriter
	status int
	buf    bytes.Buffer
}

func (r *responseRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *responseRecorder) Write(b []byte) (int, error) {
	r.buf.Write(b)
	return r.ResponseWriter.Write(b)
}

// Idempotency 仅拦截 POST 请求，读取 Idempotency-Key 头
func Idempotency(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			next.ServeHTTP(w, r)
			return
		}

		key := r.Header.Get("Idempotency-Key")
		if key == "" {
			next.ServeHTTP(w, r)
			return
		}

		userID, _ := r.Context().Value(UserIDKey).(int64)
		ledgerID, _ := r.Context().Value(LedgerIDKey).(int64)
		redisKey := fmt.Sprintf("idem:%s:%s:%d:%d:%s", r.Method, r.URL.Path, userID, ledgerID, key)

		// 1. 尝试原子占位 processing
		ok, err := cache.SetNXJSON(r.Context(), redisKey, cachedResponse{Status: "processing"}, 10*time.Second)
		if err != nil {
			// Redis 写失败：降级放行，并告警
			slog.Warn("idempotency redis SetNX failed, fallback to pass-through", "error", err, "key", redisKey)
			next.ServeHTTP(w, r)
			return
		}
		if !ok {
			// 已存在：读取旧状态
			var cached cachedResponse
			if cache.GetJSON(r.Context(), redisKey, &cached) {
				switch cached.Status {
				case "processing":
					// 旧请求正在处理中，直接返回 503
					writeIdemError(w, http.StatusConflict, "请求正在处理中，请稍候，不要重复提交哦")
					return
				case "done":
					// 旧请求已完成，直接返回旧响应
					w.Header().Set("Content-Type", "application/json")
					w.Header().Set("X-Idempotent-Replay", "true")
					w.WriteHeader(cached.Code)
					_, _ = w.Write([]byte(cached.Body))
					return
				case "failed":
					// 4xx 直接重放；5xx 若已过期则上面 SetNX 已能成功；这里仅做兜底重放
					w.Header().Set("Content-Type", "application/json")
					w.Header().Set("X-Idempotent-Replay", "true")
					w.WriteHeader(cached.Code)
					_, _ = w.Write([]byte(cached.Body))
					return
				}
			}
			// 缓存读不到但占位失败，极短窗口并发，返回处理中
			writeIdemError(w, http.StatusConflict, "请求正在处理中，请稍候，不要重复提交哦")
			return
		}

		// 2. 执行业务并捕获响应
		rec := &responseRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)

		code := rec.status
		body := rec.buf.String()

		// 3. 写回结果
		resp := cachedResponse{Status: "done", Code: code, Body: body}
		ttl := 10 * time.Minute
		if code >= 500 {
			resp.Status = "failed"
			ttl = 30 * time.Second // 5xx 短 TTL，过期后允许同 Key 重试
		} else if code >= 400 {
			resp.Status = "failed"
			ttl = 10 * time.Minute // 4xx 缓存原错
		}

		if err := cache.SetJSONWithErr(context.Background(), redisKey, resp, ttl); err != nil {
			slog.Warn("idempotency redis Set result failed", "error", err, "key", redisKey)
		}

	})
}

func writeIdemError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

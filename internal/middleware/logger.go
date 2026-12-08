package middleware

import (
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/fatih/color"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/pkg/logger"
)

func init() {
	// 强制开启颜色，对抗某些环境的误判
	color.NoColor = false
}

// RequestLogger 替换 chi 原生的 Logger
func RequestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 检查是否需要按日期切换本地文件
		logger.CheckAndRotate()

		start := time.Now()

		// 包装 ResponseWriter 以便获取状态码
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

		next.ServeHTTP(ww, r)

		duration := time.Since(start).Milliseconds()

		// 构造字段
		attrs := []any{
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", ww.Status()),
			slog.Int64("duration_ms", duration),
		}

		// 如果是本地开发环境，直接打印带颜色的 console 文本
		// slog 的 TextHandler 处理颜色不太方便，所以我们把信息直接作为 msg 打印
		// 同时利用 slog 的源信息（Source）来定位文件

		// 获取调用者信息（中间件自身不报错，主要是为了格式对齐，实际错误在 Handler 里打）
		msg := fmt.Sprintf("[%s] [%s] [%s] [%v ms]",
			logger.ColorMethod(r.Method),
			r.URL.Path,
			logger.ColorStatus(ww.Status()),
			duration,
		)

		// 记录请求日志
		// 注意：slog.Default() 内部已经处理了本地（文件/控制台）和线上（stdout）的切换
		if ww.Status() >= 500 {
			slog.Error(msg, attrs...)
		} else if ww.Status() >= 400 {
			slog.Warn(msg, attrs...)
		} else {
			slog.Info(msg, attrs...)
		}
	})
}

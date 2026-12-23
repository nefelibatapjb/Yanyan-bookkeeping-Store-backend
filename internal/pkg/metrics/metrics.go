package metrics

import (
	"context"
	"crypto/subtle"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	httpRequestsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Total HTTP requests",
		},
		[]string{"method", "path", "status"},
	)

	httpRequestDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request duration in seconds",
			Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
		},
		[]string{"method", "path"},
	)

	asynqTasksTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "asynq_tasks_total",
			Help: "Total Asynq tasks processed",
		},
		[]string{"type", "status"},
	)

	asynqQueueDepth = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "asynq_queue_depth",
			Help: "Asynq queue pending task count",
		},
		[]string{"queue"},
	)

	dbPoolConns = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "db_pool_conns",
			Help: "pgxpool connection counts",
		},
		[]string{"state"},
	)

	digitSegmentRegex = regexp.MustCompile(`/\d+(/|$)`)
)

func init() {
	prometheus.MustRegister(httpRequestsTotal, httpRequestDuration, asynqTasksTotal, asynqQueueDepth, dbPoolConns)
}

// RegisterRateLimitDegrade 注入来自 middleware 的降级计数器（避免循环依赖，用函数钩子）
func RegisterRateLimitDegrade(fn func() int64) {
	prometheus.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{
		Name: "ratelimit_degrade_total",
		Help: "Total rate limit Redis degrade events",
	}, func() float64 {
		return float64(fn())
	}))
}

// IncAsynqTask 任务完成时调用
func IncAsynqTask(taskType, status string) {
	asynqTasksTotal.WithLabelValues(taskType, status).Inc()
}

// SetQueueDepth 定时或钩子更新队列深度
func SetQueueDepth(queue string, depth float64) {
	asynqQueueDepth.WithLabelValues(queue).Set(depth)
}

// CollectDBPool 定时采集 pgxpool 状态
func CollectDBPool(pool *pgxpool.Pool) {
	stat := pool.Stat()
	dbPoolConns.WithLabelValues("total").Set(float64(stat.TotalConns()))
	dbPoolConns.WithLabelValues("idle").Set(float64(stat.IdleConns()))
	dbPoolConns.WithLabelValues("acquired").Set(float64(stat.AcquiredConns()))
	dbPoolConns.WithLabelValues("max").Set(float64(stat.MaxConns()))
}

// StartDBPoolCollector 后台定时采集 DB 池指标
func StartDBPoolCollector(ctx context.Context, pool *pgxpool.Pool, interval time.Duration) {
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				CollectDBPool(pool)
			}
		}
	}()
}

// MetricsMiddleware 记录 HTTP 指标；/metrics 自身跳过
func MetricsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/metrics" {
			next.ServeHTTP(w, r)
			return
		}

		start := time.Now()
		ww := &statusRecorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(ww, r)

		method := normalizeMethod(r.Method)
		path := chi.RouteContext(r.Context()).RoutePattern()
		if path == "" {
			// fallback：把路径里的纯数字段替换为 {id}，防止高基数
			path = digitSegmentRegex.ReplaceAllString(r.URL.Path, "/{id}$1")
		}

		status := strconv.Itoa(ww.status)
		httpRequestsTotal.WithLabelValues(method, path, status).Inc()
		httpRequestDuration.WithLabelValues(method, path).Observe(time.Since(start).Seconds())
	})
}

func normalizeMethod(m string) string {
	switch strings.ToUpper(m) {
	case "GET", "POST", "PUT", "DELETE", "PATCH", "OPTIONS", "HEAD":
		return strings.ToUpper(m)
	default:
		return "OTHER"
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// MetricsHandler 返回带 token 校验的 metrics handler
func MetricsHandler(token string) http.Handler {
	h := promhttp.Handler()
	if token == "" {
		return h
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("X-Metrics-Token")
		if got == "" {
			got = r.URL.Query().Get("token")
		}
		// 也兼容 Grafana 的 Bearer Token 认证
		if got == "" {
			auth := r.Header.Get("Authorization")
			if strings.HasPrefix(auth, "Bearer ") {
				got = strings.TrimPrefix(auth, "Bearer ")
			}
		}
		if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		h.ServeHTTP(w, r)
	})
}

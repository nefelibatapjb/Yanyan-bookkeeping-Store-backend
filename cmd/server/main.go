package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/hibiken/asynq"

	_ "github.com/nefelibatapjb/bookkeeping-backend/docs"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/config"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/db"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/handler"
	appmw "github.com/nefelibatapjb/bookkeeping-backend/internal/middleware"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/pkg/cache"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/pkg/logger"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/pkg/metrics"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/pkg/queue"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/route"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/service"
	"github.com/nefelibatapjb/bookkeeping-backend/internal/tasks"
)

// @title           Bookkeeping API
// @version         1.0
// @description     记账系统 API
// @host            localhost:8080
// @BasePath        /api/v1
// @securityDefinitions.apikey Bearer
// @in              header
// @name            Authorization

func main() {
	// 1. 加载配置
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config load failed: %v", err)
	}

	// 2. 初始化日志系统
	logger.InitLogger(cfg.Env)
	slog.Info("Logger initialized", "env", cfg.Env)

	// 初始化Redis
	if err := cache.InitRedis(cfg.RedisURL); err != nil {
		slog.Error("redis init failed", "error", err)
		os.Exit(1)
	}
	slog.Info("Redis connected")

	// 3. 初始化数据库
	ctx := context.Background()
	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("db pool init failed", "error", err)
		os.Exit(1)
	}

	queries := db.New(pool)

	// 初始化 StorageService (读取环境变量)
	storageSvc, err := service.NewStorageService()
	if err != nil {
		slog.Error("failed to init R2 storage", "error", err)
		pool.Close()
		os.Exit(1)
	}

	// 4. 初始化 Service
	authSvc := service.NewAuthService(pool, queries, cfg.JWTSecret)
	transactionSvc := service.NewTransactionService(pool, queries)
	mailSvc := service.NewMailService()

	// 初始化队列 Client
	if err := queue.InitClient(cfg.RedisURL); err != nil {
		slog.Error("queue client init failed", "error", err)
		pool.Close()
		os.Exit(1)
	}

	// 初始化队列 Server（内嵌 Worker）
	queueSrv, err := queue.NewServer(cfg.RedisURL)
	if err != nil {
		slog.Error("queue server init failed", "error", err)
		pool.Close()
		os.Exit(1)
	}

	taskHandlers := &tasks.Handlers{
		Queries: queries,
		Mail:    mailSvc,
	}
	mux := asynq.NewServeMux()
	taskHandlers.Register(mux)

	go func() {
		slog.Info("Asynq worker started")
		if err := queueSrv.Run(mux); err != nil {
			slog.Error("Asynq server stopped", "error", err)
		}
	}()

	// 5. 初始化 Handler
	healthHandler := handler.NewHealthHandler(queries)
	authHandler := handler.NewAuthHandler(authSvc, queries, storageSvc)
	accountHandler := handler.NewAccountHandler(queries, pool)
	categoryHandler := handler.NewCategoryHandler(queries)
	transactionHandler := handler.NewTransactionHandler(transactionSvc, queries)
	statsHandler := handler.NewStatsHandler(queries)
	budgetHandler := handler.NewBudgetHandler(queries)
	cronHandler := handler.NewCronHandler(queries)
	recurringHandler := handler.NewRecurringHandler(queries, pool)
	tagHandler := handler.NewTagHandler(queries)
	ledgerHandler := handler.NewLedgerHandler(queries, pool, mailSvc)

	// 6. 指标采集上下文（放在 pool defer 之后，确保先取消采集再关池）
	metricsCtx, metricsCancel := context.WithCancel(context.Background())
	defer metricsCancel()
	defer pool.Close()

	// 启动 DB pool 指标采集
	metrics.StartDBPoolCollector(metricsCtx, pool, 15*time.Second)

	// 注入限流降级计数
	metrics.RegisterRateLimitDegrade(appmw.RateLimitDegradeCount)

	// 启动 Asynq 队列深度采集
	queueOpt, err := queue.ParseRedisOpt(cfg.RedisURL)
	if err != nil {
		slog.Warn("failed to parse redis opt for queue inspector", "error", err)
	} else {
		inspector := asynq.NewInspector(queueOpt)
		go func() {
			ticker := time.NewTicker(30 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-metricsCtx.Done():
					return
				case <-ticker.C:
					if info, err := inspector.GetQueueInfo("default"); err != nil {
						metrics.SetQueueDepth("default", float64(info.Pending))
					}
				}
			}
		}()
	}

	// 7. 路由挂载
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(metrics.MetricsMiddleware) // 放在最外层，/metrics 自身会跳过

	// 新增：CORS 跨域配置
	r.Use(cors.Handler(cors.Options{
		// 允许的来源，本地开发是 5173，线上部署后可以改成你的 Cloudflare Pages 域名
		AllowedOrigins:   []string{"http://localhost:5173", "https://*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token", "X-Ledger-ID", "Idempotency-Key"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: true, // 允许携带 Cookie 或 Authorization
		MaxAge:           300,  // 预检请求缓存时间（秒）
	}))

	// 移除了 middleware.RealIP，防范 IP 欺骗漏洞
	r.Use(appmw.RequestLogger) // 使用自定义的彩色日志中间件
	r.Use(middleware.Recoverer)

	// 公开 metrics 端点（token 校验）
	r.Get("/metrics", metrics.MetricsHandler(cfg.MetricsToken).ServeHTTP)

	route.Setup(r, route.Deps{
		Health:      healthHandler,
		Auth:        authHandler,
		Account:     accountHandler,
		Category:    categoryHandler,
		Transaction: transactionHandler,
		Stats:       statsHandler,
		Budget:      budgetHandler,
		Cron:        cronHandler,
		Recurring:   recurringHandler,
		Tag:         tagHandler,
		Ledger:      ledgerHandler,
	}, queries, cfg.JWTSecret, cfg.Env != "production")

	// 8. 启动服务器
	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: r,
	}

	go func() {
		slog.Info("Bookkeeping is running🚀", "port", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	// 9. 优雅关闭
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("shutting down...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("shutdown error", "error", err)
	}

	// 停掉 Worker
	queueSrv.Shutdown()
}

package queue

import (
	"context"
	"crypto/tls"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
)

var Client *asynq.Client

// ParseRedisOpt 把 rediss:// URL 转成 Asynq 的连接选项
func ParseRedisOpt(redisURL string) (asynq.RedisConnOpt, error) {
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		return asynq.RedisClientOpt{}, err
	}

	tlsCfg := opt.TLSConfig
	if tlsCfg == nil {
		tlsCfg = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	return asynq.RedisClientOpt{
		Addr:      opt.Addr,
		Password:  opt.Password,
		TLSConfig: tlsCfg,
	}, nil
}

// InitClient 初始化任务入队客户端
func InitClient(redisURL string) error {
	opt, err := ParseRedisOpt(redisURL)
	if err != nil {
		return fmt.Errorf("queue parse redis failed: %w", err)
	}
	Client = asynq.NewClient(opt)

	// 验证连接
	if err := Client.Ping(); err != nil {
		return fmt.Errorf("asynq client ping failed: %w", err)
	}
	return nil
}

// Enqueue 通用入队（供业务调用）
func Enqueue(task *asynq.Task, opts ...asynq.Option) error {
	if Client == nil {
		return fmt.Errorf("asynq client not initialized")
	}
	_, err := Client.Enqueue(task, opts...)
	return err
}

// NewServer 创建内嵌 Worker Server
func NewServer(redisURL string) (*asynq.Server, error) {
	opt, err := ParseRedisOpt(redisURL)
	if err != nil {
		return nil, err
	}
	return asynq.NewServer(opt, asynq.Config{
		Concurrency:              5,
		TaskCheckInterval:        120 * time.Second, // 空队列检查间隔
		DelayedTaskCheckInterval: 120 * time.Second, // 延迟/重试队列检查间隔
		Queues: map[string]int{
			"default": 1,
		},
		ErrorHandler: asynq.ErrorHandlerFunc(func(ctx context.Context, task *asynq.Task, err error) {
			// 这里可接入你的 slog 日志
			fmt.Printf("[asynq] task %s failed: %v\n", task.Type(), err)
		}),
		RetryDelayFunc: func(n int, e error, t *asynq.Task) time.Duration {
			// 指数退避，最长 5 分钟
			delay := time.Duration(n*n) * time.Second
			if delay > 5*time.Minute {
				delay = 5 * time.Minute
			}
			return delay
		},
	}), nil
}

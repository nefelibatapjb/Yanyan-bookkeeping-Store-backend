package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	// 缓存 Key 前缀，方便写操作时统一失效
	PrefixVersion      = "cache:version"
	PrefixStatsMonthly = "stats:monthly"
	PrefixStatsTrend   = "stats:trend"
	PrefixAccounts     = "accounts"
)

var RDB *redis.Client

// InitRedis 根据 rediss:// URL 初始化 Redis 客户端
func InitRedis(redisURL string) error {
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		return fmt.Errorf("parse REDIS_URL failed: %w", err)
	}

	RDB = redis.NewClient(opt)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := RDB.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("redis ping failed: %w", err)
	}

	return nil
}

// GetJSON 从缓存读取并反序列化到目标结构，未命中返回 false
func GetJSON(ctx context.Context, key string, dest any) bool {
	if RDB == nil {
		return false
	}

	val, err := RDB.Get(ctx, key).Result()
	if err != nil {
		return false
	}
	return json.Unmarshal([]byte(val), dest) == nil
}

// SetJSON 序列化并写入缓存（带 TTL）
func SetJSON(ctx context.Context, key string, value any, ttl time.Duration) {
	if RDB == nil {
		return
	}
	data, err := json.Marshal(value)
	if err != nil {
		return
	}
	_ = RDB.Set(ctx, key, data, ttl).Err()
}

// GetLedgerVersion 获取账本当前缓存版本（不存在则返回 0）
func GetLedgerVersion(ctx context.Context, ledgerID int64) int64 {
	if RDB == nil {
		return 0
	}
	v, err := RDB.Get(ctx, versionKey(ledgerID)).Int64()
	if err != nil {
		return 0
	}
	return v
}

// InvalidateLedger 精准失效：只 INCR 版本号，1 条命令搞定
func InvalidateLedger(ctx context.Context, ledgerID int64) {
	if RDB == nil {
		return
	}

	_ = RDB.Incr(ctx, versionKey(ledgerID)).Err()
}

func versionKey(ledgerID int64) string {
	return fmt.Sprintf("%s:%d", PrefixVersion, ledgerID)
}

// SetNXJSON 原子写入，仅当 key 不存在时成功；返回值表示是否抢占成功
func SetNXJSON(ctx context.Context, key string, value any, ttl time.Duration) (bool, error) {
	if RDB == nil {
		return true, nil
	}
	data, err := json.Marshal(value)
	if err != nil {
		return false, err
	}
	return RDB.SetNX(ctx, key, data, ttl).Result()
}

// SetJSONWithErr 带错误返回的写入，用于幂等结果落盘告警
func SetJSONWithErr(ctx context.Context, key string, value any, ttl time.Duration) error {
	if RDB == nil {
		return nil
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return RDB.Set(ctx, key, data, ttl).Err()
}

// IncrWithExpire 固定窗口计数：首次 INCR 时设置过期时间
func IncrWithExpire(ctx context.Context, key string, window time.Duration) (int64, error) {
	if RDB == nil {
		return 0, nil
	}
	val, err := RDB.Incr(ctx, key).Result()
	if err != nil {
		return 0, err
	}
	if val == 1 {
		_ = RDB.Expire(ctx, key, window).Err()
	}
	return val, nil
}

// —— Key 构造函数 ——

func AccountListKey(ledgerID int64, version int64) string {
	return fmt.Sprintf("%s:%d:v%d", PrefixAccounts, ledgerID, version)
}

func StatsMonthlyKey(ledgerID int64, version int64, year, month int, accountID string) string {
	if accountID == "" {
		accountID = "all"
	}
	return fmt.Sprintf("%s:%d:v%d:%d-%d:%s", PrefixStatsMonthly, ledgerID, version, year, month, accountID)
}

func StatsTrendKey(ledgerID int64, version int64, months int, accountID string) string {
	if accountID == "" {
		accountID = "all"
	}
	return fmt.Sprintf("%s:%d:v%d:%d:%s", PrefixStatsTrend, ledgerID, version, months, accountID)
}

// DelKey 删除计数 key（用于登录成功清零失败次数）
func DelKey(ctx context.Context, key string) {
	if RDB != nil {
		_ = RDB.Del(ctx, key).Err()
	}
}

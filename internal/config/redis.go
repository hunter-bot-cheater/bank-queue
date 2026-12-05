package config

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// InitRedis 创建 Redis 客户端并立刻 Ping 一次。
// 返回可用客户端与 error，调用方负责在退出时 Close。
// NewClient 本身不建连，缺少 Ping 会把配置错误推迟到第一个业务请求。
// 连接失败时关闭已建的连接再返回错误，避免进程退出前留下泄漏。
func InitRedis(cfg RedisConfig) (*redis.Client, error) {
	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.Addr,
		Password: cfg.Password,
		DB:       cfg.DB,
		PoolSize: cfg.PoolSize,

		// 超时分开设，避免 Redis 卡住时把 HTTP 请求拖满 5 秒默认值。
		DialTimeout:  2 * time.Second,
		ReadTimeout:  500 * time.Millisecond,
		WriteTimeout: 500 * time.Millisecond,
		PoolTimeout:  100 * time.Millisecond,

		// 关闭重试。登记与限流都属于「连不上就走失败分支」的用途，
		// 重试三次只会把一次故障放大成三倍延迟。
		MaxRetries: -1,

		// go-redis 默认把调用方的 ctx 换成 Background，
		// 打开这个开关后 WithTimeout 才能传到 socket 读写。
		ContextTimeoutEnabled: true,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		if closeErr := rdb.Close(); closeErr != nil {
			// 两个错误都用 %w 包装，调用方用 errors.Is 都能判断出来。
			return nil, fmt.Errorf("connect redis: %w; close client: %w", err, closeErr)
		}
		return nil, fmt.Errorf("connect redis: %w", err)
	}
	return rdb, nil
}

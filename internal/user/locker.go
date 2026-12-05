package user

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"bank-queue/internal/keys"
)

// LoginLocker 记录登录失败次数并判断是否锁定。
// 按用户名计数，攻击者换 IP 也绕不过锁定。
// 接口定义在消费方，测试可用内存实现，不需要 Redis。
type LoginLocker interface {
	Failures(ctx context.Context, username string) (int, error)
	RecordFailure(ctx context.Context, username string, window time.Duration) (int, error)
	Clear(ctx context.Context, username string) error
}

// redisLoginLocker 用 Redis 计数，key 带用户名，TTL 实现滑动锁定窗口。
type redisLoginLocker struct {
	rdb *redis.Client
}

// NewLoginLocker 创建 Redis 实现。
// rdb 在装配期已校验，这里不重复判空。
func NewLoginLocker(rdb *redis.Client) LoginLocker {
	return &redisLoginLocker{rdb: rdb}
}

// Failures 返回当前失败次数，键不存在时返回 0。
// Redis 故障返回 error，由调用方决定是否降级。
func (l *redisLoginLocker) Failures(ctx context.Context, username string) (int, error) {
	value, err := l.rdb.Get(ctx, keys.LoginFailKey(username)).Int()
	// 用 errors.Is 判断，go-redis 可能把哨兵包一层再返回。
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return value, nil
}

// RecordFailure 失败次数加一，并刷新锁定窗口。
// 用 INCR 而不是先 GET 再 SET，避免并发失败时丢计数。
// 每次失败都重设 TTL，让计数窗口从最后一次失败开始算；只在首次设置的话，
// 万一那次 Expire 失败，key 会永久保留，账号被永久锁死。
func (l *redisLoginLocker) RecordFailure(ctx context.Context, username string, window time.Duration) (int, error) {
	key := keys.LoginFailKey(username)
	value, err := l.rdb.Incr(ctx, key).Result()
	if err != nil {
		return 0, fmt.Errorf("record login failure: %w", err)
	}
	if err := l.rdb.Expire(ctx, key, window).Err(); err != nil {
		return 0, fmt.Errorf("expire login failure key: %w", err)
	}
	return int(value), nil
}

// Clear 登录成功后清空计数。
// 只删当前用户的 key，不影响其他账号。
func (l *redisLoginLocker) Clear(ctx context.Context, username string) error {
	return l.rdb.Del(ctx, keys.LoginFailKey(username)).Err()
}

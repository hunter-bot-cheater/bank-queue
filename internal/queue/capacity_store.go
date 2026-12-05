package queue

import (
	"context"
	"errors"
	"strconv"

	"github.com/redis/go-redis/v9"
)

// capacityKey 保存管理员调整后的队列容量。
// 配置文件里的值只是默认值，改过的值以这个键为准，重启后仍然生效。
const capacityKey = "queue:capacity"

// CapacityStore 持久化运行时容量。
// 只有一个整数，用 Redis 字符串保存，不需要为此新开一张表。
type CapacityStore interface {
	Load(ctx context.Context) (int, error)
	Save(ctx context.Context, capacity int) error
}

// RedisCapacityStore 是 CapacityStore 的 Redis 实现。
type RedisCapacityStore struct {
	client *redis.Client
}

// NewRedisCapacityStore 创建容量存储，client 在装配期已校验非空。
func NewRedisCapacityStore(client *redis.Client) *RedisCapacityStore {
	return &RedisCapacityStore{client: client}
}

// Load 读取容量，键不存在时返回 0。
// 返回 0 表示还没人改过，调用方沿用配置文件里的默认值。
func (s *RedisCapacityStore) Load(ctx context.Context) (int, error) {
	value, err := s.client.Get(ctx, capacityKey).Result()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	capacity, err := strconv.Atoi(value)
	if err != nil {
		return 0, err
	}
	return capacity, nil
}

// Save 覆盖容量，不设过期时间。
func (s *RedisCapacityStore) Save(ctx context.Context, capacity int) error {
	return s.client.Set(ctx, capacityKey, strconv.Itoa(capacity), 0).Err()
}

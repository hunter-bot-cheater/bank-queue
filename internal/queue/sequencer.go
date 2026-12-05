package queue

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

const sequencePrefix = "queue:seq:v1:"

// redisSequencer 用 Redis INCR 生成每日号序。
// key 里带业务日期，跨天自动从 1 重新计数，不需要定时任务清理旧计数。
type redisSequencer struct {
	rdb *redis.Client
}

// NewSequencer 创建 Redis 号序生成器。
func NewSequencer(rdb *redis.Client) Sequencer {
	return &redisSequencer{rdb: rdb}
}

// Next 返回指定日期与种类的下一个序号，从 1 开始。
func (s *redisSequencer) Next(ctx context.Context, businessDate, kind string) (int, error) {
	// key 里带日期与种类，普通号和 VIP 号各自计数。
	// INCR 是原子操作，多个实例并发取号也不会拿到相同序号。
	key := sequencePrefix + businessDate + ":" + kind
	value, err := s.rdb.Incr(ctx, key).Result()
	if err != nil {
		return 0, fmt.Errorf("increment ticket sequence: %w", err)
	}
	return int(value), nil
}

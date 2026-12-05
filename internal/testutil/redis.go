// Package testutil 提供测试用的外部依赖替身。
package testutil

import (
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// NewRedis 起一个进程内 Redis，返回连到它的客户端。
// 每个测试拿一份独立实例，互不看到对方的 key，也不会碰到本地开发数据。
// 测试结束自动关闭服务与客户端。
func NewRedis(t *testing.T) *redis.Client {
	t.Helper()

	server, err := miniredis.Run()
	if err != nil {
		t.Fatalf("启动内存 Redis 失败: %v", err)
	}
	t.Cleanup(server.Close)

	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Logf("关闭测试 Redis 客户端失败: %v", err)
		}
	})
	return client
}

package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"bank-queue/internal/keys"
	"bank-queue/pkg/response"
)

// RateLimitConfig 描述一个令牌桶的容量与补充速率。
// Capacity 决定瞬时突发量，Rate 决定长期平均速率，Bucket 区分不同接口的桶。
type RateLimitConfig struct {
	Capacity int
	Rate     float64
	Bucket   string
}

// tokenBucketLua 在 Redis 内一次完成补令牌、扣令牌、写回与续期。
// 必须用 Lua 才安全：多实例同时扣同一个桶时，脚本是原子的，不会超发。
const tokenBucketLua = `
local key = KEYS[1]
local capacity = tonumber(ARGV[1])
local rate = tonumber(ARGV[2])

local t = redis.call('TIME')
local now_ms = tonumber(t[1]) * 1000 + math.floor(tonumber(t[2]) / 1000)
local tokens = tonumber(redis.call('HGET', key, 'tokens')) or capacity
local last_ms = tonumber(redis.call('HGET', key, 'last_ms')) or now_ms

local elapsed_ms = math.max(0, now_ms - last_ms)
tokens = math.min(capacity, tokens + elapsed_ms * rate / 1000)

local allowed = 0
local retry_ms = 0
if tokens >= 1 then
  tokens = tokens - 1
  allowed = 1
else
  retry_ms = math.ceil((1 - tokens) * 1000 / rate)
end

redis.call('HSET', key, 'tokens', tokens, 'last_ms', now_ms)
local ttl_ms = math.max(1000, math.ceil(capacity * 2000 / rate))
redis.call('PEXPIRE', key, ttl_ms)
return { allowed, retry_ms }
`

// rateLimitTimeout 是一次限流判定的时间上限。
// 限流位于链路最前面，若跟着客户端超时一起等，Redis 抖动会迅速占满连接。
// 正常判定是亚毫秒级，50ms 只是故障时的止损线，不影响正常请求。
const rateLimitTimeout = 50 * time.Millisecond

// RateLimit 返回按客户端 IP 分桶的令牌桶中间件。
// 配置在装配期校验，参数不合法直接让服务启动失败。
func RateLimit(rdb *redis.Client, cfg RateLimitConfig) (gin.HandlerFunc, error) {
	if cfg.Capacity < 1 || cfg.Rate <= 0 || cfg.Bucket == "" {
		return nil, fmt.Errorf("middleware: invalid rate limit config: %+v", cfg)
	}
	// NewScript 先试 EVALSHA，只有 Redis 没缓存脚本时才传整段 Lua。
	// 避免每个请求都把脚本正文发一遍。
	script := redis.NewScript(tokenBucketLua)

	return func(c *gin.Context) {
		key := keys.RateLimitKey(cfg.Bucket, c.ClientIP())

		// 单独设短超时，执行完立刻 cancel。
		// 用 defer 会把定时器挂到整个请求结束，白白多占资源。
		ctx, cancel := context.WithTimeout(c.Request.Context(), rateLimitTimeout)
		res, err := script.Run(ctx, rdb, []string{key}, cfg.Capacity, cfg.Rate).Slice()
		cancel()
		if err != nil {
			// Redis 不可用时放行。限流是保护手段，不能反过来变成单点故障；
			// 代价是这段时间挡不住暴力尝试，所以必须留日志。
			// 与 refresh 登记不同，后者放行等于关掉重放检测，那一种选择失败。
			slog.WarnContext(c.Request.Context(), "rate limit check", "error", err)
			c.Next()
			return
		}

		// Lua 返回的整数在 Go 侧是 int64，裸断言会在脚本改动后 panic。
		// 中间件 panic 会拖垮所有经过它的请求，因此这里带 ok 判断。
		allowed, ok := res[0].(int64)
		if !ok {
			slog.WarnContext(c.Request.Context(), "rate limit script returned unexpected type")
			c.Next()
			return
		}
		retryMs, _ := res[1].(int64)

		if allowed == 0 {
			// Retry-After 单位是秒，Lua 给的是毫秒，向上取整避免算出 0。
			retrySec := (retryMs + 999) / 1000
			c.Header("Retry-After", strconv.FormatInt(retrySec, 10))
			response.ErrorWithCode(c, http.StatusTooManyRequests, response.CodeRateLimited, "请求太频繁，请稍后再试")
			c.Abort()
			return
		}
		c.Next()
	}, nil
}

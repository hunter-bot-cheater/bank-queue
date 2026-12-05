package middleware

import (
	"crypto/rand"
	"encoding/hex"

	"github.com/gin-gonic/gin"
)

// HeaderRequestID 是客户端自带的追踪号请求头。
// 前端或网关可以把一次用户操作拆出的多个请求串成同一个号。
const HeaderRequestID = "X-Request-ID"

const requestIDKey = "requestID"
const maxRequestIDLen = 64

// RequestID 给每个请求分配追踪号，同时写进响应头与 Gin context。
// 客户端已经带了合法追踪号时沿用，方便把网关日志与应用日志串成一条链路。
// 错误响应会带上它，用户报障时凭这个号能在日志里搜到同一次请求。
// 允许客户端自带 X-Request-ID，方便把一次操作的多个请求串起来。
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(HeaderRequestID)
		if !validRequestID(id) {
			id = newRequestID()
		}
		// response 包固定从 gin.Context 的 requestID 键取值写进错误响应。
		// 键名两边必须一致，否则失败响应里的 request_id 会永远是空串。
		c.Set(requestIDKey, id)
		c.Header(HeaderRequestID, id)
		c.Next()
	}
}

// validRequestID 只接受字母、数字、下划线与连字符。
// 外来值会写进日志，过滤掉控制字符可以避免日志注入。
func validRequestID(id string) bool {
	if id == "" || len(id) > maxRequestIDLen {
		return false
	}
	for i := 0; i < len(id); i++ {
		ch := id[i]
		if ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' {
			continue
		}
		if ch == '_' || ch == '-' {
			continue
		}
		return false
	}
	return true
}

// newRequestID 生成 16 字节随机数的十六进制串。
// 随机数保证同一秒内的并发请求不会拿到相同追踪号。
func newRequestID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	return hex.EncodeToString(buf)
}

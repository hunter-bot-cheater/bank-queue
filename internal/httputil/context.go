// Package httputil 存放 HTTP 层共用工具。
// 这里只放与请求上下文相关的读写函数，不依赖任何业务包。
package httputil

import "github.com/gin-gonic/gin"

const (
	userIDKey = "userID"
	roleKey   = "role"
)

// SetUserID 把登录用户 id 写进 Gin context。
// 只有 JWTAuth 与可选的 WS 握手逻辑会调用它。
func SetUserID(c *gin.Context, userID uint) {
	c.Set(userIDKey, userID)
}

// CurrentUserID 读取当前登录用户 id。
// 未登录时返回 0：公开接口据此走游客分支，受保护路由上不会出现这个值。
func CurrentUserID(c *gin.Context) uint {
	value, ok := c.Get(userIDKey)
	if !ok {
		return 0
	}
	id, ok := value.(uint)
	if !ok {
		return 0
	}
	return id
}

// SetRole 把当前用户角色写进 Gin context。
// 只有 LoadUser 中间件会调用，角色来自数据库而不是 token 声明。
func SetRole(c *gin.Context, role string) {
	c.Set(roleKey, role)
}

// CurrentRole 读取当前用户角色。
// 未经过 LoadUser 的路由返回空串，权限中间件据此拒绝。
func CurrentRole(c *gin.Context) string {
	value, ok := c.Get(roleKey)
	if !ok {
		return ""
	}
	role, ok := value.(string)
	if !ok {
		return ""
	}
	return role
}

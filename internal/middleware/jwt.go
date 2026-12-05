// Package middleware 存放 Gin 中间件。
// 中间件在 handler 之前执行。c.Next 表示继续往下走，c.Abort 表示终止后续中间件与 handler。
package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"bank-queue/internal/httputil"
	"bank-queue/pkg/jwt"
	"bank-queue/pkg/response"
)

// JWTAuth 校验 Authorization 头里的 access token。
// 挂在需要登录的路由组上，成功后把 userID 写进 Gin context。
// 任何失败都返回 401 并 Abort，绝不能「校验失败但继续往下跑」。
func JWTAuth(jwtManager *jwt.Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenString, ok := bearerToken(c)
		if !ok {
			response.ErrorWithCode(c, http.StatusUnauthorized, response.CodeUnauthorized, "未登录")
			c.Abort()
			return
		}

		// 验签和过期检查都在 ParseAccess 里完成。
		// 这里不区分具体原因，统一提示重新登录，避免泄露 token 校验细节。
		userID, err := jwtManager.ParseAccess(tokenString)
		if err != nil {
			response.ErrorWithCode(c, http.StatusUnauthorized, response.CodeUnauthorized, "登录已过期，请重新登录")
			c.Abort()
			return
		}

		// 只有验证通过后才写 context。
		// 后续 handler 可以直接读 userID，不需要再解析 token。
		httputil.SetUserID(c, userID)
		c.Next()
	}
}

// bearerToken 从 Authorization 头里取出 token。
// 约定格式是 Authorization: Bearer <token>，scheme 大小写不敏感。
func bearerToken(c *gin.Context) (string, bool) {
	scheme, tokenString, ok := strings.Cut(c.GetHeader("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	tokenString = strings.TrimSpace(tokenString)
	if tokenString == "" {
		return "", false
	}
	return tokenString, true
}

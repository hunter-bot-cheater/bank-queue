package middleware

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"bank-queue/internal/domain"
	"bank-queue/internal/httputil"
	"bank-queue/pkg/response"
)

// UserLookup 查询用户当前角色与状态。
// 接口定义在消费方，中间件不依赖 user 包与 GORM，测试用内存实现即可。
// 一次查询同时返回角色与状态，权限判定和禁用判定不用各查一次库。
type UserLookup interface {
	Lookup(ctx context.Context, userID uint) (role string, status string, found bool, err error)
}

// LoadUser 读取当前登录者的角色与状态并写入 context。
// 必须挂在 JWTAuth 之后，否则取到的 userID 是 0。
// 用户被删除或禁用时直接拒绝，查库失败也拒绝，避免在故障窗口放行。
func LoadUser(lookup UserLookup) gin.HandlerFunc {
	return func(c *gin.Context) {
		// userID 由 JWTAuth 写入。查库失败与用户不存在都按失败处理，
		// 避免在依赖故障的窗口里放行一个权限来源不明的请求。
		role, status, found, err := lookup.Lookup(c.Request.Context(), httputil.CurrentUserID(c))
		if err != nil {
			response.ErrorWithCode(c, http.StatusServiceUnavailable, response.CodeInternal, "服务暂时不可用")
			c.Abort()
			return
		}
		if !found {
			response.ErrorWithCode(c, http.StatusUnauthorized, response.CodeUnauthorized, "用户不存在")
			c.Abort()
			return
		}
		if status != domain.StatusActive {
			response.DomainError(c, domain.ErrUserDisabled)
			c.Abort()
			return
		}
		// 禁用与不存在的用户在上面已经拒绝了，这里只把角色留给权限中间件。
		httputil.SetRole(c, role)
		c.Next()
	}
}

// RequireRoles 只放行指定角色之一。
// 必须挂在 LoadUser 之后。roles 为空时拒绝所有请求，避免配置失误变成全放行。
func RequireRoles(roles ...string) gin.HandlerFunc {
	// 允许列表在装配期转成 map，请求路径上只做一次哈希查找。
	// 角色数量固定为四种，线性扫描也能跑，但这是每个请求都要走的判断。
	allowed := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		allowed[role] = struct{}{}
	}
	return func(c *gin.Context) {
		if _, ok := allowed[httputil.CurrentRole(c)]; !ok {
			response.DomainError(c, domain.ErrForbidden)
			c.Abort()
			return
		}
		c.Next()
	}
}

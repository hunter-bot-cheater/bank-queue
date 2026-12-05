package session

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"bank-queue/internal/domain"
	"bank-queue/pkg/response"
)

// RefreshRequest 是刷新与登出接口共用的请求体。
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// Handler 处理 refresh 与 logout 两个公开接口。
// 两者都不挂 JWTAuth，凭证只来自请求体里的 refresh token。
type Handler struct {
	service *Service
}

// NewHandler 创建 session handler。service 由 router 装配。
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// Refresh 处理 POST /api/auth/refresh。
// 成功返回新的一对 token，失败按业务失效返回 401，按 Redis 故障返回 503。
func (h *Handler) Refresh(c *gin.Context) {
	var req RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.RefreshToken == "" {
		response.DomainError(c, domain.ErrInvalidInput)
		return
	}

	tokens, err := h.service.Refresh(c.Request.Context(), req.RefreshToken)
	if err != nil {
		h.writeError(c, "refresh token", err)
		return
	}
	response.OK(c, tokens)
}

// Logout 处理 POST /api/auth/logout。
// 登出是幂等操作，token 已经失效时也返回成功，客户端可以直接清理本地状态。
func (h *Handler) Logout(c *gin.Context) {
	var req RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.RefreshToken == "" {
		response.DomainError(c, domain.ErrInvalidInput)
		return
	}

	if err := h.service.Revoke(c.Request.Context(), req.RefreshToken); err != nil {
		h.writeError(c, "revoke refresh token", err)
		return
	}
	response.OK(c, gin.H{"logged_out": true})
}

// writeError 集中映射 session 层的错误。
// 业务失效交给 response 层处理，依赖故障单独打日志并返回 503。
func (h *Handler) writeError(c *gin.Context, action string, err error) {
	if IsRedisError(err) {
		slog.ErrorContext(c.Request.Context(), action, "error", err)
		response.ErrorWithCode(c, http.StatusServiceUnavailable, response.CodeInternal, "服务暂时不可用")
		return
	}
	response.DomainError(c, err)
}

package user

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"bank-queue/internal/domain"
	"bank-queue/internal/httputil"
	"bank-queue/internal/model"
	"bank-queue/internal/session"
	"bank-queue/pkg/response"
)

// AuthResponse 是注册与登录接口返回给前端的登录态。
// refresh token 只在刷新接口使用，前端必须存到独立位置。
type AuthResponse struct {
	User         UserResponse `json:"user"`
	AccessToken  string       `json:"access_token"`
	RefreshToken string       `json:"refresh_token"`
	TokenType    string       `json:"token_type"`
	ExpiresIn    int          `json:"expires_in"`
}

// Handler 处理用户相关 HTTP 请求。
// 它只绑定参数、调用 service、组装响应，不写业务规则。
type Handler struct {
	service *Service
	session *session.Service
}

// NewHandler 创建用户 handler。
// 两个依赖都由 router 装配，启动前已校验。
func NewHandler(service *Service, sessionService *session.Service) *Handler {
	return &Handler{service: service, session: sessionService}
}

// Register 处理 POST /api/register。
// 注册成功后直接签发一对 token，前端可以立即进入大厅，不用再走一次登录。
func (h *Handler) Register(c *gin.Context) {
	// ShouldBindJSON 只负责把请求体映射到结构体。
	// 字段规则放在 service，两个入口因而能复用同一套校验。
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.DomainError(c, domain.ErrInvalidInput)
		return
	}

	// 请求上下文透传给 service，请求取消时数据库操作跟着取消。
	// 业务错误统一交给 response 层映射，handler 不判断具体错误类型。
	user, err := h.service.Register(c.Request.Context(), req)
	if err != nil {
		response.DomainError(c, err)
		return
	}
	h.writeAuth(c, user)
}

// Login 处理 POST /api/login。
// 登录失败统一返回 401，文案不区分用户不存在与密码错。
func (h *Handler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.DomainError(c, domain.ErrInvalidInput)
		return
	}

	user, err := h.service.Login(c.Request.Context(), req)
	if err != nil {
		response.DomainError(c, err)
		return
	}
	h.writeAuth(c, user)
}

// Me 处理 GET /api/users/me。
// 受保护路由，userID 来自 JWTAuth 写入的 context，handler 不再自己解析 token。
func (h *Handler) Me(c *gin.Context) {
	userID := httputil.CurrentUserID(c)
	user, err := h.service.Me(c.Request.Context(), userID)
	if err != nil {
		response.DomainError(c, err)
		return
	}
	if user == nil {
		response.ErrorWithCode(c, http.StatusNotFound, response.CodeNotFound, "用户不存在")
		return
	}
	response.OK(c, toUserResponse(user))
}

// writeAuth 签发一对 token 并写统一响应。
// expires_in 用秒表示，前端据此安排提前刷新。
func (h *Handler) writeAuth(c *gin.Context, user *model.User) {
	// 登记失败时不返回半套凭证。
	// 客户端拿到 refresh 却查不到登记，下一次刷新会被误判成重放。
	tokens, err := h.session.Issue(c.Request.Context(), user.ID)
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "issue auth tokens", "error", err)
		response.ErrorWithCode(c, http.StatusInternalServerError, response.CodeInternal, "签发登录凭证失败")
		return
	}
	response.OK(c, AuthResponse{
		User:         toUserResponse(user),
		AccessToken:  tokens.AccessToken,
		RefreshToken: tokens.RefreshToken,
		TokenType:    "Bearer",
		ExpiresIn:    tokens.ExpiresIn,
	})
}

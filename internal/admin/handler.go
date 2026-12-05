package admin

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"bank-queue/internal/domain"
	"bank-queue/internal/httputil"
	"bank-queue/pkg/response"
)

// Handler 处理管理端 HTTP 请求。
// 它只绑定参数、调用 service 与写响应，不写业务规则。
type Handler struct {
	service *Service
}

// NewHandler 创建管理端 handler。
// service 由 router 在装配期创建。
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// ListUsers 处理 GET /api/admin/users。
// 返回数组而不是分页结构，管理端一次看到全部用户。
func (h *Handler) ListUsers(c *gin.Context) {
	users, err := h.service.ListUsers(c.Request.Context())
	if err != nil {
		response.DomainError(c, err)
		return
	}
	response.OK(c, users)
}

// UpdateRole 处理 PATCH /api/admin/users/:id/role。
// 改角色会撤销该用户全部刷新链，让他必须重新登录才能拿到新权限。
func (h *Handler) UpdateRole(c *gin.Context) {
	id, ok := userIDParam(c)
	if !ok {
		response.DomainError(c, domain.ErrInvalidInput)
		return
	}
	var req RoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.DomainError(c, domain.ErrInvalidInput)
		return
	}
	// 操作人 id 来自 LoadUser 写入的 context，用于拦住「改自己」这类自锁操作。
	view, err := h.service.UpdateRole(c.Request.Context(), httputil.CurrentUserID(c), id, req.Role)
	if err != nil {
		response.DomainError(c, err)
		return
	}
	response.OK(c, view)
}

// UpdateStatus 处理 PATCH /api/admin/users/:id/status。
// 禁用同样撤销刷新链，已经登录的会话不能继续用旧票。
func (h *Handler) UpdateStatus(c *gin.Context) {
	id, ok := userIDParam(c)
	if !ok {
		response.DomainError(c, domain.ErrInvalidInput)
		return
	}
	var req StatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.DomainError(c, domain.ErrInvalidInput)
		return
	}
	view, err := h.service.UpdateStatus(c.Request.Context(), httputil.CurrentUserID(c), id, req.Status)
	if err != nil {
		response.DomainError(c, err)
		return
	}
	response.OK(c, view)
}

// ListTickets 处理 GET /api/admin/tickets。
// limit 为 0 时返回全部记录，负数按参数错误拒绝。
// business_date 与 limit 都是可选查询参数。
func (h *Handler) ListTickets(c *gin.Context) {
	limit := 0
	if raw := c.Query("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 {
			response.DomainError(c, domain.ErrInvalidInput)
			return
		}
		limit = value
	}
	// limit 为 0 时不限制条数，便于导出当天全部记录。
	tickets, err := h.service.ListTickets(c.Request.Context(), c.Query("business_date"), limit)
	if err != nil {
		response.DomainError(c, err)
		return
	}
	response.OK(c, tickets)
}

// ListWindows 处理 GET /api/admin/windows。
// 数据来自数据库，与实时快照可能相差一次写入的间隔。
func (h *Handler) ListWindows(c *gin.Context) {
	windows, err := h.service.ListWindows(c.Request.Context())
	if err != nil {
		response.DomainError(c, err)
		return
	}
	response.OK(c, windows)
}

// userIDParam 从 URL 读取用户 id。
// id 为 0 视为非法：自增主键从 1 开始，0 只可能是构造出来的。
func userIDParam(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		return 0, false
	}
	return uint(id), true
}

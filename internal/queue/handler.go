package queue

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"bank-queue/internal/domain"
	"bank-queue/internal/httputil"
	"bank-queue/internal/model"
	"bank-queue/pkg/response"
)

// TakeNumberRequest 是取号接口的请求体。
// request_id 由前端生成，同一请求重试时服务端据此返回原号票。
type TakeNumberRequest struct {
	RequestID string `json:"request_id"`
}

// Handler 处理排队相关 HTTP 请求。
// 它只绑定参数、读 context、调用 service 与写响应，不写业务规则。
type Handler struct {
	service *Service
}

// NewHandler 创建排队 handler。
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// TakeNumber 处理 POST /api/tickets。
// 号票种类由角色决定，请求体只带 request_id。
// 角色由 LoadUser 写入 context，用户无法通过请求体自己指定 VIP。
func (h *Handler) TakeNumber(c *gin.Context) {
	// request_id 由前端生成，缺失时直接拒绝。
	// 没有它就无法保证超时重试的幂等性。
	var req TakeNumberRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.RequestID == "" {
		response.DomainError(c, domain.ErrInvalidInput)
		return
	}
	ticket, err := h.service.TakeNumber(
		c.Request.Context(),
		httputil.CurrentUserID(c),
		httputil.CurrentRole(c),
		req.RequestID,
	)
	if err != nil {
		response.DomainError(c, err)
		return
	}
	response.OK(c, ticket)
}

// MyTicket 处理 GET /api/tickets/mine。
// 没有有效号票时 data 为 null，前端据此切换取号按钮状态。
func (h *Handler) MyTicket(c *gin.Context) {
	ticket := h.service.MyTicket(httputil.CurrentUserID(c))
	response.OK(c, ticket)
}

// Insert 处理 POST /api/tickets/:ticket_no/insert。
func (h *Handler) Insert(c *gin.Context) {
	ticket, err := h.service.Insert(
		c.Request.Context(),
		httputil.CurrentUserID(c),
		c.Param("ticket_no"),
	)
	if err != nil {
		response.DomainError(c, err)
		return
	}
	response.OK(c, ticket)
}

// Snapshot 处理 GET /api/queue。
// 公开接口，游客也能看排队情况，响应里不含用户身份。
// 轮询兜底与 WebSocket 首包共用这一份数据。
func (h *Handler) Snapshot(c *gin.Context) {
	response.OK(c, h.service.Snapshot())
}

// Ring 处理 GET /api/queue/ring。
// 返回循环队列的底层数组，用于界面演示 head、size 与下标绕回。
func (h *Handler) Ring(c *gin.Context) {
	response.OK(c, h.service.RingState())
}

// Stats 处理 GET /api/queue/stats。
// 平均等待时长由服务在叫号时增量维护，重启后从数据库读回。
func (h *Handler) Stats(c *gin.Context) {
	response.OK(c, h.service.Stats())
}

// WindowHistory 处理 GET /api/queue/windows/:id/history。
func (h *Handler) WindowHistory(c *gin.Context) {
	// URL 参数先转成无符号整数，转换失败统一按参数错误处理。
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.DomainError(c, domain.ErrInvalidInput)
		return
	}
	response.OK(c, h.service.WindowHistory(uint(id)))
}

// Call 处理 POST /api/teller/windows/:id/call。
// 叫号台的四个接口共用窗口 id 解析，顺序固定为叫号、完成、暂停、恢复。
func (h *Handler) Call(c *gin.Context) {
	id, ok := windowIDParam(c)
	if !ok {
		response.DomainError(c, domain.ErrInvalidInput)
		return
	}
	ticket, err := h.service.Call(c.Request.Context(), id)
	if err != nil {
		response.DomainError(c, err)
		return
	}
	response.OK(c, ticket)
}

// Complete 处理 POST /api/teller/windows/:id/complete。
func (h *Handler) Complete(c *gin.Context) {
	id, ok := windowIDParam(c)
	if !ok {
		response.DomainError(c, domain.ErrInvalidInput)
		return
	}
	ticket, err := h.service.Complete(c.Request.Context(), id)
	if err != nil {
		response.DomainError(c, err)
		return
	}
	response.OK(c, ticket)
}

// Pause 处理 POST /api/teller/windows/:id/pause。
func (h *Handler) Pause(c *gin.Context) {
	id, ok := windowIDParam(c)
	if !ok {
		response.DomainError(c, domain.ErrInvalidInput)
		return
	}
	if err := h.service.Pause(c.Request.Context(), id); err != nil {
		response.DomainError(c, err)
		return
	}
	response.OK(c, gin.H{"window_id": id, "state": model.WindowPaused})
}

// Resume 处理 POST /api/teller/windows/:id/resume。
func (h *Handler) Resume(c *gin.Context) {
	id, ok := windowIDParam(c)
	if !ok {
		response.DomainError(c, domain.ErrInvalidInput)
		return
	}
	if err := h.service.Resume(c.Request.Context(), id); err != nil {
		response.DomainError(c, err)
		return
	}
	response.OK(c, gin.H{"window_id": id, "state": model.WindowIdle})
}

// AddWindow 处理 POST /api/admin/windows。
// 按规范只放行管理员，名字重复时由数据库唯一索引拒绝。
func (h *Handler) AddWindow(c *gin.Context) {
	// 新增窗口只接受名字，状态一律初始化为 IDLE。
	var req struct {
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Name == "" {
		response.DomainError(c, domain.ErrInvalidInput)
		return
	}
	window, err := h.service.AddWindow(c.Request.Context(), req.Name)
	if err != nil {
		response.DomainError(c, err)
		return
	}
	response.OK(c, window)
}

// RemoveWindow 处理 DELETE /api/admin/windows/:id。
// 忙碌窗口与最后一个窗口由 service 拒绝，handler 只做参数绑定。
func (h *Handler) RemoveWindow(c *gin.Context) {
	id, ok := windowIDParam(c)
	if !ok {
		response.DomainError(c, domain.ErrInvalidInput)
		return
	}
	if err := h.service.RemoveWindow(c.Request.Context(), id); err != nil {
		response.DomainError(c, err)
		return
	}
	response.OK(c, gin.H{"window_id": id})
}

// QueueConfig 处理 GET /api/admin/settings/queue。
// 返回容量、历史上限与两条队列当前人数，前端据此提示缩容限制。
func (h *Handler) QueueConfig(c *gin.Context) {
	response.OK(c, h.service.QueueConfig())
}

// SetCapacity 处理 PATCH /api/admin/settings/queue。
// 临界值校验放在 service，handler 只保证字段能解析。
func (h *Handler) SetCapacity(c *gin.Context) {
	var req struct {
		Capacity int `json:"capacity"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.DomainError(c, domain.ErrInvalidInput)
		return
	}
	view, err := h.service.SetCapacity(c.Request.Context(), req.Capacity)
	if err != nil {
		response.DomainError(c, err)
		return
	}
	response.OK(c, view)
}

// windowIDParam 从 URL 读取窗口 id。
func windowIDParam(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		return 0, false
	}
	return uint(id), true
}

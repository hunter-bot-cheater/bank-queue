// Package response 统一 HTTP 响应形状。
// 所有 handler 只通过这里的函数写响应，错误码与 HTTP 状态码的对应关系集中维护。
package response

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"bank-queue/internal/domain"
)

// 业务码。
// code 为 0 表示成功，其余值表示不同类别的失败，前端据此分支。
const (
	CodeOK           = 0
	CodeInvalidInput = 1
	CodeUnauthorized = 2
	CodeForbidden    = 3
	CodeNotFound     = 4
	CodeConflict     = 5
	CodeInternal     = 6
	CodeRateLimited  = 7
)

// Envelope 是所有响应共用的外层结构。
// error_code 与 request_id 只在失败时出现，成功响应不携带它们。
type Envelope struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	Data      any    `json:"data,omitempty"`
	ErrorCode string `json:"error_code,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

// OK 写成功响应。
// data 允许为 nil，调用方不需要自己包一层。
func OK(c *gin.Context, data any) {
	// 成功响应固定 200，业务状态由 code 表达。
	// data 字段为空时省略，前端只检查 code 是否为 0。
	c.JSON(http.StatusOK, Envelope{
		Code:    CodeOK,
		Message: "ok",
		Data:    data,
	})
}

// ErrorWithCode 写带明确业务码的失败响应。
// 第一个参数固定是 HTTP 状态码，错误码单独传，避免两边含义混淆。
func ErrorWithCode(c *gin.Context, status int, code int, message string) {
	// HTTP 状态码表达传输层结果，error_code 表达业务类别。
	// 两者分开后，前端既能按状态处理通用逻辑，也能按错误码做分支。
	c.JSON(status, Envelope{
		Code:      code,
		Message:   message,
		ErrorCode: errorCodeName(code),
		RequestID: requestID(c),
	})
}

// DomainError 把业务哨兵错误映射到 HTTP 层。
// 未知错误按 500 处理，业务细节只进日志，不回显给客户端。
func DomainError(c *gin.Context, err error) {
	// 业务错误在这里集中映射一次。
	// handler 不再层层判断错误类型，service 也不需要认识 HTTP 状态码。
	switch {
	case err == nil:
		return
	case errors.Is(err, domain.ErrInvalidInput):
		ErrorWithCode(c, http.StatusBadRequest, CodeInvalidInput, "请求参数不正确")
	case errors.Is(err, domain.ErrInvalidCredentials):
		ErrorWithCode(c, http.StatusUnauthorized, CodeUnauthorized, "用户名或密码错误")
	case errors.Is(err, domain.ErrUsernameTaken):
		ErrorWithCode(c, http.StatusConflict, CodeConflict, "用户名已被占用")
	case errors.Is(err, domain.ErrUserDisabled):
		ErrorWithCode(c, http.StatusForbidden, CodeForbidden, "账号已被禁用")
	case errors.Is(err, domain.ErrInviteCodeInvalid):
		// 口令错误与角色不可注册共用一条文案，避免按响应差异枚举可用角色。
		ErrorWithCode(c, http.StatusForbidden, CodeForbidden, "邀请口令不正确")
	case errors.Is(err, domain.ErrUserNotFound):
		ErrorWithCode(c, http.StatusNotFound, CodeNotFound, "用户不存在")
	case errors.Is(err, domain.ErrUserLocked):
		ErrorWithCode(c, http.StatusTooManyRequests, CodeRateLimited, "登录失败次数过多，请稍后再试")
	case errors.Is(err, domain.ErrSelfModification):
		ErrorWithCode(c, http.StatusConflict, CodeConflict, "不能修改自己的角色或状态")
	case errors.Is(err, domain.ErrForbidden):
		ErrorWithCode(c, http.StatusForbidden, CodeForbidden, "没有权限执行这个操作")
	case errors.Is(err, domain.ErrInvalidRefresh), errors.Is(err, domain.ErrRefreshReused):
		ErrorWithCode(c, http.StatusUnauthorized, CodeUnauthorized, "登录已失效，请重新登录")
	case errors.Is(err, domain.ErrNotCustomer), errors.Is(err, domain.ErrNotVIP):
		ErrorWithCode(c, http.StatusForbidden, CodeForbidden, "当前角色不能执行该操作")
	case errors.Is(err, domain.ErrQueueFull):
		ErrorWithCode(c, http.StatusConflict, CodeConflict, "当前排队人数已满，请稍后取号")
	case errors.Is(err, domain.ErrActiveTicketExists), errors.Is(err, domain.ErrInsertUsed):
		ErrorWithCode(c, http.StatusConflict, CodeConflict, "您已有号票或已使用插队机会")
	case errors.Is(err, domain.ErrQueueEmpty):
		ErrorWithCode(c, http.StatusConflict, CodeConflict, "队列为空，暂时没有客户可以叫号")
	case errors.Is(err, domain.ErrWindowNotFound), errors.Is(err, domain.ErrTicketNotFound):
		ErrorWithCode(c, http.StatusNotFound, CodeNotFound, "窗口或号票不存在")
	case errors.Is(err, domain.ErrCapacityTooSmall):
		ErrorWithCode(c, http.StatusConflict, CodeConflict, "当前排队人数超过新容量，请等队列消化后再调整")
	case errors.Is(err, domain.ErrLastWindow):
		ErrorWithCode(c, http.StatusConflict, CodeConflict, "至少要保留一个窗口")
	// 五种状态错误分开映射，用户看到提示就能知道该完成、该恢复还是该换窗口。
	case errors.Is(err, domain.ErrWindowBusy):
		ErrorWithCode(c, http.StatusConflict, CodeConflict, "窗口正在办理业务，请先完成")
	case errors.Is(err, domain.ErrWindowNotIdle):
		ErrorWithCode(c, http.StatusConflict, CodeConflict, "窗口不是空闲状态，无法叫号")
	case errors.Is(err, domain.ErrWindowNotBusy):
		ErrorWithCode(c, http.StatusConflict, CodeConflict, "窗口没有正在办理的业务")
	case errors.Is(err, domain.ErrWindowNotPaused):
		ErrorWithCode(c, http.StatusConflict, CodeConflict, "窗口未暂停，无需恢复")
	case errors.Is(err, domain.ErrWindowAlreadyPaused):
		ErrorWithCode(c, http.StatusConflict, CodeConflict, "窗口已暂停，无需重复操作")
	case errors.Is(err, domain.ErrNotTicketOwner):
		ErrorWithCode(c, http.StatusForbidden, CodeForbidden, "只能操作自己的号票")
	default:
		ErrorWithCode(c, http.StatusInternalServerError, CodeInternal, "服务内部错误")
	}
}

// errorCodeName 把数字码转成稳定的机读字符串。
// 中文文案可以调整，机读码不能跟着改。
func errorCodeName(code int) string {
	// 机读码用稳定英文，中文文案可以随时调整。
	// 前端按 error_code 分支，按 message 展示。
	switch code {
	case CodeInvalidInput:
		return "INVALID_INPUT"
	case CodeUnauthorized:
		return "UNAUTHORIZED"
	case CodeForbidden:
		return "FORBIDDEN"
	case CodeNotFound:
		return "NOT_FOUND"
	case CodeConflict:
		return "CONFLICT"
	case CodeInternal:
		return "INTERNAL"
	case CodeRateLimited:
		return "RATE_LIMITED"
	default:
		return "ERROR"
	}
}

// requestID 从 Gin context 里取链路追踪号。
// 中间件会提前写入，取不到时留空，不影响响应结构。
func requestID(c *gin.Context) string {
	value, ok := c.Get("requestID")
	if !ok {
		return ""
	}
	id, ok := value.(string)
	if !ok {
		return ""
	}
	return id
}

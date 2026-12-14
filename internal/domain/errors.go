// Package domain 保存跨模块共用的业务概念。
// 这里只放常量与哨兵错误，不依赖 HTTP、数据库或具体业务包。
// 新增哨兵要在 pkg/response 里补一条映射，否则会退化成 500。
package domain

import "errors"

var (
	// ErrInvalidCredentials 表示用户名或密码不匹配。
	// 登录接口统一返回它，避免告诉调用方账号是否存在。
	ErrInvalidCredentials = errors.New("invalid username or password")
	// ErrUsernameTaken 表示注册时用户名已被占用。
	ErrUsernameTaken = errors.New("username already taken")
	// ErrInvalidInput 表示请求字段没有通过基本校验。
	ErrInvalidInput = errors.New("invalid input")
	// ErrInviteCodeInvalid 表示注册特殊角色时邀请口令不正确。
	// 柜员与管理员能操作他人业务，注册必须凭口令，不能自行选择角色。
	ErrInviteCodeInvalid = errors.New("invite code is invalid")
	// ErrUserDisabled 表示账号被禁用，不能登录或执行业务。
	ErrUserDisabled = errors.New("user is disabled")
	// ErrInvalidRefresh 表示 refresh token 无效、过期或已被撤销。
	ErrInvalidRefresh = errors.New("refresh token is invalid")
	// ErrRefreshReused 表示同一张 refresh 被用了第二次，按泄露处理。
	ErrRefreshReused = errors.New("refresh token was reused")
	// ErrForbidden 表示当前角色无权执行该操作。
	ErrForbidden = errors.New("permission denied")
	// ErrNotCustomer 表示柜员或管理员尝试取号。
	ErrNotCustomer = errors.New("only customer roles can take a ticket")
	// ErrQueueFull 表示对应队列已满。
	ErrQueueFull = errors.New("queue is full")
	// ErrActiveTicketExists 表示用户已有未办理的号票。
	ErrActiveTicketExists = errors.New("active ticket already exists")
	// ErrQueueEmpty 表示两条队列都空，无法叫号。
	ErrQueueEmpty = errors.New("queue is empty")
	// ErrWindowNotFound 表示窗口不存在。
	ErrWindowNotFound = errors.New("window not found")
	// ErrCapacityTooSmall 表示新容量装不下当前排队人数。
	// 缩容会让已取号的客户丢失位置，必须等队列消化后再改。
	ErrCapacityTooSmall = errors.New("capacity is smaller than current waiting count")
	// ErrLastWindow 表示要删除的是最后一个窗口。
	// 系统至少保留一个窗口，否则叫号与恢复都无处落脚。
	ErrLastWindow = errors.New("cannot remove the last window")
	// ErrWindowBusy 表示窗口正在办理，必须先完成。
	ErrWindowBusy = errors.New("window is busy")
	// ErrWindowNotIdle 表示窗口状态不是空闲。
	ErrWindowNotIdle = errors.New("window is not idle")
	// ErrWindowNotBusy 表示窗口没有在办理，无法完成。
	ErrWindowNotBusy = errors.New("window is not busy")
	// ErrWindowNotPaused 表示窗口未处于暂停状态。
	ErrWindowNotPaused = errors.New("window is not paused")
	// ErrWindowAlreadyPaused 表示窗口已经在暂停中。
	// 与 ErrWindowNotIdle 分开，暂停失败时不能提示「无法叫号」。
	ErrWindowAlreadyPaused = errors.New("window is already paused")
	// ErrNotVIP 表示非 VIP 用户尝试插队。
	ErrNotVIP = errors.New("only vip customers can insert")
	// ErrInsertUsed 表示 VIP 已经用过插队机会。
	ErrInsertUsed = errors.New("insert already used")
	// ErrTicketNotFound 表示号票不存在。
	ErrTicketNotFound = errors.New("ticket not found")
	// ErrNotTicketOwner 表示号票不属于当前用户。
	ErrNotTicketOwner = errors.New("ticket does not belong to current user")
	// ErrUserNotFound 表示目标用户不存在。
	ErrUserNotFound = errors.New("user not found")
	// ErrSelfModification 表示管理员试图修改自己的角色或状态。
	// 允许的话会立刻撤销自己的刷新链，系统可能因此失去最后一个管理员。
	ErrSelfModification = errors.New("cannot modify own account")
	// ErrUserLocked 表示登录失败次数过多，账号被临时锁定。
	ErrUserLocked = errors.New("account is temporarily locked")
)

package admin

import "bank-queue/internal/model"

// UserView 是管理端看到的用户资料。
// 时间格式化成字符串，前端不需要再处理时区。
type UserView struct {
	ID        uint   `json:"id"`
	Username  string `json:"username"`
	Role      string `json:"role"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
}

// TicketRecordView 是管理端看到的号票记录。
// 只暴露核对需要的字段，user_id 与 request_id 属于内部标识，不返回给前端。
// id 必须返回：号码按天重置，跨天查询时 ticket_no 会重复，表格的 row-key 只能用它。
type TicketRecordView struct {
	ID          uint   `json:"id"`
	TicketNo    string `json:"ticket_no"`
	Kind        string `json:"kind"`
	Status      string `json:"status"`
	Seq         int    `json:"seq"`
	WindowID    uint   `json:"window_id"`
	WaitSeconds int64  `json:"wait_seconds"`
	CreatedAt   string `json:"created_at"`
	CalledAt    string `json:"called_at,omitempty"`
	CompletedAt string `json:"completed_at,omitempty"`
}

// RoleRequest 是修改角色的请求体。
// 角色取值由 service 用 domain.IsValidRole 校验。
type RoleRequest struct {
	Role string `json:"role"`
}

// StatusRequest 是修改状态的请求体。
// 只允许 active 与 disabled 两个值。
type StatusRequest struct {
	Status string `json:"status"`
}

// toTicketRecordView 把号票转成管理端视图。
// 时间统一格式化成秒级字符串，未发生的节点留空。
func toTicketRecordView(ticket *model.Ticket) TicketRecordView {
	view := TicketRecordView{
		ID:          ticket.ID,
		TicketNo:    ticket.TicketNo,
		Kind:        ticket.Kind,
		Status:      ticket.Status,
		Seq:         ticket.Seq,
		WaitSeconds: ticket.WaitSeconds(),
		CreatedAt:   ticket.CreatedAt.Format("2006-01-02 15:04:05"),
	}
	if ticket.WindowID != nil {
		view.WindowID = *ticket.WindowID
	}
	if ticket.CalledAt != nil {
		view.CalledAt = ticket.CalledAt.Format("2006-01-02 15:04:05")
	}
	if ticket.CompletedAt != nil {
		view.CompletedAt = ticket.CompletedAt.Format("2006-01-02 15:04:05")
	}
	return view
}

// toUserView 把模型转成管理端视图。
func toUserView(user *model.User) UserView {
	return UserView{
		ID:        user.ID,
		Username:  user.Username,
		Role:      user.Role,
		Status:    user.Status,
		CreatedAt: user.CreatedAt.Format("2006-01-02 15:04:05"),
	}
}

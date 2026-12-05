package user

import "bank-queue/internal/model"

// RegisterRequest 是注册接口的请求体。
// Role 为空时按普通客户处理；VIP、柜员、管理员必须同时给出与该角色匹配的邀请口令。
// 字段校验放在 service，handler 只负责绑定 JSON。
type RegisterRequest struct {
	Username   string `json:"username"`
	Password   string `json:"password"`
	Role       string `json:"role"`
	InviteCode string `json:"invite_code"`
}

// LoginRequest 是登录接口的请求体。
// 密码不写进日志，handler 在出错时只回统一文案。
type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// UserResponse 是对外可见的用户资料。
// PasswordHash 与内部状态字段不会出现在响应里。
type UserResponse struct {
	ID       uint   `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
	Status   string `json:"status"`
}

// toUserResponse 把 model 转成响应结构。
// 转换只在这里发生，避免 model 直接被 JSON 序列化。
func toUserResponse(user *model.User) UserResponse {
	return UserResponse{
		ID:       user.ID,
		Username: user.Username,
		Role:     user.Role,
		Status:   user.Status,
	}
}

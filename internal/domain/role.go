package domain

// 用户角色常量。
// 角色存在数据库里，access token 只带 userID，权限变更能立即生效。
const (
	RoleNormal = "normal"
	RoleVIP    = "vip"
	RoleTeller = "teller"
	RoleAdmin  = "admin"
)

// 用户状态常量。
// 禁用账号仍然保留历史号票，只是不能登录和取号。
const (
	StatusActive   = "active"
	StatusDisabled = "disabled"
)

// IsValidRole 判断给定字符串是否是已定义角色。
// 注册只允许普通与 VIP，管理角色由管理员在后台调整。
func IsValidRole(role string) bool {
	return role == RoleNormal || role == RoleVIP || role == RoleTeller || role == RoleAdmin
}

// IsCustomerRole 判断角色能否取号。
// 柜员与管理员负责办理业务，不进入客户队列。
func IsCustomerRole(role string) bool {
	return role == RoleNormal || role == RoleVIP
}

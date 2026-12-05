// Package model 定义 GORM 数据表结构。
// model 只描述存储形状，业务规则留在 service 层。
package model

import (
	"time"

	"bank-queue/internal/domain"
)

// User 对应用户表。
// Username 唯一索引兜住并发注册同名，PasswordHash 不参与任何序列化。
// Role 与 Status 存在库里，权限判定每次读库，避免 token 里的角色快照过期。
type User struct {
	ID           uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Username     string    `gorm:"size:64;uniqueIndex;not null" json:"username"`
	PasswordHash string    `gorm:"size:128;not null" json:"-"`
	Role         string    `gorm:"size:16;not null;default:normal" json:"role"`
	Status       string    `gorm:"size:16;not null;default:active" json:"status"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// IsCustomer 判断用户是否属于客户队列角色。
// 柜员与管理员不取号，这个判断只用于业务层，不用于权限中间件。
func (u *User) IsCustomer() bool {
	return domain.IsCustomerRole(u.Role)
}

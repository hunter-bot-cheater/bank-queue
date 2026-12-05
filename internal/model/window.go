package model

import "time"

// 窗口状态常量。
// IDLE 可叫号，BUSY 必须先完成，PAUSED 只能恢复后使用。
const (
	WindowIdle   = "IDLE"
	WindowBusy   = "BUSY"
	WindowPaused = "PAUSED"
)

// Window 对应窗口表。
// Name 唯一索引防止管理员重复添加同名窗口。
// State 与 CurrentTicket 由内存状态机维护后写回，重启时以库里的值为准恢复。
type Window struct {
	ID            uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Name          string    `gorm:"size:32;not null;uniqueIndex" json:"name"`
	State         string    `gorm:"size:16;not null;default:IDLE" json:"state"`
	CurrentTicket string    `gorm:"size:16" json:"current_ticket"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

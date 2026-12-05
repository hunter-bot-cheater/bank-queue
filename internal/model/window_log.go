package model

import "time"

// WindowLog 对应窗口叫号历史表。
// 每次叫号写一条，完成时回填 CompletedAt 与 WaitSeconds。
// (window_id, id) 上的组合索引足够支撑「每个窗口最近 10 条」查询。
type WindowLog struct {
	ID          uint       `gorm:"primaryKey;autoIncrement;index:idx_window_recent,priority:2" json:"id"`
	WindowID    uint       `gorm:"not null;index:idx_window_recent,priority:1" json:"window_id"`
	TicketNo    string     `gorm:"size:16;not null" json:"ticket_no"`
	TicketKind  string     `gorm:"size:8;not null" json:"ticket_kind"`
	WaitSeconds int64      `gorm:"not null;default:0" json:"wait_seconds"`
	CalledAt    time.Time  `gorm:"not null" json:"called_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
}
